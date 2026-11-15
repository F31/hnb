package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/F31/hnb/cmd/kubernetes-provider/internal/provider"
	"github.com/F31/hnb/pkg/iam"
)

func main() {
	cfg, err := provider.LoadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	restConfig, err := kubernetesConfig(cfg.Kubeconfig)
	if err != nil {
		log.Fatalf("kubernetes config: %v", err)
	}
	defaultExecutor, client, err := newExecutor(restConfig, cfg)
	if err != nil {
		log.Fatalf("kubernetes client: %v", err)
	}
	if _, err := client.Discovery().ServerVersion(); err != nil {
		log.Fatalf("kubernetes discovery: %v", err)
	}
	defaultTargetID := strings.TrimSpace(os.Getenv("DEFAULT_TARGET_ID"))
	if defaultTargetID != "" {
		parsed, err := uuid.Parse(defaultTargetID)
		if err != nil || parsed.String() != defaultTargetID {
			log.Fatalf("DEFAULT_TARGET_ID must be a canonical UUID")
		}
	}
	defaultTenantID := getEnv("DEFAULT_TENANT_ID", "default")
	tenantIsolation := getBoolEnv("TARGET_TENANT_ISOLATION", false)
	targetDir := strings.TrimSpace(os.Getenv("TARGET_KUBECONFIG_DIR"))
	if targetDir != "" {
		log.Printf("kubernetes target kubeconfig directory %s (hot reload enabled)", targetDir)
	}
	buildTarget := func(path string) (provider.ExecutorAPI, error) {
		restConfig, err := kubernetesConfig(path)
		if err != nil {
			return nil, err
		}
		executor, _, err := newExecutor(restConfig, cfg)
		return executor, err
	}

	authenticator, err := loadServiceAuthenticator("hnb-kubernetes-provider")
	if err != nil {
		log.Fatalf("service identity: %v", err)
	}
	handler := iam.RequireServiceIdentity(authenticator, iam.ActionExecute, iam.RuntimeExecutionScope(64<<10), "/healthz")(
		provider.NewHandler(provider.NewReloadingMultiExecutor(defaultExecutor, defaultTargetID, defaultTenantID, tenantIsolation, targetDir, buildTarget)),
	)
	server := &http.Server{Addr: cfg.ListenAddress, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("kubernetes-provider listening on %s", cfg.ListenAddress)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

func newExecutor(restConfig *rest.Config, cfg provider.Config) (*provider.Executor, kubernetes.Interface, error) {
	client, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, nil, err
	}
	dynClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, nil, err
	}
	return provider.NewExecutorWithDynamic(client, dynClient, cfg.AllowedNamespaces, cfg.MaxReplicas), client, nil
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
	interval, err := iam.ParseKeyReloadInterval(envOrDefault("API_TOKEN_KEY_RELOAD_INTERVAL", "5s"))
	if err != nil {
		return nil, err
	}
	keys, err := iam.LoadReloadingKeySet(context.Background(), iam.ReloadingKeySetConfig{ManifestPath: manifestPath, Issuer: issuer, OnSuccess: func(stats iam.KeyReloadStats) {
		log.Printf("identity key manifest generation %d loaded", stats.Generation)
	}})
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

func getBoolEnv(key string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch value {
	case "":
		return fallback
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		log.Printf("invalid %s=%q; using %t", key, value, fallback)
		return fallback
	}
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func kubernetesConfig(path string) (*rest.Config, error) {
	if path != "" {
		return clientcmd.BuildConfigFromFlags("", path)
	}
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return rest.InClusterConfig()
	}
	return clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
}
