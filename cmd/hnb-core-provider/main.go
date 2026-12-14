package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	gnats "github.com/nats-io/nats.go"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	gatewayconfig "github.com/F31/hnb/pkg/gateway/config"
	gatewaynats "github.com/F31/hnb/pkg/gateway/nats"
	"github.com/F31/hnb/pkg/iam"
	"github.com/F31/hnb/pkg/kms"
	"github.com/F31/hnb/pkg/messaging"
	"github.com/F31/hnb/pkg/network"
	"github.com/F31/hnb/pkg/providerruntime"
	"github.com/F31/hnb/pkg/storage/retained"
	_ "github.com/lib/pq"
)

func main() {
	roles := roleSet(getEnv("PROVIDER_ROLES", "gateway,storage"))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// HARD-005: one binary hosts several provider roles. Isolated supervision
	// keeps a failing or disabled role from tearing down its peers, and tags
	// every outcome with a distinct provider identity for audit/conformance.
	specs := buildRoleSpecs(roles)
	startMetrics(ctx, roles)

	log.Printf("hnb-core-provider roles=%s starting (isolated supervision)", strings.Join(roleNames(roles), ","))
	outcomes := providerruntime.RunRolesIsolated(ctx, func(o providerruntime.RoleOutcome) {
		log.Printf("provider role=%s identity=%s state=%s err=%v", o.Role, o.Identity, o.State, o.Err)
	}, specs...)
	if providerruntime.AllEnabledFailed(outcomes) {
		log.Fatalf("all enabled provider roles failed")
	}
	log.Println("hnb-core-provider shutting down")
}

// buildRoleSpecs maps the enabled role set to isolated supervision specs. Every
// role carries a distinct provider identity. Disabled roles are still emitted
// (with Disabled=true) so they appear in the audit stream as explicitly off
// rather than silently absent.
func buildRoleSpecs(roles map[string]bool) []providerruntime.IsolationSpec {
	return []providerruntime.IsolationSpec{
		{
			Role:     providerruntime.RoleFunc{RoleName: "network", RunFunc: runNetwork},
			Identity: "hnb-network-provider",
			Disabled: !roles["network"],
		},
		{
			Role:     providerruntime.RoleFunc{RoleName: "gateway", RunFunc: runGateway},
			Identity: "hnb-gateway-provider",
			Disabled: !roles["gateway"],
		},
		{
			Role:     providerruntime.RoleFunc{RoleName: "storage", RunFunc: runStorage},
			Identity: "hnb-storage-provider",
			Disabled: !roles["storage"],
		},
	}
}

