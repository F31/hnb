package handler

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type topologyApplyBinding struct {
	Action     string   `json:"action"`
	Count      int      `json:"count"`
	IntentKind string   `json:"intentKind"`
	Requires   []string `json:"requires"`
}

type topologyApplyResult struct {
	Status        string                   `json:"status"`
	Topology      string                   `json:"topology"`
	MinWorkers    int                      `json:"minWorkers"`
	SpecVersion   int64                    `json:"specVersion"`
	SpecVersionOK bool                     `json:"specVersionApplied"`
	Checks        []topologyPreflightCheck `json:"checks"`
	Binding       *topologyApplyBinding    `json:"binding,omitempty"`
	Message       string                   `json:"message,omitempty"`
}

func (h *ResourceClusterHandler) ApplyTopology(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	var topology string
	var minWorkers int
	var specVersion int64
	err := h.db.QueryRowContext(r.Context(), `SELECT topology, min_workers, spec_version FROM cluster_topology_specs WHERE cluster_id=$1`, id).
		Scan(&topology, &minWorkers, &specVersion)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, http.StatusConflict, response.CodeConflict, "save the topology spec before applying it")
		return
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	observed, err := h.loadObservedTopology(r.Context(), id)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	checks := evaluateTopologyChecks(topology, minWorkers, observed)
	actions := buildTopologyActions(topology, minWorkers, observed.Counts)
	result := topologyApplyResult{Status: "in-sync", Topology: topology, MinWorkers: minWorkers, SpecVersion: specVersion, SpecVersionOK: true, Checks: checks}
	if len(actions) == 0 {
		if topologyStatus(checks) == "blocked" {
			result.Status = "blocked"
			result.Message = "topology preflight is blocked and no executable action addresses it"
		}
		response.Success(w, result)
		return
	}
	for _, action := range actions {
		if !action.Executable {
			result.Status = "blocked"
			result.Message = "topology action " + action.Kind + " is not executable by a registered provider"
			response.Success(w, result)
			return
		}
	}
	if len(actions) == 1 && actions[0].Kind == "add-workers" {
		result.Status = "bound"
		result.Binding = &topologyApplyBinding{Action: "add-workers", Count: actions[0].Count, IntentKind: "AddNodesRuntimeTarget", Requires: []string{"sshSecretRef", "nodeNames"}}
	}
	response.Success(w, result)
}
