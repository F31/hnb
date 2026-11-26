package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/alert"
)

type alertmanagerPayload struct {
	Status string              `json:"status"`
	Alerts []alertmanagerAlert `json:"alerts"`
}

type alertmanagerAlert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	EndsAt      time.Time         `json:"endsAt"`
	Fingerprint string            `json:"fingerprint"`
}

func ingestAlertmanager(manager *alert.AlertManager, token, tenantID string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" || tenantID == "" {
			http.Error(w, "alertmanager ingestion is not configured", http.StatusServiceUnavailable)
			return
		}
		provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var payload alertmanagerPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "invalid alertmanager payload", http.StatusBadRequest)
			return
		}
		for _, item := range payload.Alerts {
			fingerprint, event := mapAlertmanagerAlert(item, tenantID)
			if err := manager.IngestEvent(tenantID, fingerprint, &event); err != nil {
				http.Error(w, "alertmanager event could not be persisted", http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"accepted": len(payload.Alerts)})
	}
}

func mapAlertmanagerAlert(item alertmanagerAlert, tenantID string) (string, alert.AlertEvent) {
	labels := make(map[string]string, len(item.Labels))
	for key, value := range item.Labels {
		labels[key] = value
	}
	annotations := make(map[string]string, len(item.Annotations))
	for key, value := range item.Annotations {
		annotations[key] = value
	}
	labels["tenant_id"] = tenantID
	fingerprint := item.Fingerprint
	if fingerprint == "" {
		fingerprint = alertFingerprint(labels)
	}
	status := alert.StatusFiring
	var resolvedAt *time.Time
	if item.Status == "resolved" {
		status = alert.StatusResolved
		if !item.EndsAt.IsZero() {
			resolvedAt = &item.EndsAt
		}
	}
	startedAt := item.StartsAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	message := annotations["summary"]
	if message == "" {
		message = labels["alertname"]
	}
	return fingerprint, alert.AlertEvent{
		RuleName: labels["alertname"], Severity: alertmanagerSeverity(labels["severity"]),
		Status: status, Message: message, Labels: labels, Annotations: annotations,
		StartedAt: startedAt, ResolvedAt: resolvedAt,
		ResourceRef: labels["target_id"], OperationID: labels["operation_id"],
		RunbookRef: annotations["runbook_url"],
	}
}

func alertmanagerSeverity(value string) alert.Severity {
	switch strings.ToLower(value) {
	case "critical":
		return alert.SeverityCritical
	case "info":
		return alert.SeverityInfo
	default:
		return alert.SeverityWarning
	}
}

func alertFingerprint(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var canonical strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&canonical, "%s=%s\n", key, labels[key])
	}
	sum := sha256.Sum256([]byte(canonical.String()))
	return hex.EncodeToString(sum[:])
}
