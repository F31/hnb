package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/iam"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type ApplicationDeliveryBinding struct {
	ID                    string    `json:"id"`
	TenantID              string    `json:"tenantId"`
	TargetID              string    `json:"targetId"`
	Namespace             string    `json:"namespace"`
	ReleaseID             string    `json:"releaseId"`
	ReleaseVersion        string    `json:"releaseVersion"`
	Revision              int64     `json:"revision"`
	ResourceUID           string    `json:"resourceUid"`
	WorkloadName          string    `json:"workloadName,omitempty"`
	ServiceName           string    `json:"serviceName,omitempty"`
	PVCName               string    `json:"pvcName,omitempty"`
	IngressName           string    `json:"ingressName,omitempty"`
	OperationID           string    `json:"operationId,omitempty"`
	ObservationGeneration int64     `json:"observationGeneration,omitempty"`
	ObservationRevision   int64     `json:"observationRevision,omitempty"`
	Status                string    `json:"status"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

var applicationDeliveryStatuses = map[string]struct{}{
	"Planned": {}, "Deploying": {}, "Ready": {}, "Failed": {},
	"FailedVerification": {}, "Deleting": {}, "Deleted": {}, "Retained": {},
}

type ApplicationDeliveryHandler struct {
	db *sql.DB
}

func NewApplicationDeliveryHandler(db *sql.DB) *ApplicationDeliveryHandler {
	return &ApplicationDeliveryHandler{db: db}
}

func (h *ApplicationDeliveryHandler) List(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	targetID := strings.TrimSpace(r.URL.Query().Get("targetId"))
	releaseID := strings.TrimSpace(r.URL.Query().Get("releaseId"))
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))
	if targetID != "" {
		if _, err := uuid.Parse(targetID); err != nil {
			response.BadRequest(w, "targetId must be a UUID")
			return
		}
	}
	if len(releaseID) > 256 || len(namespace) > 63 {
		response.BadRequest(w, "invalid filter")
		return
	}
	limit := 50
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			response.BadRequest(w, "limit must be between 1 and 100")
			return
		}
		limit = parsed
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, tenant_id, target_id, namespace, release_id, release_version, revision,
		       resource_uid, COALESCE(pvc_name, ''), COALESCE(ingress_name, ''),
		       COALESCE(operation_id::text, ''), COALESCE(observation_generation, 0),
		       COALESCE(observation_revision, 0), status, created_at, updated_at,
		       COALESCE(workload_name, ''), COALESCE(service_name, '')
		FROM (
			SELECT DISTINCT ON (target_id, namespace, release_id) *
			FROM application_delivery_bindings
			WHERE tenant_id = $1
			  AND ($2 = '' OR target_id = $2::uuid)
			  AND ($3 = '' OR release_id = $3)
			  AND ($4 = '' OR namespace = $4)
			ORDER BY target_id, namespace, release_id, revision DESC
		) current
		ORDER BY created_at DESC, revision DESC
		LIMIT $5`, trusted.TenantID, targetID, releaseID, namespace, limit)
	if err != nil {
		response.InternalError(w, "application delivery query failed")
		return
	}
	defer rows.Close()
	items := make([]ApplicationDeliveryBinding, 0)
	for rows.Next() {
		var item ApplicationDeliveryBinding
		if err := rows.Scan(&item.ID, &item.TenantID, &item.TargetID, &item.Namespace, &item.ReleaseID,
			&item.ReleaseVersion, &item.Revision, &item.ResourceUID, &item.PVCName, &item.IngressName,
			&item.OperationID, &item.ObservationGeneration, &item.ObservationRevision, &item.Status,
			&item.CreatedAt, &item.UpdatedAt, &item.WorkloadName, &item.ServiceName); err != nil {
			response.InternalError(w, "application delivery query failed")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		response.InternalError(w, "application delivery query failed")
		return
	}
	response.Success(w, map[string]any{"items": items, "total": len(items)})
}

