package handler

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type DiagnosticsHandler struct {
	db            *sql.DB
	natsConnected func() bool
	harborURL     string
	client        *http.Client
	now           func() time.Time
}

type diagnosticsFacts struct {
	SchemaVersion         string                     `json:"schemaVersion"`
	GeneratedAt           time.Time                  `json:"generatedAt"`
	TenantID              string                     `json:"tenantId"`
	IdentityRenewal       diagnosticsIdentityRenewal `json:"identityRenewal"`
	Backlog               diagnosticsBacklog         `json:"backlog"`
	Dependencies          []diagnosticsDependency    `json:"dependencies"`
	ObservationWatermarks []diagnosticsWatermark     `json:"observationWatermarks"`
}

type diagnosticsIdentityRenewal struct {
	ServiceCredentialsActive    int        `json:"serviceCredentialsActive"`
	ServiceCredentialsExpiring  int        `json:"serviceCredentialsExpiring24h"`
	ServiceCredentialNextExpiry *time.Time `json:"serviceCredentialNextExpiry,omitempty"`
	AgentSessionsActive         int        `json:"agentSessionsActive"`
	AgentSessionsExpiring       int        `json:"agentSessionsExpiring24h"`
	AgentSessionNextExpiry      *time.Time `json:"agentSessionNextExpiry,omitempty"`
	PendingEnrollments          int        `json:"pendingEnrollments"`
}

type diagnosticsBacklog struct {
	OutboxPending   int        `json:"outboxPending"`
	OutboxFailed    int        `json:"outboxFailed"`
	OldestPendingAt *time.Time `json:"oldestPendingAt,omitempty"`
}

type diagnosticsDependency struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type diagnosticsWatermark struct {
	TargetID          string    `json:"targetId"`
	ObservationSource string    `json:"observationSource"`
	ObservedAt        time.Time `json:"observedAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
	Stale             bool      `json:"stale"`
}

func NewDiagnosticsHandler(db *sql.DB, natsConnected func() bool, harborURL string) *DiagnosticsHandler {
	return &DiagnosticsHandler{db: db, natsConnected: natsConnected, harborURL: strings.TrimSpace(harborURL),
		client: &http.Client{Timeout: 3 * time.Second}, now: time.Now}
}

func (h *DiagnosticsHandler) Get(w http.ResponseWriter, r *http.Request) {
	tenantID := trustedTenantID(r)
	if tenantID == "" {
		response.Unauthorized(w, "trusted context required")
		return
	}
	now := h.now().UTC()
	facts := diagnosticsFacts{SchemaVersion: "diagnostics-facts/v1", GeneratedAt: now, TenantID: tenantID,
		ObservationWatermarks: []diagnosticsWatermark{}, Dependencies: []diagnosticsDependency{}}
	if err := h.loadIdentityRenewal(r.Context(), tenantID, now, &facts.IdentityRenewal); err != nil {
		response.InternalError(w, "identity renewal facts unavailable")
		return
	}
	if err := h.loadBacklog(r.Context(), tenantID, &facts.Backlog); err != nil {
		response.InternalError(w, "backlog facts unavailable")
		return
	}
	if err := h.loadWatermarks(r.Context(), tenantID, now, &facts.ObservationWatermarks); err != nil {
		response.InternalError(w, "observation watermarks unavailable")
		return
	}
	postgres := diagnosticsDependency{Name: "postgres", Status: "healthy"}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	err := h.db.PingContext(ctx)
	cancel()
	if err != nil {
		postgres.Status, postgres.Detail = "unhealthy", "ping failed"
	}
	facts.Dependencies = append(facts.Dependencies, postgres)
	if h.natsConnected != nil {
		status := "disconnected"
		if h.natsConnected() {
			status = "connected"
		}
		facts.Dependencies = append(facts.Dependencies, diagnosticsDependency{Name: "nats", Status: status})
	}
	facts.Dependencies = append(facts.Dependencies, h.harborDependency(r.Context()))
	response.Success(w, facts)
}

func (h *DiagnosticsHandler) loadIdentityRenewal(ctx context.Context, tenantID string, now time.Time, facts *diagnosticsIdentityRenewal) error {
	var next sql.NullTime
	if err := h.db.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE expires_at <= $2), min(expires_at)
		FROM service_credentials
		WHERE tenant_id=$1 AND revoked_at IS NULL AND expires_at > $3`,
		tenantID, now.Add(24*time.Hour), now).Scan(&facts.ServiceCredentialsActive, &facts.ServiceCredentialsExpiring, &next); err != nil {
		return err
	}
	if next.Valid {
		t := next.Time
		facts.ServiceCredentialNextExpiry = &t
	}
	if err := h.db.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE expires_at <= $2), min(expires_at)
		FROM agent_sessions
		WHERE tenant_id=$1 AND revoked_at IS NULL AND expires_at > $3`,
		tenantID, now.Add(24*time.Hour), now).Scan(&facts.AgentSessionsActive, &facts.AgentSessionsExpiring, &next); err != nil {
		return err
	}
	if next.Valid {
		t := next.Time
		facts.AgentSessionNextExpiry = &t
	}
	return h.db.QueryRowContext(ctx, `
		SELECT count(*) FROM service_enrollment_credentials
		WHERE tenant_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > $2`,
		tenantID, now).Scan(&facts.PendingEnrollments)
}

func (h *DiagnosticsHandler) loadBacklog(ctx context.Context, tenantID string, facts *diagnosticsBacklog) error {
	var oldest sql.NullTime
	if err := h.db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE status='pending'), count(*) FILTER (WHERE status='failed'),
		       min(created_at) FILTER (WHERE status='pending')
		FROM outbox_events WHERE tenant_id=$1 AND status IN ('pending', 'failed')`,
		tenantID).Scan(&facts.OutboxPending, &facts.OutboxFailed, &oldest); err != nil {
		return err
	}
	if oldest.Valid {
		t := oldest.Time
		facts.OldestPendingAt = &t
	}
	return nil
}

