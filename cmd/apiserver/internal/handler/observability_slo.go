package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/iam"
)

const sloSchemaVersion = "hnb.slo/v1"

type SLOHandler struct {
	db      *sql.DB
	baseURL string
	client  *http.Client
}

func NewSLOHandler(db *sql.DB, prometheusURL string) *SLOHandler {
	return &SLOHandler{
		db: db, baseURL: strings.TrimRight(strings.TrimSpace(prometheusURL), "/"),
		client: newInternalHTTPClient(10 * time.Second),
	}
}

type operationSLO struct {
	Status                    string     `json:"status"`
	Active                    int        `json:"active"`
	Stalled                   int        `json:"stalled"`
	CompliancePercent         *float64   `json:"compliancePercent,omitempty"`
	ErrorBudgetPercent        *float64   `json:"errorBudgetPercent,omitempty"`
	Threshold                 string     `json:"threshold"`
	Source                    string     `json:"source"`
	RollingErrorBudgetPercent *float64   `json:"rollingErrorBudgetPercent,omitempty"`
	RollingSamples            int        `json:"rollingSamples"`
	RollingWindowDays         int        `json:"rollingWindowDays"`
	LastSnapshotAt            *time.Time `json:"lastSnapshotAt,omitempty"`
}

type capacitySLO struct {
	Status        string     `json:"status"`
	Targets       int        `json:"targets"`
	KnownCapacity int        `json:"knownCapacity"`
	NotReported   int        `json:"notReported"`
	ObservedAt    *time.Time `json:"observedAt,omitempty"`
	Source        string     `json:"source"`
}

type certificateSLO struct {
	Status         string     `json:"status"`
	EarliestExpiry *time.Time `json:"earliestExpiry,omitempty"`
	DaysRemaining  *int       `json:"daysRemaining,omitempty"`
	Source         string     `json:"source"`
}

type sloResponse struct {
	SchemaVersion string         `json:"schemaVersion"`
	GeneratedAt   time.Time      `json:"generatedAt"`
	Operations    operationSLO   `json:"operations"`
	Capacity      capacitySLO    `json:"capacity"`
	Certificates  certificateSLO `json:"certificates"`
}

func (h *SLOHandler) Get(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	now := time.Now().UTC()
	out := sloResponse{
		SchemaVersion: sloSchemaVersion, GeneratedAt: now,
		Operations:   operationSLO{Status: "Unknown", Threshold: "30m", Source: "operations+operation_slo_config"},
		Capacity:     capacitySLO{Status: "Unknown", Source: "runtime_target_storage_inventory"},
		Certificates: certificateSLO{Status: "Unknown", Source: "prometheus:hnb_tls_certificate_expiry_timestamp_seconds"},
	}
	out.Operations = h.operationSLO(r.Context(), trusted.TenantID)
	out.Operations = h.rollingOperationSLO(r.Context(), trusted.TenantID, out.Operations)
	out.Capacity = h.capacitySLO(r.Context(), trusted.TenantID)
	out.Certificates = h.certificateSLO(r.Context(), trusted.TenantID, now)
	response.Success(w, out)
}

