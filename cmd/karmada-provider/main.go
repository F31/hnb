package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	natslib "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/F31/hnb/cmd/karmada-provider/internal/fleetcompat"
	"github.com/F31/hnb/cmd/karmada-provider/internal/provider"
	"github.com/F31/hnb/pkg/providerruntime"
)

const (
	defaultMemberStatusSubject  = "hnb.karmada.members"
	defaultMemberStatusInterval = 30 * time.Second
)

type Config struct {
	NATSURL              string
	Kubeconfig           string
	WorkerID             string
	NATSUserFile         string
	NATSPasswordFile     string
	NATSCAFile           string
	NATSCertFile         string
	NATSKeyFile          string
	NATSStreamReplicas   int
	MemberStatusSubject  string
	MemberStatusInterval time.Duration
}

func loadConfig() *Config {
	return &Config{
		NATSURL:              getEnv("NATS_URL", "nats://localhost:4222"),
		Kubeconfig:           firstEnv("KARMADA_KUBECONFIG", "KUBECONFIG"),
		WorkerID:             fmt.Sprintf("karmada-%s", uuid.New().String()[:8]),
		NATSUserFile:         os.Getenv("NATS_USER_FILE"),
		NATSPasswordFile:     os.Getenv("NATS_PASSWORD_FILE"),
		NATSCAFile:           os.Getenv("NATS_CA_FILE"),
		NATSCertFile:         os.Getenv("NATS_CERT_FILE"),
		NATSKeyFile:          os.Getenv("NATS_KEY_FILE"),
		NATSStreamReplicas:   getIntEnv("NATS_STREAM_REPLICAS", 1),
		MemberStatusSubject:  getEnv("KARMADA_MEMBER_STATUS_SUBJECT", defaultMemberStatusSubject),
		MemberStatusInterval: getDurationEnv("KARMADA_MEMBER_STATUS_INTERVAL", defaultMemberStatusInterval),
	}
}

// fleetBackend reads the declared backend selector. Defaulting to karmada keeps
// existing installs working; anything not in the compatibility contract is
// rejected by fleetcompat with a stable reason code.
func fleetBackend() fleetcompat.Backend {
	return fleetcompat.Backend(strings.ToLower(strings.TrimSpace(getEnv("FLEET_BACKEND", string(fleetcompat.BackendKarmada)))))
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 5 {
		log.Printf("invalid %s=%q; using %d", key, value, fallback)
		return fallback
	}
	return parsed
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		log.Printf("invalid %s=%q; using %s", key, value, fallback)
		return fallback
	}
	return parsed
}

type StepRequest struct {
	OperationID    string            `json:"operation_id"`
	StepID         string            `json:"step_id"`
	StepType       string            `json:"step_type"`
	IdempotencyKey string            `json:"idempotency_key"`
	TenantID       string            `json:"tenant_id"`
	Namespace      string            `json:"namespace"`
	ResourceName   string            `json:"resource_name"`
	ClusterLabels  map[string]string `json:"cluster_labels"`
	ClusterNames   []string          `json:"cluster_names"`
	Placement      string            `json:"placement"`
}

