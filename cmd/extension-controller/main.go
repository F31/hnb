package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/F31/hnb/cmd/extension-controller/internal/config"
	"github.com/F31/hnb/cmd/extension-controller/internal/metrics"
	"github.com/F31/hnb/cmd/extension-controller/internal/nats"
	dbpkg "github.com/F31/hnb/pkg/db"
	"github.com/F31/hnb/pkg/extension"
	"github.com/F31/hnb/pkg/messaging"
	"github.com/F31/hnb/pkg/providerruntime"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := sql.Open("postgres", cfg.DBDSN)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	if err := dbpkg.WaitForReady(context.Background(), db); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	nc, err := messaging.ConnectNATSFromEnv(cfg.NATSURL)
	if err != nil {
		log.Fatalf("nats: %v", err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatalf("jetstream: %v", err)
	}

	extStore := extension.NewExtensionDBStore(db)
	extManager := extension.NewExtensionManager(extStore, nc, js)
	extWorker := nats.NewWorker(extManager, nc, js)
	extReconciler := extension.NewExtensionReconciler(extManager, extStore, time.Duration(cfg.ReconcileInterval)*time.Second)

	metrics.Serve(cfg.ListenAddr)
	healthServer := &http.Server{Addr: ":8081", ReadHeaderTimeout: 5 * time.Second,
		Handler: dbpkg.WithHealth(http.NotFoundHandler(), db, nc.IsConnected)}
	defer healthServer.Close()
	go func() {
		if err := healthServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("health server: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	roles := []providerruntime.Role{
		providerruntime.RoleFunc{RoleName: "extension-worker", RunFunc: func(ctx context.Context) error {
			return extWorker.Start(ctx)
		}},
		providerruntime.RoleFunc{RoleName: "extension-reconciler", RunFunc: func(ctx context.Context) error {
			extReconciler.Start(ctx)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "extension-health", RunFunc: func(ctx context.Context) error {
			go func() {
				<-ctx.Done()
				shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = healthServer.Shutdown(shutdown)
			}()
			if err := healthServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return err
			}
			return nil
		}},
	}
	log.Println("extension-controller starting")
	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("extension-controller failed: %v", err)
	}
	log.Println("extension-controller stopped")
}
