package handler

import (
	"database/sql"
	"net/http"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/iam"
	"github.com/F31/hnb/pkg/tunnel"
)

type FleetSummaryHandler struct {
	db *sql.DB
	ts *tunnel.TunnelServer
}

type fleetAtRiskCluster struct {
	ClusterID string   `json:"clusterId"`
	Name      string   `json:"name"`
	Reasons   []string `json:"reasons"`
}

type fleetSummary struct {
	TotalClusters      int                  `json:"totalClusters"`
	KubernetesClusters int                  `json:"kubernetesClusters"`
	EdgeClusters       int                  `json:"edgeClusters"`
	NodesTotal         int                  `json:"nodesTotal"`
	NodesReady         int                  `json:"nodesReady"`
	NodesNotReady      int                  `json:"nodesNotReady"`
	AgentsConnected    int                  `json:"agentsConnected"`
	ProvidersDegraded  int                  `json:"providersDegraded"`
	AtRisk             []fleetAtRiskCluster `json:"atRisk"`
}

func NewFleetSummaryHandler(db *sql.DB, ts *tunnel.TunnelServer) *FleetSummaryHandler {
	return &FleetSummaryHandler{db: db, ts: ts}
}

func (h *FleetSummaryHandler) Summary(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	summary := fleetSummary{AtRisk: []fleetAtRiskCluster{}}
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT count(*),
		       count(*) FILTER (WHERE target_type='kubernetes'),
		       count(*) FILTER (WHERE target_type='edge_runtime')
		FROM runtime_targets WHERE tenant_id=$1 AND deleted_at IS NULL`, trusted.TenantID).
		Scan(&summary.TotalClusters, &summary.KubernetesClusters, &summary.EdgeClusters); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT count(*), count(*) FILTER (WHERE n.node_status='Ready')
		FROM runtime_target_nodes n JOIN runtime_targets rt ON rt.id=n.target_id
		WHERE rt.tenant_id=$1 AND rt.deleted_at IS NULL AND n.deleted_at IS NULL`, trusted.TenantID).
		Scan(&summary.NodesTotal, &summary.NodesReady); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	summary.NodesNotReady = summary.NodesTotal - summary.NodesReady
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT count(*) FROM provider_bindings pb
		JOIN runtime_targets rt ON rt.id::text=pb.cluster_id
		WHERE rt.tenant_id=$1 AND rt.deleted_at IS NULL AND pb.phase='degraded'`, trusted.TenantID).
		Scan(&summary.ProvidersDegraded); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	if h.ts != nil {
		for _, agent := range h.ts.Registry().List() {
			if agent.TenantID == trusted.TenantID {
				summary.AgentsConnected++
			}
		}
	}
	summary.AtRisk = h.atRisk(r, trusted.TenantID)
	response.Success(w, summary)
}

func (h *FleetSummaryHandler) atRisk(r *http.Request, tenantID string) []fleetAtRiskCluster {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT rt.id::text, COALESCE(rt.display_name, rt.name),
		       count(n.id) FILTER (WHERE n.node_status != 'Ready') AS not_ready,
		       (SELECT count(*) FROM provider_bindings pb WHERE pb.cluster_id=rt.id::text AND pb.phase='degraded') AS degraded
		FROM runtime_targets rt
		LEFT JOIN runtime_target_nodes n ON n.target_id=rt.id AND n.deleted_at IS NULL
		WHERE rt.tenant_id=$1 AND rt.deleted_at IS NULL
		GROUP BY rt.id, rt.name, rt.display_name
		HAVING count(n.id) FILTER (WHERE n.node_status != 'Ready') > 0
		    OR (SELECT count(*) FROM provider_bindings pb WHERE pb.cluster_id=rt.id::text AND pb.phase='degraded') > 0
		ORDER BY rt.updated_at DESC LIMIT 10`, tenantID)
	if err != nil {
		return []fleetAtRiskCluster{}
	}
	defer rows.Close()
	items := make([]fleetAtRiskCluster, 0)
	for rows.Next() {
		var item fleetAtRiskCluster
		var notReady, degraded int
		if err := rows.Scan(&item.ClusterID, &item.Name, &notReady, &degraded); err != nil {
			return items
		}
		if notReady > 0 {
			item.Reasons = append(item.Reasons, "node_not_ready")
		}
		if degraded > 0 {
			item.Reasons = append(item.Reasons, "provider_degraded")
		}
		items = append(items, item)
	}
	return items
}
