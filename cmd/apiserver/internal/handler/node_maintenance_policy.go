package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type nodeMaintenancePolicy struct {
	MaxUnavailable            int  `json:"maxUnavailable"`
	DrainTimeoutSeconds       int  `json:"drainTimeoutSeconds"`
	RequirePDBAcknowledgement bool `json:"requirePdbAcknowledgement"`
}

func defaultNodeMaintenancePolicy() nodeMaintenancePolicy {
	return nodeMaintenancePolicy{MaxUnavailable: 1, DrainTimeoutSeconds: 600, RequirePDBAcknowledgement: true}
}

func (h *ResourceClusterHandler) GetNodeMaintenancePolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	policy := defaultNodeMaintenancePolicy()
	err := h.db.QueryRowContext(r.Context(), `
		SELECT max_unavailable, drain_timeout_seconds, require_pdb_ack
		FROM cluster_node_maintenance_policies WHERE cluster_id=$1`, id).
		Scan(&policy.MaxUnavailable, &policy.DrainTimeoutSeconds, &policy.RequirePDBAcknowledgement)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		response.InternalError(w, err.Error())
		return
	}
	response.Success(w, policy)
}

func (h *ResourceClusterHandler) UpdateNodeMaintenancePolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	var policy nodeMaintenancePolicy
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&policy); err != nil {
		response.BadRequest(w, "invalid maintenance policy")
		return
	}
	if policy.MaxUnavailable != 1 {
		response.BadRequest(w, "maxUnavailable must be 1; serial maintenance is the only supported policy")
		return
	}
	if policy.DrainTimeoutSeconds < 60 || policy.DrainTimeoutSeconds > 86400 {
		response.BadRequest(w, "drainTimeoutSeconds must be between 60 and 86400")
		return
	}
	if err := h.db.QueryRowContext(r.Context(), `
		INSERT INTO cluster_node_maintenance_policies (cluster_id, max_unavailable, drain_timeout_seconds, require_pdb_ack)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (cluster_id) DO UPDATE SET max_unavailable=EXCLUDED.max_unavailable,
			drain_timeout_seconds=EXCLUDED.drain_timeout_seconds, require_pdb_ack=EXCLUDED.require_pdb_ack, updated_at=now()
		RETURNING max_unavailable, drain_timeout_seconds, require_pdb_ack`,
		id, policy.MaxUnavailable, policy.DrainTimeoutSeconds, policy.RequirePDBAcknowledgement).
		Scan(&policy.MaxUnavailable, &policy.DrainTimeoutSeconds, &policy.RequirePDBAcknowledgement); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	response.Success(w, policy)
}
