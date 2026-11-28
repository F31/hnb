package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	gnats "github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/F31/hnb/cmd/alert-manager/internal/config"
	"github.com/F31/hnb/pkg/alert"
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

	if err := db.Ping(); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	nc, err := messaging.ConnectNATSFromEnv(cfg.NATSURL)
	if err != nil {
		log.Fatalf("nats: %v", err)
	}
	defer nc.Close()

	store := alert.NewAlertDBStore(db)
	if err := store.Migrate(); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	// Canonical notification channels are tenant-scoped and hold only SecretReference metadata.
	// Delivery workers resolve those references; this process never loads channel secrets.
	notifier := alert.NewNotifier(nil)
	manager := alert.NewAlertManager(store, notifier)
	reconciler := alert.NewAlertReconciler(manager, cfg.EvalInterval)

	// Subscribe to NATS alert events
	subscribeNATS(nc, manager)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	registerReadinessMetrics()
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", readinessHandler(db, nc.IsConnected))
	mux.HandleFunc("GET /api/v1/alerts/rules", func(w http.ResponseWriter, r *http.Request) {
		rules, _ := manager.ListRules()
		json.NewEncoder(w).Encode(rules)
	})
	mux.HandleFunc("GET /api/v1/alerts/events", func(w http.ResponseWriter, r *http.Request) {
		events, _ := manager.ListEvents("", "", 100)
		json.NewEncoder(w).Encode(events)
	})
	mux.HandleFunc("POST /api/v1/alerts/alertmanager", ingestAlertmanager(manager, cfg.AlertmanagerToken, cfg.AlertmanagerTenantID))
	mux.HandleFunc("POST /api/v1/alerts/drill", alertDrillHandler(manager, cfg.AlertDrillToken))
	mux.HandleFunc("POST /api/v1/alerts/events/{id}/acknowledge", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		userID := r.URL.Query().Get("user_id")
		if err := manager.Acknowledge(id, userID); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "acknowledged"})
	})

	var email emailSender
	if cfg.SMTPAddr != "" {
		email = newSMTPEmailSender(cfg.SMTPAddr, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPTLSMode)
	}
	roles := []providerruntime.Role{
		providerruntime.RoleFunc{RoleName: "alert-manager-http", RunFunc: func(ctx context.Context) error {
			return providerruntime.RunHTTPServer(ctx, "alert-manager", cfg.ListenAddr, mux)
		}},
		providerruntime.RoleFunc{RoleName: "alert-manager-reconciler", RunFunc: func(ctx context.Context) error {
			reconciler.Start(ctx)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "alert-notification-dispatcher", RunFunc: func(ctx context.Context) error {
			newNotificationDispatcher(db, cfg.NotificationInterval, email, cfg.SMTPFrom).Run(ctx)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "alert-slo-snapshotter", RunFunc: func(ctx context.Context) error {
			newSLOSnapshotter(db, cfg.SLOSnapshotInterval).Run(ctx)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "alert-silence-syncer", RunFunc: func(ctx context.Context) error {
			newSilenceSyncer(db, cfg.AlertmanagerAPIURL, cfg.AlertmanagerTenantID, cfg.AlertmanagerAPIUser, cfg.AlertmanagerAPIPass, cfg.SilenceSyncInterval).Run(ctx)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "alert-readiness-metrics", RunFunc: func(ctx context.Context) error {
			runReadinessMetrics(ctx, db, nc.IsConnected, 15*time.Second)
			return nil
		}},
		providerruntime.RoleFunc{RoleName: "alert-ops-evaluator", RunFunc: func(ctx context.Context) error {
			alert.NewOpsEvaluator(db, manager, cfg.OpsAlertInterval).
				WithNATSStatus(nc.IsConnected).
				WithHarborHealth(cfg.HarborHealthURL).Run(ctx)
			return nil
		}},
	}
	log.Printf("alert-manager starting on %s", cfg.ListenAddr)
	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("alert-manager failed: %v", err)
	}
	log.Println("alert-manager stopped")
}

func subscribeNATS(nc *gnats.Conn, manager *alert.AlertManager) {
	nc.Subscribe("hnb.alert.fire", func(msg *gnats.Msg) {
		var event alert.AlertEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			log.Printf("[alert-nats] unmarshal: %v", err)
			return
		}
		manager.FireEvent(&event)
	})

	nc.Subscribe("hnb.alert.resolve", func(msg *gnats.Msg) {
		var payload struct {
			RuleID string `json:"rule_id"`
		}
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("[alert-nats] unmarshal: %v", err)
			return
		}
		manager.ResolveEvent(payload.RuleID)
	})

	log.Println("[alert-nats] subscribed to hnb.alert.>")
}
