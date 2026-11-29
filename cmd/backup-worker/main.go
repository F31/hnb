package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/F31/hnb/pkg/providerruntime"
)

type config struct {
	DSN        string
	Dir        string
	PGDump     string
	Prefix     string
	Interval   time.Duration
	Retention  time.Duration
	ListenAddr string
}

func loadConfig() config {
	return config{
		DSN:        os.Getenv("DB_DSN"),
		Dir:        getEnv("BACKUP_DIR", "/var/lib/hnb-backup"),
		PGDump:     getEnv("PG_DUMP", "pg_dump"),
		Prefix:     getEnv("BACKUP_PREFIX", "postgres"),
		Interval:   durationEnv("BACKUP_INTERVAL", 24*time.Hour),
		Retention:  durationEnv("BACKUP_RETENTION", 7*24*time.Hour),
		ListenAddr: getEnv("LISTEN_ADDRESS", ":8081"),
	}
}

func main() {
	cfg := loadConfig()
	if cfg.DSN == "" {
		log.Fatal("DB_DSN is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	roles := []providerruntime.Role{
		providerruntime.RoleFunc{RoleName: "backup-postgres", RunFunc: func(ctx context.Context) error {
			return runSchedule(ctx, cfg)
		}},
		providerruntime.RoleFunc{RoleName: "backup-health", RunFunc: func(ctx context.Context) error {
			return providerruntime.RunHTTPServer(ctx, "backup-health", cfg.ListenAddr, providerruntime.HealthMux(nil))
		}},
	}
	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("backup-worker failed: %v", err)
	}
}

func runSchedule(ctx context.Context, cfg config) error {
	run := func() {
		started := time.Now()
		artifact, err := DumpPostgres(ctx, cfg.DSN, cfg.Dir, cfg.Prefix, cfg.PGDump, cfg.Retention)
		if err != nil {
			log.Printf("[backup] postgres dump failed: %v", err)
			return
		}
		log.Printf("[backup] postgres dump %s digest=%s size=%d duration=%s", artifact.Path, artifact.Digest, artifact.Size, time.Since(started))
		if err := PrunePostgresBackups(cfg.Dir, time.Now()); err != nil {
			log.Printf("[backup] retention failed: %v", err)
		}
	}
	run()
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			run()
		}
	}
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
