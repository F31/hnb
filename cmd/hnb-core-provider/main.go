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
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	gatewayconfig "github.com/F31/hnb/pkg/gateway/config"
	gatewaynats "github.com/F31/hnb/pkg/gateway/nats"
	"github.com/F31/hnb/pkg/iam"
	"github.com/F31/hnb/pkg/kms"
	"github.com/F31/hnb/pkg/messaging"
	"github.com/F31/hnb/pkg/network"
	"github.com/F31/hnb/pkg/storage/retained"
	_ "github.com/lib/pq"
)

func main() {
	roles := roleSet(getEnv("PROVIDER_ROLES", "gateway,storage"))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if roles["gateway"] {
		if err := startGateway(ctx); err != nil {
			log.Fatalf("gateway role: %v", err)
		}
	}
	if roles["network"] {
		if err := startNetwork(ctx); err != nil {
			log.Fatalf("network role: %v", err)
		}
	}
	if roles["storage"] {
		if err := startStorage(ctx); err != nil {
			log.Fatalf("storage role: %v", err)
		}
	}
	startMetrics(ctx, roles)

	log.Printf("hnb-core-provider roles=%s started", strings.Join(roleNames(roles), ","))
	<-ctx.Done()
	log.Println("hnb-core-provider shutting down")
}

func startGateway(ctx context.Context) error {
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
	go func() {
		if w.Applier() != nil {
			gatewaynats.NewGatewayReconciler(w.Applier(), 5*time.Minute).Start(ctx)
		}
	}()
	go func() {
		if err := w.Start(ctx); err != nil && ctx.Err() == nil {
			log.Printf("gateway worker stopped: %v", err)
		}
		nc.Close()
	}()
	return nil
}

func startNetwork(ctx context.Context) error {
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
	go func() {
		defer nc.Close()
		defer db.Close()
		if err := w.Start(ctx); err != nil && ctx.Err() == nil {
			log.Printf("network worker stopped: %v", err)
		}
	}()
	return nil
}

func startStorage(ctx context.Context) error {
	providerID := getEnv("STORAGE_PROVIDER_ID", "storage.retained-volume.kubernetes")
	targetID := os.Getenv("STORAGE_TARGET_ID")
	kubeconfig := os.Getenv("STORAGE_KUBECONFIG_FILE")
	if targetID == "" || kubeconfig == "" {
		return errors.New("STORAGE_TARGET_ID and STORAGE_KUBECONFIG_FILE are required")
	}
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
	authenticator, err := loadServiceAuthenticator(providerID)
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
	go func() {
		log.Printf("storage role %s listening on %s", providerID, server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("storage role stopped: %v", err)
		}
	}()
	return nil
}

func startMetrics(ctx context.Context, roles map[string]bool) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if len(roles) == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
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

func loadServiceAuthenticator(expectedAudience string) (*iam.ServiceAuthenticator, error) {
	issuer := os.Getenv("API_TOKEN_ISSUER")
	audience := os.Getenv("API_TOKEN_AUDIENCE")
	if issuer == "" || audience != expectedAudience {
		return nil, errors.New("API_TOKEN_ISSUER and the exact provider API_TOKEN_AUDIENCE are required")
	}
	manifestPath := os.Getenv("API_TOKEN_KEY_MANIFEST_FILE")
	if manifestPath == "" {
		return nil, errors.New("API_TOKEN_KEY_MANIFEST_FILE is required")
	}
	interval, err := iam.ParseKeyReloadInterval(getEnv("API_TOKEN_KEY_RELOAD_INTERVAL", "5s"))
	if err != nil {
		return nil, err
	}
	keys, err := iam.LoadReloadingKeySet(context.Background(), iam.ReloadingKeySetConfig{
		ManifestPath: manifestPath, Issuer: issuer,
		OnSuccess: func(stats iam.KeyReloadStats) {
			log.Printf("identity key manifest generation %d loaded", stats.Generation)
		},
	})
	if err != nil {
		return nil, err
	}
	if err := keys.StartPolling(context.Background(), interval, func(err error) { log.Printf("identity key manifest reload failed: %v", err) }); err != nil {
		return nil, err
	}
	verifier, err := iam.NewTokenVerifier(iam.TokenManagerConfig{Issuer: issuer, Audience: audience, AccessTTL: iam.MaxAccessTokenTTL}, keys)
	if err != nil {
		return nil, err
	}
	return iam.NewServiceAuthenticator(verifier)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