func (h *SLOHandler) operationSLO(ctx context.Context, tenantID string) operationSLO {
	out := operationSLO{Status: "Unknown", Threshold: "30m", Source: "operations+operation_slo_config"}
	if h.db == nil {
		return out
	}
	var active, stalled int
	var threshold string
	err := h.db.QueryRowContext(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE now() - COALESCE(o.started_at, o.created_at) > COALESCE(c.max_duration, interval '30 minutes')),
		       COALESCE(min(c.max_duration)::text, '30m')
		FROM operations o
		LEFT JOIN operation_slo_config c ON c.operation_type = o.operation_type
		WHERE o.tenant_id = $1 AND o.status NOT IN ('succeeded','failed','cancelled')`, tenantID).Scan(&active, &stalled, &threshold)
	if err != nil {
		return out
	}
	out.Active, out.Stalled, out.Threshold = active, stalled, threshold
	if active == 0 {
		return out
	}
	percent := math.Round(float64(active-stalled)/float64(active)*10000) / 100
	out.CompliancePercent = &percent
	out.ErrorBudgetPercent = &percent
	if stalled > 0 {
		out.Status = "Degraded"
	} else {
		out.Status = "Healthy"
	}
	return out
}

func (h *SLOHandler) rollingOperationSLO(ctx context.Context, tenantID string, out operationSLO) operationSLO {
	out.RollingWindowDays = 30
	if h.db == nil {
		return out
	}
	var samples int
	var avg sql.NullFloat64
	var last sql.NullTime
	err := h.db.QueryRowContext(ctx, `
		SELECT count(*), avg(compliance_percent)::float8, max(captured_at)
		FROM slo_snapshots
		WHERE tenant_id=$1 AND captured_at >= now() - interval '30 days'`, tenantID).Scan(&samples, &avg, &last)
	if err != nil {
		return out
	}
	out.RollingSamples = samples
	if samples > 0 && avg.Valid {
		value := math.Round(avg.Float64*100) / 100
		out.RollingErrorBudgetPercent = &value
	}
	if last.Valid {
		value := last.Time.UTC()
		out.LastSnapshotAt = &value
	}
	return out
}

func (h *SLOHandler) capacitySLO(ctx context.Context, tenantID string) capacitySLO {
	out := capacitySLO{Status: "Unknown", Source: "runtime_target_storage_inventory"}
	if h.db == nil {
		return out
	}
	var stale int
	var observedAt sql.NullTime
	err := h.db.QueryRowContext(ctx, `
		SELECT count(DISTINCT target_id),
		       count(*) FILTER (WHERE resource_kind='CSIStorageCapacity' AND attributes ? 'capacityBytes'),
		       count(*) FILTER (WHERE resource_kind='CSIStorageCapacity' AND NOT (attributes ? 'capacityBytes')),
		       count(*) FILTER (WHERE stale_after <= now()),
		       max(observed_at)
		FROM runtime_target_storage_inventory
		WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantID).Scan(
		&out.Targets, &out.KnownCapacity, &out.NotReported, &stale, &observedAt)
	if err != nil {
		return out
	}
	if observedAt.Valid {
		value := observedAt.Time.UTC()
		out.ObservedAt = &value
	}
	switch {
	case out.Targets == 0 || out.KnownCapacity == 0 || stale > 0:
		out.Status = "Unknown"
	case out.NotReported > 0:
		out.Status = "Degraded"
	default:
		out.Status = "Healthy"
	}
	return out
}

type sloPromResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Value []json.RawMessage `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (h *SLOHandler) certificateSLO(ctx context.Context, tenantID string, now time.Time) certificateSLO {
	out := certificateSLO{Status: "Unknown", Source: "prometheus:hnb_tls_certificate_expiry_timestamp_seconds"}
	if h.baseURL == "" {
		return out
	}
	if u, err := url.Parse(h.baseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return out
	}
	query := `min(hnb_tls_certificate_expiry_timestamp_seconds{hnb_tenant_id="` + escapePromLabel(tenantID) + `"})`
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.baseURL+"/api/v1/query?"+url.Values{"query": {query}}.Encode(), nil)
	if err != nil {
		return out
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out
	}
	var result sloPromResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil || result.Status != "success" || len(result.Data.Result) == 0 {
		return out
	}
	if len(result.Data.Result[0].Value) < 2 {
		return out
	}
	var text string
	if err := json.Unmarshal(result.Data.Result[0].Value[1], &text); err != nil {
		return out
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return out
	}
	expiry := time.Unix(int64(value), 0).UTC()
	days := int(expiry.Sub(now).Hours() / 24)
	out.EarliestExpiry, out.DaysRemaining = &expiry, &days
	if expiry.Before(now) {
		out.Status = "Expired"
	} else if days < 30 {
		out.Status = "Warning"
	} else {
		out.Status = "Healthy"
	}
	return out
}

func escapePromLabel(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return replacer.Replace(value)
}
