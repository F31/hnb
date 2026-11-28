package handler

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type topologyPlanAction struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Count       int    `json:"count"`
	Description string `json:"description"`
	Executable  bool   `json:"executable"`
}

type topologyPlanResult struct {
	Topology   string                   `json:"topology"`
	MinWorkers int                      `json:"minWorkers"`
	Status     string                   `json:"status"`
	Counts     topologyPreflightCounts  `json:"counts"`
	Checks     []topologyPreflightCheck `json:"checks"`
	Actions    []topologyPlanAction     `json:"actions"`
}

func (h *ResourceClusterHandler) GetTopologyPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	topology, minWorkers, ok := parseTopologyRequest(w, r)
	if !ok {
		return
	}
	// A persisted draft supplies the plan when query parameters are omitted.
	if r.URL.Query().Get("topology") == "" {
		if err := h.db.QueryRowContext(r.Context(), `SELECT topology, min_workers FROM cluster_topology_specs WHERE cluster_id=$1`, id).Scan(&topology, &minWorkers); err != nil && !errors.Is(err, sql.ErrNoRows) {
			response.InternalError(w, err.Error())
			return
		}
	}
	if minWorkers < 2 || minWorkers > 64 {
		response.BadRequest(w, "minWorkers must be between 2 and 64")
		return
	}
	observed, err := h.loadObservedTopology(r.Context(), id)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	checks := evaluateTopologyChecks(topology, minWorkers, observed)
	counts := observed.Counts
	actions := buildTopologyActions(topology, minWorkers, counts)
	writeJSONRaw(w, topologyPlanResult{Topology: topology, MinWorkers: minWorkers, Status: topologyStatus(checks), Counts: counts, Checks: checks, Actions: actions})
}

func buildTopologyActions(topology string, minWorkers int, counts topologyPreflightCounts) []topologyPlanAction {
	actions := make([]topologyPlanAction, 0, 3)
	switch topology {
	case "separated":
		if missing := 3 - counts.Workers; missing > 0 {
			actions = append(actions, topologyPlanAction{ID: "add-workers", Kind: "add-workers", Count: missing, Description: "Add dedicated worker nodes for separated LiteHA", Executable: true})
		}
	case "fused3":
		if missing := 3 - counts.Fused; missing > 0 {
			actions = append(actions, topologyPlanAction{ID: "label-fused-hosts", Kind: "label-fused-hosts", Count: missing, Description: "Convert control-plane nodes into fused workload hosts and label hnb.io/workload-host=true", Executable: false})
		}
	case "ha3n":
		additional := counts.Workers
		if fromLabels := counts.WorkloadHosts - counts.ControlPlane; fromLabels > additional {
			additional = fromLabels
		}
		if missing := minWorkers - additional; missing > 0 {
			actions = append(actions, topologyPlanAction{ID: "add-workers", Kind: "add-workers", Count: missing, Description: "Add dedicated workers or additional workload-host fusion nodes", Executable: true})
		}
	}
	return actions
}
