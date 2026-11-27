package config

import (
	"flag"
	"fmt"
	"net"
	"net/mail"
	"os"
	"time"
)

type Config struct {
	ListenAddr           string
	DBDSN                string
	NATSURL              string
	EvalInterval         time.Duration
	AlertmanagerToken    string
	AlertmanagerTenantID string
	NotificationInterval time.Duration
	SLOSnapshotInterval  time.Duration
	SMTPAddr             string
	SMTPFrom             string
	SMTPUsername         string
	SMTPPassword         string
	SMTPTLSMode          string
	AlertmanagerAPIURL   string
	AlertmanagerAPIUser  string
	AlertmanagerAPIPass  string
	SilenceSyncInterval  time.Duration
	OpsAlertInterval     time.Duration
	HarborHealthURL      string
	AlertDrillToken      string
}

func Load() (*Config, error) {
	cfg := &Config{}

	flag.StringVar(&cfg.ListenAddr, "listen", envOrDefault("LISTEN_ADDR", ":8080"), "HTTP listen address")
	flag.StringVar(&cfg.DBDSN, "db-dsn", envOrDefault("DB_DSN", ""), "PostgreSQL DSN")
	flag.StringVar(&cfg.NATSURL, "nats-url", envOrDefault("NATS_URL", "nats://localhost:4222"), "NATS server URL")
	flag.DurationVar(&cfg.EvalInterval, "eval-interval", envOrDefaultDuration("EVAL_INTERVAL", 30*time.Second), "Alert evaluation interval")
	flag.StringVar(&cfg.AlertmanagerToken, "alertmanager-token", envOrDefault("ALERTMANAGER_WEBHOOK_TOKEN", ""), "Bearer token for Alertmanager webhook ingestion")
	flag.StringVar(&cfg.AlertmanagerTenantID, "alertmanager-tenant-id", envOrDefault("ALERTMANAGER_TENANT_ID", ""), "Trusted tenant ID injected into Alertmanager events")
	flag.DurationVar(&cfg.NotificationInterval, "notification-interval", envOrDefaultDuration("NOTIFICATION_INTERVAL", 10*time.Second), "Notification delivery poll interval")
	flag.DurationVar(&cfg.SLOSnapshotInterval, "slo-snapshot-interval", envOrDefaultDuration("SLO_SNAPSHOT_INTERVAL", 5*time.Minute), "Operation SLO snapshot interval")
	flag.StringVar(&cfg.SMTPAddr, "smtp-addr", envOrDefault("SMTP_ADDR", ""), "SMTP server host:port")
	flag.StringVar(&cfg.SMTPFrom, "smtp-from", envOrDefault("SMTP_FROM", ""), "Email sender address")
	flag.StringVar(&cfg.SMTPUsername, "smtp-username", envOrDefault("SMTP_USERNAME", ""), "SMTP username")
	flag.StringVar(&cfg.SMTPPassword, "smtp-password", envOrDefault("SMTP_PASSWORD", ""), "SMTP password")
	flag.StringVar(&cfg.SMTPTLSMode, "smtp-tls-mode", envOrDefault("SMTP_TLS_MODE", "starttls"), "SMTP TLS mode: starttls or none")
	flag.StringVar(&cfg.AlertmanagerAPIURL, "alertmanager-api-url", envOrDefault("ALERTMANAGER_API_URL", ""), "Alertmanager API base URL for silence sync")
	flag.StringVar(&cfg.AlertmanagerAPIUser, "alertmanager-api-username", envOrDefault("ALERTMANAGER_API_USERNAME", ""), "Alertmanager API username")
	flag.StringVar(&cfg.AlertmanagerAPIPass, "alertmanager-api-password", envOrDefault("ALERTMANAGER_API_PASSWORD", ""), "Alertmanager API password")
	flag.DurationVar(&cfg.SilenceSyncInterval, "silence-sync-interval", envOrDefaultDuration("SILENCE_SYNC_INTERVAL", time.Minute), "Alertmanager silence sync interval")
	flag.DurationVar(&cfg.OpsAlertInterval, "ops-alert-interval", envOrDefaultDuration("OPS_ALERT_INTERVAL", time.Minute), "Runtime target/node/outbox alert evaluation interval")
	flag.StringVar(&cfg.HarborHealthURL, "harbor-health-url", envOrDefault("HARBOR_HEALTH_URL", ""), "Optional Harbor health endpoint for alerting")
	flag.StringVar(&cfg.AlertDrillToken, "alert-drill-token", envOrDefault("ALERT_DRILL_TOKEN", ""), "Bearer token for controlled notification drills")

	flag.Parse()

	if cfg.DBDSN == "" {
		return nil, fmt.Errorf("DB_DSN is required")
	}
	if cfg.SMTPAddr != "" && cfg.SMTPFrom == "" {
		return nil, fmt.Errorf("SMTP_FROM is required when SMTP_ADDR is set")
	}
	if cfg.SMTPAddr != "" {
		if _, _, err := net.SplitHostPort(cfg.SMTPAddr); err != nil {
			return nil, fmt.Errorf("SMTP_ADDR must be host:port: %w", err)
		}
		parsed, err := mail.ParseAddress(cfg.SMTPFrom)
		if err != nil {
			return nil, fmt.Errorf("SMTP_FROM is not a valid address: %w", err)
		}
		cfg.SMTPFrom = parsed.Address
	}
	if cfg.SMTPTLSMode != "" && cfg.SMTPTLSMode != "starttls" && cfg.SMTPTLSMode != "none" {
		return nil, fmt.Errorf("SMTP_TLS_MODE must be starttls or none")
	}
	if cfg.AlertmanagerAPIURL != "" && cfg.AlertmanagerTenantID == "" {
		return nil, fmt.Errorf("ALERTMANAGER_TENANT_ID is required when ALERTMANAGER_API_URL is set")
	}

	return cfg, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envOrDefaultDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		d, err := time.ParseDuration(v)
		if err == nil {
			return d
		}
	}
	return def
}
