package handler

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/iam"
)

// fleetTargetsLimit bounds one page. The handler asks for limit+1 rows so the
// response can say whether it was truncated instead of silently dropping
// targets. A fleet UI that paginates must use the same bound.
const fleetTargetsLimit = 200

const fleetTargetsQuery = `
SELECT rt.id::text,
       rt.name,
       COALESCE(rt.display_name, ''),
       rt.target_type,
       rt.connection_type,
       COALESCE(rt.agent_version, ''),
       COALESCE(rt.lifecycle_state, 'UNKNOWN'),
       COALESCE(rt.health_state, 'UNKNOWN'),
       COALESCE(rt.connectivity_state, 'UNKNOWN'),
       COALESCE(rt.freshness_state, 'UNKNOWN'),
       rt.last_known_state_at,
       rt.observed_at,
       (SELECT count(*) FROM runtime_target_nodes n
         WHERE n.target_id = rt.id AND n.deleted_at IS NULL),
       (SELECT count(*) FROM runtime_target_nodes n
         WHERE n.target_id = rt.id AND n.deleted_at IS NULL AND n.node_status = 'Ready'),
       (SELECT count(*) FROM provider_bindings pb
         WHERE pb.cluster_id = rt.id::text AND pb.phase = 'degraded'),
       COALESCE(d.total, 0), COALESCE(d.ready, 0), COALESCE(d.failed, 0)
FROM runtime_targets rt
LEFT JOIN LATERAL (
    SELECT count(*) AS total,
           count(*) FILTER (WHERE status = 'Ready') AS ready,
           count(*) FILTER (WHERE status IN ('Failed', 'FailedVerification')) AS failed
    FROM (
        SELECT DISTINCT ON (namespace, release_id) status
        FROM application_delivery_bindings
        WHERE tenant_id = rt.tenant_id AND target_id = rt.id
        ORDER BY namespace, release_id, revision DESC
    ) latest
) d ON true
WHERE rt.tenant_id = $1 AND rt.deleted_at IS NULL
ORDER BY rt.name
LIMIT $2`

// FleetTargetsHandler serves the per-target read model that backs the fleet
// view. It is deliberately a projection of stored state: health values are
// copied from runtime_targets, never inferred from node counts or silence.
type FleetTargetsHandler struct {
	db *sql.DB
}

type fleetTargetHealth struct {
	Lifecycle        string     `json:"lifecycle"`
	Health           string     `json:"health"`
	Connectivity     string     `json:"connectivity"`
	Freshness        string     `json:"freshness"`
	LastKnownStateAt *time.Time `json:"lastKnownStateAt"`
	ObservedAt       *time.Time `json:"observedAt"`
}

type fleetTargetNodes struct {
	Total    int `json:"total"`
	Ready    int `json:"ready"`
	NotReady int `json:"notReady"`
}

type fleetTargetProviders struct {
	Degraded int `json:"degraded"`
}

// fleetTargetDelivery counts the latest revision of each (namespace, release)
// binding. Failed covers Failed and FailedVerification only; Planned, Deploying
// and Deleting are in-flight and are not counted as failures.
type fleetTargetDelivery struct {
	Bindings int `json:"bindings"`
	Ready    int `json:"ready"`
	NotReady int `json:"notReady"`
}

type fleetTargetRow struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	DisplayName    string               `json:"displayName"`
	TargetType     string               `json:"targetType"`
	ConnectionType string               `json:"connectionType"`
	AgentVersion   string               `json:"agentVersion"`
	Health         fleetTargetHealth    `json:"health"`
	Nodes          fleetTargetNodes     `json:"nodes"`
	Providers      fleetTargetProviders `json:"providers"`
	Delivery       fleetTargetDelivery  `json:"delivery"`
	Attention      []string             `json:"attention"`
}

type fleetTargetsPage struct {
	Targets    []fleetTargetRow `json:"targets"`
	Count      int              `json:"count"`
	Limit      int              `json:"limit"`
	Truncated  bool             `json:"truncated"`
	NotModeled []string         `json:"notModeled"`
}

func NewFleetTargetsHandler(db *sql.DB) *FleetTargetsHandler {
	return &FleetTargetsHandler{db: db}
}