func main() {
	cfg := loadConfig()

	natsOpts, err := natsOptions(cfg)
	if err != nil {
		log.Fatalf("nats options: %v", err)
	}
	nc, err := natslib.Connect(cfg.NATSURL, natsOpts...)
	if err != nil {
		log.Fatalf("nats: %v", err)
	}
	defer nc.Close()

	if cfg.Kubeconfig == "" {
		log.Printf("KARMADA_KUBECONFIG is empty; falling back to in-cluster Kubernetes config")
	}
	prop, err := provider.NewPropagator(cfg.Kubeconfig)
	if err != nil {
		log.Fatalf("propagator: %v", err)
	}

	// Fail closed before consuming a single message. An adapter pointed at an
	// incompatible fleet backend must not half-work: a rejected PropagationPolicy
	// after a successful Operation submit is a silent split brain.
	report, err := fleetcompat.VerifyWith(fleetBackend(), prop.ServedResources)
	if err != nil {
		log.Fatalf("fleet backend preflight: %v", err)
	}
	log.Printf("fleet backend %s verified (%s); served=%v", report.Backend, report.State, report.Served)
	if len(report.UntestedServed) > 0 {
		log.Printf("fleet backend %s also serves untested api versions %v; upgrade the adapter before relying on them",
			report.Backend, report.UntestedServed)
	}

	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatalf("jetstream: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:       "KARMADA",
		Subjects:   []string{"hnb.karmada.*"},
		Storage:    jetstream.FileStorage,
		MaxMsgs:    10000,
		MaxAge:     72 * time.Hour,
		Duplicates: 5 * time.Minute,
		Replicas:   cfg.NATSStreamReplicas,
	})
	if err != nil {
		log.Fatalf("stream: %v", err)
	}

	cons, err := js.CreateOrUpdateConsumer(ctx, "KARMADA", jetstream.ConsumerConfig{
		Name:          fmt.Sprintf("karmada-worker-%s", cfg.WorkerID),
		Durable:       fmt.Sprintf("karmada-worker-%s", cfg.WorkerID),
		AckPolicy:     jetstream.AckExplicitPolicy,
		MaxDeliver:    3,
		BackOff:       []time.Duration{5 * time.Second, 30 * time.Second, 5 * time.Minute},
		FilterSubject: "hnb.karmada.propagate",
	})
	if err != nil {
		log.Fatalf("consumer: %v", err)
	}

	consumerRole := providerruntime.RoleFunc{RoleName: "karmada-consumer", RunFunc: func(ctx context.Context) error {
		cc, err := cons.Consume(func(msg jetstream.Msg) {
			var req StepRequest
			if err := json.Unmarshal(msg.Data(), &req); err != nil {
				log.Printf("bad message: %v", err)
				msg.Nak()
				return
			}

			log.Printf("propagate: %s/%s to clusters labels=%v names=%v", req.Namespace, req.ResourceName, req.ClusterLabels, req.ClusterNames)

			if err := prop.ApplyPropagationPolicyWithClusters(ctx, req.ResourceName, req.Namespace, req.ClusterLabels, req.ClusterNames, req.Placement); err != nil {
				log.Printf("propagate error: %v", err)
				msg.Nak()
				return
			}

			payload, _ := json.Marshal(map[string]any{
				"operation_id":  req.OperationID,
				"step_id":       req.StepID,
				"status":        "succeeded",
				"resource_name": req.ResourceName,
				"namespace":     req.Namespace,
			})
			_, _ = js.Publish(ctx, "hnb.karmada.propagated", payload)
			msg.Ack()
		})
		if err != nil {
			return fmt.Errorf("consume: %w", err)
		}
		<-ctx.Done()
		cc.Stop()
		return nil
	}}
	memberRole := providerruntime.RoleFunc{RoleName: "karmada-member-status", RunFunc: func(ctx context.Context) error {
		publishMemberStatus(ctx, js, prop, cfg.MemberStatusSubject, cfg.MemberStatusInterval)
		return nil
	}}

	log.Printf("karmada-provider [%s] starting", cfg.WorkerID)
	if err := providerruntime.RunRoles(ctx, consumerRole, memberRole); err != nil {
		log.Fatalf("karmada role: %v", err)
	}
	log.Println("karmada-provider stopped")
}

func publishMemberStatus(ctx context.Context, js jetstream.JetStream, prop *provider.Propagator, subject string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	publish := func() {
		members, err := prop.ListMemberClusters(ctx)
		if err != nil {
			log.Printf("member status: %v", err)
			return
		}
		payload, err := json.Marshal(map[string]any{
			"observed_at": time.Now().UTC().Format(time.RFC3339),
			"members":     members,
		})
		if err != nil {
			log.Printf("member status marshal: %v", err)
			return
		}
		if _, err := js.Publish(ctx, subject, payload); err != nil {
			log.Printf("member status publish: %v", err)
		}
	}

	publish()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			publish()
		}
	}
}

func natsOptions(cfg *Config) ([]natslib.Option, error) {
	var opts []natslib.Option
	if cfg.NATSUserFile != "" || cfg.NATSPasswordFile != "" {
		if cfg.NATSUserFile == "" || cfg.NATSPasswordFile == "" {
			return nil, fmt.Errorf("NATS_USER_FILE and NATS_PASSWORD_FILE must be set together")
		}
		user, err := os.ReadFile(cfg.NATSUserFile)
		if err != nil {
			return nil, fmt.Errorf("read NATS user: %w", err)
		}
		password, err := os.ReadFile(cfg.NATSPasswordFile)
		if err != nil {
			return nil, fmt.Errorf("read NATS password: %w", err)
		}
		opts = append(opts, natslib.UserInfo(strings.TrimSpace(string(user)), strings.TrimSpace(string(password))))
	}

	if cfg.NATSCertFile != "" || cfg.NATSKeyFile != "" || cfg.NATSCAFile != "" {
		if cfg.NATSCertFile == "" || cfg.NATSKeyFile == "" || cfg.NATSCAFile == "" {
			return nil, fmt.Errorf("NATS_CA_FILE, NATS_CERT_FILE and NATS_KEY_FILE must be set together")
		}
		cert, err := tls.LoadX509KeyPair(cfg.NATSCertFile, cfg.NATSKeyFile)
		if err != nil {
			return nil, fmt.Errorf("load NATS client certificate: %w", err)
		}
		caPEM, err := os.ReadFile(cfg.NATSCAFile)
		if err != nil {
			return nil, fmt.Errorf("read NATS CA: %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("parse NATS CA")
		}
		opts = append(opts, natslib.Secure(&tls.Config{
			Certificates: []tls.Certificate{cert},
			RootCAs:      roots,
			MinVersion:   tls.VersionTLS12,
		}))
	}
	return opts, nil
}
