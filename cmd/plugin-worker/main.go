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
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/F31/hnb/cmd/plugin-worker/internal/config"
	"github.com/F31/hnb/cmd/plugin-worker/internal/worker"
	"github.com/F31/hnb/pkg/kms"
	"github.com/F31/hnb/pkg/messaging"
	"github.com/F31/hnb/pkg/providerruntime"
)

func main() {
	cfg := config.Load()

	db, err := sql.Open("postgres", cfg.DBDSN)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	var cipher kms.Decrypter
	if key, kerr := kms.MasterKeyFromHex(cfg.MasterKeyHex); kerr == nil {
		cipher, err = kms.NewAESGCM(key)
		if err != nil {
			log.Fatalf("kms: %v", err)
		}
	} else if cfg.MasterKeyHex != "" {
		log.Fatalf("kms: %v", kerr)
	}

	nc, err := messaging.ConnectNATSFromEnv(cfg.NATSURL)
	if err != nil {
		log.Fatalf("nats: %v", err)
	}
	defer nc.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	roles := []providerruntime.Role{
		providerruntime.RoleFunc{RoleName: "plugin-worker", RunFunc: func(ctx context.Context) error {
			return worker.New(db, cipher, nc, cfg.HelmPath, cfg.KubeconfigDir, cfg.DryRun).Start(ctx)
		}},
	}
	if cfg.ListenAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.Handler())
		metricsServer := &http.Server{Addr: cfg.ListenAddr, Handler: mux}
		roles = append(roles, providerruntime.RoleFunc{RoleName: "plugin-metrics", RunFunc: func(ctx context.Context) error {
			go func() {
				<-ctx.Done()
				shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = metricsServer.Shutdown(shutdown)
			}()
			log.Printf("[plugin-worker] metrics on %s", cfg.ListenAddr)
			if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return err
			}
			return nil
		}})
	}
	log.Println("[plugin-worker] starting")
	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("plugin-worker failed: %v", err)
	}
	log.Println("[plugin-worker] stopped")
}