func runGateway(ctx context.Context) error {
	cfg, err := gatewayconfig.Load()
	if err != nil {
		return err
	}
	opts := []gnats.Option{
		gnats.MaxReconnects(-1),
		gnats.ReconnectWait(2 * time.Second),
		gnats.ReconnectHandler(func(_ *gnats.Conn) { log.Println("gateway nats reconnected") }),
		gnats.ClosedHandler(func(_ *gnats.Conn) { log.Println("gateway nats closed") }),
		gnats.DisconnectErrHandler(func(_ *gnats.Conn, err error) { log.Printf("gateway nats disconnected: %v", err) }),
	}
	nc, err := messaging.ConnectNATSFromEnv(cfg.NATSURL, opts...)
	if err != nil {
		return err
	}
	w, err := gatewaynats.NewWorker(nc, cfg.Kubeconfig, cfg.GatewayAdapter)
	if err != nil {
		nc.Close()
		return err
	}
	if w.Applier() != nil {
		go gatewaynats.NewGatewayReconciler(w.Applier(), 5*time.Minute).Start(ctx)
	}
	defer nc.Close()
	err = w.Start(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func runNetwork(ctx context.Context) error {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		return errors.New("DB_DSN is required for the network role")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return err
	}
	var cipher kms.Decrypter
	key, keyErr := kms.MasterKeyFromHex(getEnv("HNB_MASTER_KEY", ""))
	if keyErr != nil {
		_ = db.Close()
		return errors.New("HNB_MASTER_KEY is required for the network role")
	}
	cipher, err = kms.NewAESGCM(key)
	if err != nil {
		_ = db.Close()
		return err
	}
	nc, err := messaging.ConnectNATSFromEnv(getEnv("NATS_URL", "nats://localhost:4222"))
	if err != nil {
		_ = db.Close()
		return err
	}
	providers := map[string]network.NetworkProvider{
		"cilium":   network.NewCiliumProvider(getEnv("HELM_PATH", "helm")),
		"calico":   network.NewCalicoProvider(getEnv("HELM_PATH", "helm")),
		"kube-ovn": network.NewKubeOVNProvider(getEnv("HELM_PATH", "helm")),
	}
	resolver := network.NewPGCredentialResolver(db, cipher, getEnv("NETWORK_KUBECONFIG_DIR", "/var/run/hnb-network"))
	w, err := network.NewWorker(nc, providers, getEnv("NETWORK_SUBJECT", "hnb.network.>"), resolver)
	if err != nil {
		nc.Close()
		_ = db.Close()
		return err
	}
	defer nc.Close()
	defer db.Close()
	err = w.Start(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func runStorage(ctx context.Context) error {
	providerID := getEnv("STORAGE_PROVIDER_ID", "storage.retained-volume.kubernetes")
	targetID := os.Getenv("STORAGE_TARGET_ID")
	kubeconfig := os.Getenv("STORAGE_KUBECONFIG_FILE")
	if targetID == "" || kubeconfig == "" {
		return errors.New("STORAGE_TARGET_ID and STORAGE_KUBECONFIG_FILE are required")
	}
	release, err := awaitStorageLease(ctx, os.Getenv("DB_DSN"), targetID)
	if err != nil {
		return err
	}
	defer release()
	restConfig, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return err
	}
	kube, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return err
	}
	executor, err := retained.NewExecutor(retained.Config{ProviderID: providerID, TargetID: targetID}, kube)
	if err != nil {
		return err
	}
	authenticator, err := providerruntime.LoadServiceAuthenticatorFromEnv(providerID)
	if err != nil {
		return err
	}
	handler := iam.RequireServiceIdentity(authenticator, iam.ActionExecute, iam.RuntimeExecutionScope(retained.ExecuteBodyLimit), "/healthz")(executor.Handler())
	server := &http.Server{Addr: getEnv("STORAGE_LISTEN_ADDRESS", ":18083"), Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("storage role %s listening on %s", providerID, server.Addr)
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func startMetrics(ctx context.Context, roles map[string]bool) {
	mux := providerruntime.HealthMux(func() error {
		if len(roles) == 0 {
			return errors.New("no roles enabled")
		}
		return nil
	})
	server := &http.Server{Addr: getEnv("METRICS_LISTEN_ADDRESS", ":8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("metrics server stopped: %v", err)
		}
	}()
}

func roleSet(value string) map[string]bool {
	roles := map[string]bool{}
	for _, role := range strings.Split(value, ",") {
		switch strings.TrimSpace(role) {
		case "gateway":
			roles["gateway"] = true
		case "network":
			roles["network"] = true
		case "storage":
			roles["storage"] = true
		}
	}
	return roles
}

func roleNames(roles map[string]bool) []string {
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	return names
}

func awaitStorageLease(ctx context.Context, dsn, targetID string) (func(), error) {
	if dsn == "" {
		log.Printf("storage role running without a lease (DB_DSN is empty; single-replica only)")
		return func() {}, nil
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	release := func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext('hnb-storage'), hashtext($1))`, targetID)
		_ = conn.Close()
		_ = db.Close()
	}
	for {
		var acquired bool
		if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext('hnb-storage'), hashtext($1))`, targetID).Scan(&acquired); err != nil {
			release()
			return nil, err
		}
		if acquired {
			log.Printf("storage role lease acquired for target %s", targetID)
			return release, nil
		}
		log.Printf("storage role standby for target %s (lease held by another replica)", targetID)
		select {
		case <-ctx.Done():
			release()
			return nil, nil
		case <-time.After(5 * time.Second):
		}
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
