package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/alert"
)

type drillIngestor interface {
	IngestSourceEvent(tenantID, source, fingerprint string, event *alert.AlertEvent) error
}

func alertDrillHandler(ingestor drillIngestor, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.Error(w, "alert drill is not configured", http.StatusServiceUnavailable)
			return
		}
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		provided := strings.TrimPrefix(header, "Bearer ")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var input struct {
			TenantID string `json:"tenantId"`
			Severity string `json:"severity"`
			Summary  string `json:"summary"`
			Status   string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil && err != io.EOF {
			http.Error(w, "invalid drill payload", http.StatusBadRequest)
			return
		}
		input.TenantID = strings.TrimSpace(input.TenantID)
		if input.TenantID == "" {
			http.Error(w, "tenantId is required", http.StatusBadRequest)
			return
		}
		severity := alert.Severity(input.Severity)
		if severity != alert.SeverityCritical && severity != alert.SeverityWarning && severity != alert.SeverityInfo {
			severity = alert.SeverityWarning
		}
		summary := strings.TrimSpace(input.Summary)
		if summary == "" {
			summary = "HNB notification drill"
		}
		status := alert.StatusFiring
		var resolvedAt *time.Time
		if input.Status == "resolved" {
			now := time.Now().UTC()
			status = alert.StatusResolved
			resolvedAt = &now
		}
		event := alert.AlertEvent{
			RuleName: "Notification Drill", Severity: severity, Status: status,
			Message: summary, Labels: map[string]string{"tenant_id": input.TenantID, "drill": "true"},
			Annotations: map[string]string{"summary": summary}, StartedAt: time.Now().UTC(), ResolvedAt: resolvedAt,
		}
		if err := ingestor.IngestSourceEvent(input.TenantID, "drill", "notification-drill", &event); err != nil {
			http.Error(w, "drill alert could not be persisted", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": string(status), "eventId": event.ID})
	}
}