func (h *DiagnosticsHandler) loadWatermarks(ctx context.Context, tenantID string, now time.Time, facts *[]diagnosticsWatermark) error {
	rows, err := h.db.QueryContext(ctx, `
		SELECT target_id::text, observation_source, max(observed_at), max(updated_at)
		FROM runtime_target_observation_cursors
		WHERE tenant_id=$1
		GROUP BY target_id, observation_source
		ORDER BY target_id, observation_source`, tenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var watermark diagnosticsWatermark
		if err := rows.Scan(&watermark.TargetID, &watermark.ObservationSource, &watermark.ObservedAt, &watermark.UpdatedAt); err != nil {
			return err
		}
		watermark.Stale = now.Sub(watermark.UpdatedAt) > 10*time.Minute
		*facts = append(*facts, watermark)
	}
	return rows.Err()
}

func (h *DiagnosticsHandler) harborDependency(ctx context.Context) diagnosticsDependency {
	if h.harborURL == "" {
		return diagnosticsDependency{Name: "harbor", Status: "not-configured"}
	}
	base := strings.TrimSuffix(h.harborURL, "/")
	healthURL := base + "/api/v2.0/health"
	if strings.HasSuffix(base, "/api/v2.0") {
		healthURL = base + "/health"
	}
	parsed, err := url.Parse(healthURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return diagnosticsDependency{Name: "harbor", Status: "invalid-config"}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return diagnosticsDependency{Name: "harbor", Status: "unhealthy", Detail: "request failed"}
	}
	resp, err := h.client.Do(request)
	if err != nil {
		return diagnosticsDependency{Name: "harbor", Status: "unhealthy", Detail: "probe failed"}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return diagnosticsDependency{Name: "harbor", Status: "healthy"}
	}
	return diagnosticsDependency{Name: "harbor", Status: "unhealthy", Detail: fmt.Sprintf("HTTP %d", resp.StatusCode)}
}
