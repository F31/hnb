package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/F31/hnb/cmd/edge-provider/internal/provider"
	"github.com/F31/hnb/pkg/iam"
	"github.com/F31/hnb/pkg/providerruntime"
)

func main() {
	cfg, err := provider.LoadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	k8sClient, dynamicClient, restMapper, err := provider.NewCloudCoreClient(cfg.CloudCoreEndpoint, cfg.Kubeconfig)
	if err != nil {
		log.Fatalf("cloudcore client: %v", err)
	}

	version, err := k8sClient.Discovery().ServerVersion()
	if err != nil {
		log.Fatalf("cloudcore connection: %v", err)
	}
	log.Printf("connected to CloudCore %s", version.GitVersion)

	executor := provider.NewExecutor(k8sClient, dynamicClient, restMapper, cfg.AllowedNamespaces, cfg.MaxReplicas)
	authenticator, err := providerruntime.LoadServiceAuthenticatorFromEnv("hnb-edge-provider")
	if err != nil {
		log.Fatalf("service identity: %v", err)
	}
	shutdownTracing, err := providerruntime.InitTracing(context.Background())
	if err != nil {
		log.Fatalf("tracing: %v", err)
	}
	defer func() { _ = shutdownTracing(context.Background()) }()
	handler := providerruntime.TracedHandler("edge-provider",
		iam.RequireServiceIdentity(authenticator, iam.ActionExecute, iam.RuntimeExecutionScope(64<<10), "/healthz")(provider.NewHandler(executor)))
	server := &http.Server{Addr: cfg.ListenAddress, Handler: handler, ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	log.Printf("edge-provider listening on %s (CloudCore: %s)", cfg.ListenAddress, cfg.CloudCoreEndpoint)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

func loadServiceAuthenticator(expectedAudience string) (*iam.ServiceAuthenticator, error) {
	return providerruntime.LoadServiceAuthenticatorFromEnv(expectedAudience)
}
