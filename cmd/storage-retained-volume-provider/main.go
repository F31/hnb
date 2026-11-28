package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/F31/hnb/cmd/storage-retained-volume-provider/internal/provider"
	"github.com/F31/hnb/pkg/iam"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	providerID := getEnv("PROVIDER_ID", "storage.retained-volume.kubernetes")
	targetID := os.Getenv("TARGET_ID")
	kubeconfig := os.Getenv("KUBECONFIG_FILE")
	if targetID == "" || kubeconfig == "" {
		log.Fatal("TARGET_ID and KUBECONFIG_FILE are required")
	}
	restConfig, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		log.Fatalf("kubeconfig: %v", err)
	}
	kube, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		log.Fatalf("kubernetes client: %v", err)
	}
	executor, err := provider.NewExecutor(provider.Config{ProviderID: providerID, TargetID: targetID}, kube)
	if err != nil {
		log.Fatal(err)
	}
	authenticator, err := loadServiceAuthenticator(providerID)
	if err != nil {
		log.Fatal(err)
	}
	handler := iam.RequireServiceIdentity(authenticator, iam.ActionExecute, iam.RuntimeExecutionScope(provider.ExecuteBodyLimit), "/healthz")(executor.Handler())
	server := &http.Server{Addr: getEnv("LISTEN_ADDRESS", ":18083"), Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("storage retained-volume provider %s listening on %s", providerID, server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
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
		ManifestPath: manifestPath,
		Issuer:       issuer,
		OnSuccess: func(stats iam.KeyReloadStats) {
			log.Printf("identity key manifest generation %d loaded", stats.Generation)
		},
	})
	if err != nil {
		return nil, err
	}
	if err := keys.StartPolling(context.Background(), interval, func(err error) {
		log.Printf("identity key manifest reload failed: %v", err)
	}); err != nil {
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
