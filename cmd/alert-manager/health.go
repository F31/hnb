package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

func readinessHandler(db *sql.DB, natsConnected func() bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		ready := true
		components := map[string]string{"postgres": "ok", "nats": "ok"}
		if err := db.PingContext(ctx); err != nil {
			components["postgres"] = "unavailable"
			ready = false
		}
		if natsConnected != nil && !natsConnected() {
			components["nats"] = "disconnected"
			ready = false
		}
		status := "ready"
		code := http.StatusOK
		if !ready {
			status = "not_ready"
			code = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]any{"status": status, "components": components})
	}
}
