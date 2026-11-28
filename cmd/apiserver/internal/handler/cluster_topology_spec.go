package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/iam"
)

type topologySpecResponse struct {
	ClusterID   string     `json:"clusterId"`
	Topology    string     `json:"topology"`
	MinWorkers  int        `json:"minWorkers"`
	SpecVersion int64      `json:"specVersion"`
	Persisted   bool       `json:"persisted"`
	UpdatedBy   string     `json:"updatedBy,omitempty"`
	CreatedAt   *time.Time `json:"createdAt,omitempty"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
}

type topologySpecInput struct {
	Topology        string `json:"topology"`
	MinWorkers      int    `json:"minWorkers"`
	ExpectedVersion int64  `json:"expectedVersion"`
}

func (h *ResourceClusterHandler) GetTopologySpec(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	out := topologySpecResponse{ClusterID: clusterID, Topology: "separated", MinWorkers: 2}
	var created, updated time.Time
	err := h.db.QueryRowContext(r.Context(), `
		SELECT topology, min_workers, spec_version, updated_by, created_at, updated_at
		FROM cluster_topology_specs WHERE cluster_id=$1`, clusterID).
		Scan(&out.Topology, &out.MinWorkers, &out.SpecVersion, &out.UpdatedBy, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		response.Success(w, out)
		return
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	out.Persisted, out.CreatedAt, out.UpdatedAt = true, &created, &updated
	response.Success(w, out)
}

func (h *ResourceClusterHandler) PutTopologySpec(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	var targetType string
	if err := h.db.QueryRowContext(r.Context(), `SELECT target_type FROM runtime_targets WHERE id=$1`, clusterID).Scan(&targetType); err != nil {
		response.NotFound(w, "cluster not found")
		return
	}
	if targetType != "kubernetes" {
		response.BadRequest(w, "topology spec requires a Kubernetes target")
		return
	}
	var input topologySpecInput
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		response.BadRequest(w, "topology spec is invalid")
		return
	}
	input.Topology = strings.TrimSpace(input.Topology)
	if input.Topology != "separated" && input.Topology != "fused3" && input.Topology != "ha3n" {
		response.BadRequest(w, "topology must be separated, fused3 or ha3n")
		return
	}
	if input.MinWorkers < 2 || input.MinWorkers > 64 {
		response.BadRequest(w, "minWorkers must be between 2 and 64")
		return
	}
	var current int64
	err := h.db.QueryRowContext(r.Context(), `SELECT spec_version FROM cluster_topology_specs WHERE cluster_id=$1`, clusterID).Scan(&current)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if input.ExpectedVersion != 0 {
			response.Error(w, http.StatusConflict, response.CodeConflict, "topology spec version does not match")
			return
		}
		if _, err := h.db.ExecContext(r.Context(), `
			INSERT INTO cluster_topology_specs (cluster_id, topology, min_workers, spec_version, updated_by)
			VALUES ($1,$2,$3,1,$4)`, clusterID, input.Topology, input.MinWorkers, trusted.SubjectID); err != nil {
			response.Error(w, http.StatusConflict, response.CodeConflict, "topology spec already exists")
			return
		}
	default:
		if err != nil {
			response.InternalError(w, err.Error())
			return
		}
		if input.ExpectedVersion != current {
			response.Error(w, http.StatusConflict, response.CodeConflict, "topology spec version does not match")
			return
		}
		if _, err := h.db.ExecContext(r.Context(), `
			UPDATE cluster_topology_specs
			SET topology=$2, min_workers=$3, spec_version=spec_version+1, updated_by=$4, updated_at=now()
			WHERE cluster_id=$1 AND spec_version=$5`, clusterID, input.Topology, input.MinWorkers, trusted.SubjectID, current); err != nil {
			response.InternalError(w, err.Error())
			return
		}
	}
	out := topologySpecResponse{ClusterID: clusterID, Topology: input.Topology, MinWorkers: input.MinWorkers, Persisted: true, UpdatedBy: trusted.SubjectID}
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT spec_version, created_at, updated_at FROM cluster_topology_specs WHERE cluster_id=$1`, clusterID).
		Scan(&out.SpecVersion, &out.CreatedAt, &out.UpdatedAt); err != nil {
		response.InternalError(w, err.Error())
		return
	}
	response.Success(w, out)
}