type applicationDeliveryCreateRequest struct {
	TargetID       string `json:"targetId"`
	Namespace      string `json:"namespace"`
	ReleaseID      string `json:"releaseId"`
	ReleaseVersion string `json:"releaseVersion"`
	WorkloadName   string `json:"workloadName"`
	ServiceName    string `json:"serviceName,omitempty"`
	IngressName    string `json:"ingressName,omitempty"`
	PVCName        string `json:"pvcName,omitempty"`
	ResourceUID    string `json:"resourceUid,omitempty"`
	Status         string `json:"status,omitempty"`
}

// Create registers the owning-plane delivery binding for a release. The
// binding carries no credentials; target access stays on the target
// credential and ready-to-use workloads are still driven by Operations.
func (h *ApplicationDeliveryHandler) Create(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		response.Unauthorized(w, "trusted context required")
		return
	}
	var req applicationDeliveryCreateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		response.BadRequest(w, "invalid application delivery body")
		return
	}
	if _, err := uuid.Parse(strings.TrimSpace(req.TargetID)); err != nil {
		response.BadRequest(w, "targetId must be a UUID")
		return
	}
	if !boundedDeliveryText(req.Namespace, 63) || !boundedDeliveryText(req.ReleaseID, 256) ||
		!boundedDeliveryText(req.ReleaseVersion, 128) || !boundedDeliveryText(req.WorkloadName, 253) {
		response.BadRequest(w, "namespace, releaseId, releaseVersion and workloadName are required")
		return
	}
	for _, optional := range []string{req.ServiceName, req.IngressName, req.PVCName} {
		if optional != "" && !boundedDeliveryText(optional, 253) {
			response.BadRequest(w, "serviceName, ingressName and pvcName must be at most 253 characters")
			return
		}
	}
	resourceUID := strings.TrimSpace(req.ResourceUID)
	if resourceUID == "" {
		resourceUID = "pending"
	}
	if !boundedDeliveryText(resourceUID, 256) {
		response.BadRequest(w, "resourceUid must be at most 256 characters")
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "Planned"
	}
	if _, ok := applicationDeliveryStatuses[status]; !ok {
		response.BadRequest(w, "invalid status")
		return
	}
	var item ApplicationDeliveryBinding
	err := h.db.QueryRowContext(r.Context(), `
		INSERT INTO application_delivery_bindings (
			tenant_id, target_id, namespace, release_id, release_version, revision,
			resource_uid, pvc_name, ingress_name, status, workload_name, service_name
		) VALUES ($1, $2::uuid, $3, $4, $5,
			(SELECT COALESCE(MAX(revision), 0) + 1 FROM application_delivery_bindings
			 WHERE tenant_id = $1 AND target_id = $2::uuid AND namespace = $3 AND release_id = $4),
			$6, NULLIF($7,''), NULLIF($8,''), $9, NULLIF($10,''), NULLIF($11,''))
		RETURNING id, tenant_id, target_id::text, namespace, release_id, release_version, revision,
		          resource_uid, COALESCE(pvc_name,''), COALESCE(ingress_name,''), COALESCE(operation_id::text,''),
		          COALESCE(observation_generation,0), COALESCE(observation_revision,0), status,
		          created_at, updated_at, COALESCE(workload_name,''), COALESCE(service_name,'')`,
		trusted.TenantID, strings.TrimSpace(req.TargetID), req.Namespace, req.ReleaseID, req.ReleaseVersion,
		resourceUID, req.PVCName, req.IngressName, status, req.WorkloadName, req.ServiceName,
	).Scan(&item.ID, &item.TenantID, &item.TargetID, &item.Namespace, &item.ReleaseID, &item.ReleaseVersion,
		&item.Revision, &item.ResourceUID, &item.PVCName, &item.IngressName, &item.OperationID,
		&item.ObservationGeneration, &item.ObservationRevision, &item.Status, &item.CreatedAt, &item.UpdatedAt,
		&item.WorkloadName, &item.ServiceName)
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				response.Error(w, http.StatusConflict, response.CodeConflict, "application delivery binding already exists")
				return
			case "23503":
				response.BadRequest(w, "target does not belong to tenant")
				return
			}
		}
		response.InternalError(w, "create application delivery binding failed")
		return
	}
	response.Created(w, item)
}

func boundedDeliveryText(value string, max int) bool {
	return len(value) >= 1 && len(value) <= max
}
