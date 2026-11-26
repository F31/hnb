package main

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/F31/hnb/cmd/cluster-agent/internal/config"
	"github.com/F31/hnb/cmd/cluster-agent/internal/observer"
)

type certificateMetricsHandler struct {
	discovery *observer.KubeDiscovery
	tenantID  string
	targetID  string
	ttl       time.Duration

	mu        sync.Mutex
	facts     []observer.GatewayTLSCertificate
	refreshed time.Time
}

func newCertificateMetricsHandler(discovery *observer.KubeDiscovery, tenantID, targetID string, ttl time.Duration) *certificateMetricsHandler {
	return &certificateMetricsHandler{discovery: discovery, tenantID: tenantID, targetID: targetID, ttl: ttl}
}

func (h *certificateMetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(h.refreshed) >= h.ttl {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		facts, err := h.discovery.DiscoverGatewayTLSCertificates(ctx, h.tenantID, h.targetID)
		cancel()
		if err != nil {
			log.Printf("[metrics] certificate discovery: %v", err)
		} else {
			h.facts = facts
			h.refreshed = time.Now()
		}
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Write([]byte(observer.RenderCertificateMetrics(h.facts)))
}

func startMetricsServer(ctx context.Context, cfg *config.Config) {
	if cfg.MetricsListenAddr == "" {
		return
	}
	client, err := newKubeHTTPClient(cfg.KubeCAFile, 15*time.Second)
	if err != nil {
		log.Printf("[metrics] kube client: %v", err)
		return
	}
	discovery := observer.NewKubeDiscoveryWithClient(cfg.KubeAPI, cfg.KubeToken, client)
	mux := http.NewServeMux()
	mux.Handle("/metrics", newCertificateMetricsHandler(discovery, cfg.TenantID, cfg.ClusterID, 5*time.Minute))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	server := &http.Server{Addr: cfg.MetricsListenAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[metrics] serve: %v", err)
		}
	}()
	log.Printf("[metrics] certificate exporter listening on %s", cfg.MetricsListenAddr)
}