func (h *FleetTargetsHandler) List(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), fleetTargetsQuery, trusted.TenantID, fleetTargetsLimit+1)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()

	page := fleetTargetsPage{
		Targets: []fleetTargetRow{},
		Limit:   fleetTargetsLimit,
		// The fleet view must not render an empty policy column or a green drift
		// cell for data this read model does not query. Per-target policy
		// assignment and GitOps drift live in CRD status, not in PostgreSQL.
		NotModeled: []string{"policies", "drift"},
	}
	for rows.Next() {
		var row fleetTargetRow
		var lastKnown, observed sql.NullTime
		if err := rows.Scan(
			&row.ID,
			&row.Name,
			&row.DisplayName,
			&row.TargetType,
			&row.ConnectionType,
			&row.AgentVersion,
			&row.Health.Lifecycle,
			&row.Health.Health,
			&row.Health.Connectivity,
			&row.Health.Freshness,
			&lastKnown,
			&observed,
			&row.Nodes.Total,
			&row.Nodes.Ready,
			&row.Providers.Degraded,
			&row.Delivery.Bindings,
			&row.Delivery.Ready,
			&row.Delivery.NotReady,
		); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		if lastKnown.Valid {
			value := lastKnown.Time.UTC()
			row.Health.LastKnownStateAt = &value
		}
		if observed.Valid {
			value := observed.Time.UTC()
			row.Health.ObservedAt = &value
		}
		row.Nodes.NotReady = row.Nodes.Total - row.Nodes.Ready
		row.Attention = fleetTargetAttention(row)
		page.Targets = append(page.Targets, row)
	}
	if err := rows.Err(); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	if len(page.Targets) > fleetTargetsLimit {
		page.Truncated = true
		page.Targets = page.Targets[:fleetTargetsLimit]
	}
	page.Count = len(page.Targets)
	response.Success(w, page)
}

// fleetTargetAttention returns reasons in a fixed order so the UI ordering does
// not depend on map iteration. Unknown is a reason of its own: a target whose
// health was never observed is not healthy, and an unrecognised value is a
// schema drift that must be visible rather than silently mapped to OK.
func fleetTargetAttention(row fleetTargetRow) []string {
	attention := make([]string, 0, 10)
	switch row.Health.Lifecycle {
	case "FAILED":
		attention = append(attention, "lifecycle_failed")
	case "DELETING":
		attention = append(attention, "lifecycle_deleting")
	case "TERMINATED":
		attention = append(attention, "lifecycle_terminated")
	case "UNKNOWN":
		attention = append(attention, "lifecycle_unknown")
	case "REGISTERING", "PROVISIONING", "ACTIVE", "UPGRADING":
	default:
		attention = append(attention, "lifecycle_unrecognized")
	}
	if row.Health.Connectivity == "DISCONNECTED" {
		attention = append(attention, "connectivity_disconnected")
	}
	switch row.Health.Health {
	case "UNHEALTHY":
		attention = append(attention, "health_unhealthy")
	case "DEGRADED":
		attention = append(attention, "health_degraded")
	}
	if row.Health.Freshness == "STALE" {
		attention = append(attention, "freshness_stale")
	}
	if row.Nodes.NotReady > 0 {
		attention = append(attention, "nodes_not_ready")
	}
	if row.Providers.Degraded > 0 {
		attention = append(attention, "providers_degraded")
	}
	if row.Delivery.NotReady > 0 {
		attention = append(attention, "delivery_not_ready")
	}
	if row.Health.Connectivity == "UNKNOWN" {
		attention = append(attention, "connectivity_unknown")
	}
	if row.Health.Health == "UNKNOWN" {
		attention = append(attention, "health_unknown")
	}
	if row.Health.Freshness == "UNKNOWN" {
		attention = append(attention, "freshness_unknown")
	}
	if !knownFleetState(row.Health.Health, "UNKNOWN", "HEALTHY", "DEGRADED", "UNHEALTHY") {
		attention = append(attention, "health_unrecognized")
	}
	if !knownFleetState(row.Health.Connectivity, "UNKNOWN", "CONNECTED", "DISCONNECTED") {
		attention = append(attention, "connectivity_unrecognized")
	}
	if !knownFleetState(row.Health.Freshness, "UNKNOWN", "FRESH", "STALE") {
		attention = append(attention, "freshness_unrecognized")
	}
	return attention
}

func knownFleetState(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
