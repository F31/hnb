package main

import (
	"context"
	"database/sql"
	"log"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/F31/hnb/cmd/extension-controller/internal/config"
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

	healthHandler := dbpkg.WithHealth(providerruntime.HealthMux(nil), db, nc.IsConnected)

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
			return providerruntime.RunHTTPServer(ctx, "extension-health", ":8081", healthHandler)
		}},
		providerruntime.RoleFunc{RoleName: "extension-metrics", RunFunc: func(ctx context.Context) error {
			return providerruntime.RunHTTPServer(ctx, "extension-metrics", cfg.ListenAddr, providerruntime.HealthMux(nil))
		}},
	}
	log.Println("extension-controller starting")
	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("extension-controller failed: %v", err)
	}
	log.Println("extension-controller stopped")
}
