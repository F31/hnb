package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var componentReady = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: "hnb_component_ready",
	Help: "Whether a platform dependency is currently ready (1 ready, 0 not ready).",
}, []string{"component"})

func runReadinessMetrics(ctx context.Context, db *sql.DB, natsConnected func() bool, interval time.Duration) {
	if interval <= 0 {
		return
	}
	probeReadiness(ctx, db, natsConnected)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probeReadiness(ctx, db, natsConnected)
		}
	}
}

func probeReadiness(ctx context.Context, db *sql.DB, natsConnected func() bool) {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	postgres := 1.0
	if err := db.PingContext(probeCtx); err != nil {
		postgres = 0
	}
	componentReady.WithLabelValues("postgres").Set(postgres)
	nats := 1.0
	if natsConnected != nil && !natsConnected() {
		nats = 0
	}
	componentReady.WithLabelValues("nats").Set(nats)
}

func registerReadinessMetrics() {
	if err := prometheus.Register(componentReady); err != nil {
		log.Printf("[metrics] readiness register: %v", err)
	}
}
