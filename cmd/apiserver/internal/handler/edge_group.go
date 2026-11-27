package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/iam"
	"github.com/google/uuid"
)

const maxEdgeGroupBody = 64 << 10

type EdgeGroupHandler struct {
	db  *sql.DB
	now func() time.Time
	ttl time.Duration
}

type edgeGroup struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenantId"`
	Name                string     `json:"name"`
	Generation          int64      `json:"generation"`
	MemberCount         int        `json:"memberCount"`
	Members             []string   `json:"members,omitempty"`
	OfflineGraceSeconds int        `json:"offlineGraceSeconds"`
	CachePolicy         string     `json:"cachePolicy"`
	RetiredAt           *time.Time `json:"retiredAt,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

func NewEdgeGroupHandler(db *sql.DB) *EdgeGroupHandler {
	return &EdgeGroupHandler{db: db, now: func() time.Time { return time.Now().UTC() }, ttl: iam.DefaultEnrollmentTTL}
}

func (h *EdgeGroupHandler) Create(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !decodeEdgeGroupBody(w, r, &input) || strings.TrimSpace(input.Name) == "" || len(input.Name) > 128 {
		responseError(w, http.StatusBadRequest, "INVALID_EDGE_GROUP", "name is required and must be at most 128 characters.")
		return
	}
	now := h.now()
	group := edgeGroup{TenantID: trusted.TenantID, Name: strings.TrimSpace(input.Name), Generation: 1, CreatedAt: now, UpdatedAt: now}
	err := h.db.QueryRowContext(r.Context(), `
		INSERT INTO edge_groups (tenant_id, name, generation, created_at, updated_at)
		VALUES ($1, $2, 1, $3, $3)
		RETURNING id`, group.TenantID, group.Name, now).Scan(&group.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			responseError(w, http.StatusConflict, "EDGE_GROUP_EXISTS", "An EdgeGroup with this name already exists.")
			return
		}
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup could not be created.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusCreated, map[string]any{"data": group})
}

func (h *EdgeGroupHandler) List(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT g.id, g.tenant_id, g.name, g.generation, g.offline_grace_seconds, g.cache_policy,
		       g.retired_at, g.created_at, g.updated_at, count(m.target_id)
		FROM edge_groups g LEFT JOIN edge_group_members m ON m.group_id = g.id
		WHERE g.tenant_id = $1 GROUP BY g.id ORDER BY g.name`, trusted.TenantID)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_READ_FAILED", "EdgeGroups could not be read.")
		return
	}
	defer rows.Close()
	groups := []edgeGroup{}
	for rows.Next() {
		var group edgeGroup
		var retiredAt sql.NullTime
		if err := rows.Scan(&group.ID, &group.TenantID, &group.Name, &group.Generation, &group.OfflineGraceSeconds, &group.CachePolicy, &retiredAt, &group.CreatedAt, &group.UpdatedAt, &group.MemberCount); err != nil {
			responseError(w, http.StatusInternalServerError, "EDGE_GROUP_READ_FAILED", "EdgeGroups could not be read.")
			return
		}
		if retiredAt.Valid {
			value := retiredAt.Time
			group.RetiredAt = &value
		}
		groups = append(groups, group)
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": groups, "total": len(groups)})
}

func (h *EdgeGroupHandler) Get(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	group, err := h.group(r, trusted.TenantID, r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "EDGE_GROUP_NOT_FOUND", "EdgeGroup was not found.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": group})
}

func (h *EdgeGroupHandler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	var input struct {
		OfflineGraceSeconds int    `json:"offlineGraceSeconds"`
		CachePolicy         string `json:"cachePolicy"`
	}
	if !decodeEdgeGroupBody(w, r, &input) || input.OfflineGraceSeconds < 0 || input.OfflineGraceSeconds > 86400 || (input.CachePolicy != "retain" && input.CachePolicy != "purge") {
		responseError(w, http.StatusBadRequest, "INVALID_EDGE_GROUP", "offlineGraceSeconds must be 0-86400 and cachePolicy must be retain or purge.")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `
		UPDATE edge_groups SET offline_grace_seconds=$1, cache_policy=$2, updated_at=$3
		WHERE id=$4 AND tenant_id=$5 AND retired_at IS NULL`, input.OfflineGraceSeconds, input.CachePolicy, h.now(), r.PathValue("id"), trusted.TenantID)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup policy could not be updated.")
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		responseError(w, http.StatusNotFound, "EDGE_GROUP_NOT_FOUND", "EdgeGroup was not found or is retired.")
		return
	}
	group, err := h.group(r, trusted.TenantID, r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_READ_FAILED", "EdgeGroup could not be read.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": group})
}

func (h *EdgeGroupHandler) SetMembers(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	var input struct {
		TargetIDs []string `json:"targetIds"`
	}
	if !decodeEdgeGroupBody(w, r, &input) || len(input.TargetIDs) > 100 {
		responseError(w, http.StatusBadRequest, "INVALID_EDGE_GROUP", "targetIds must contain at most 100 entries.")
		return
	}
	seen := map[string]bool{}
	for _, targetID := range input.TargetIDs {
		if _, err := uuid.Parse(targetID); err != nil || seen[targetID] {
			responseError(w, http.StatusBadRequest, "INVALID_EDGE_GROUP", "targetIds contains an invalid or duplicate target.")
			return
		}
		seen[targetID] = true
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup could not be updated.")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE edge_groups SET generation = generation + 1, updated_at = $1 WHERE id = $2 AND tenant_id = $3`, h.now(), r.PathValue("id"), trusted.TenantID)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup could not be updated.")
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		responseError(w, http.StatusNotFound, "EDGE_GROUP_NOT_FOUND", "EdgeGroup was not found.")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM edge_group_members WHERE group_id = $1`, r.PathValue("id")); err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup members could not be updated.")
		return
	}
	for _, targetID := range input.TargetIDs {
		var targetType string
		if err := tx.QueryRowContext(r.Context(), `SELECT target_type FROM runtime_targets WHERE id = $1 AND tenant_id = $2`, targetID, trusted.TenantID).Scan(&targetType); err != nil || targetType != "edge_runtime" {
			responseError(w, http.StatusBadRequest, "INVALID_EDGE_TARGET", "Only tenant-owned edge_runtime targets can join an EdgeGroup.")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO edge_group_members (group_id, target_id, added_at) VALUES ($1, $2, $3)`, r.PathValue("id"), targetID, h.now()); err != nil {
			responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup members could not be updated.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup could not be updated.")
		return
	}
	group, err := h.group(r, trusted.TenantID, r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_READ_FAILED", "EdgeGroup could not be read.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": group})
}

func (h *EdgeGroupHandler) BatchEnroll(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	group, err := h.group(r, trusted.TenantID, r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "EDGE_GROUP_NOT_FOUND", "EdgeGroup was not found.")
		return
	}
	if group.RetiredAt != nil {
		responseError(w, http.StatusConflict, "EDGE_GROUP_RETIRED", "EdgeGroup is retired and cannot issue new enrollments.")
		return
	}
	if len(group.Members) == 0 {
		responseError(w, http.StatusConflict, "EDGE_GROUP_EMPTY", "EdgeGroup has no members.")
		return
	}
	now := h.now()
	enrollments := make([]map[string]any, 0, len(group.Members))
	for _, targetID := range group.Members {
		secret, hash, err := iam.NewEnrollmentSecret()
		if err != nil {
			responseError(w, http.StatusInternalServerError, "EDGE_GROUP_ENROLLMENT_FAILED", "Enrollment credential could not be created.")
			return
		}
		recordID := uuid.NewString()
		expiresAt := now.Add(h.ttl)
		if _, err := h.db.ExecContext(r.Context(), `
			INSERT INTO service_enrollment_credentials
			(id, token_hash, tenant_id, target_id, expected_subject, issued_by_subject_id, expires_at, created_at,
			 edge_group_id, edge_group_generation)
			VALUES ($1, $2, $3, $4, 'edge-agent', $5, $6, $7, $8, $9)`,
			recordID, hash, trusted.TenantID, targetID, nullableEdgeUUID(trusted.SubjectID), expiresAt, now, group.ID, group.Generation); err != nil {
			responseError(w, http.StatusInternalServerError, "EDGE_GROUP_ENROLLMENT_FAILED", "Enrollment credential could not be created.")
			return
		}
		enrollments = append(enrollments, map[string]any{"targetId": targetID, "enrollmentId": recordID, "enrollmentSecret": secret, "expiresAt": expiresAt.Format(time.RFC3339), "generation": group.Generation})
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"groupId": group.ID, "generation": group.Generation,
		"offlineGraceSeconds": group.OfflineGraceSeconds, "cachePolicy": group.CachePolicy,
		"enrollments": enrollments,
	}})
}

func (h *EdgeGroupHandler) Retire(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	now := h.now()
	result, err := h.db.ExecContext(r.Context(), `
		UPDATE edge_groups SET retired_at = $1, generation = generation + 1, updated_at = $1
		WHERE id = $2 AND tenant_id = $3 AND retired_at IS NULL`, now, r.PathValue("id"), trusted.TenantID)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_WRITE_FAILED", "EdgeGroup could not be retired.")
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		responseError(w, http.StatusNotFound, "EDGE_GROUP_NOT_FOUND", "EdgeGroup was not found or is already retired.")
		return
	}
	group, err := h.group(r, trusted.TenantID, r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusInternalServerError, "EDGE_GROUP_READ_FAILED", "EdgeGroup could not be read.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": group})
}

func (h *EdgeGroupHandler) group(r *http.Request, tenantID, id string) (*edgeGroup, error) {
	var group edgeGroup
	var retiredAt sql.NullTime
	if err := h.db.QueryRowContext(r.Context(), `SELECT id, tenant_id, name, generation, offline_grace_seconds, cache_policy, retired_at, created_at, updated_at FROM edge_groups WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&group.ID, &group.TenantID, &group.Name, &group.Generation, &group.OfflineGraceSeconds, &group.CachePolicy, &retiredAt, &group.CreatedAt, &group.UpdatedAt); err != nil {
		return nil, err
	}
	if retiredAt.Valid {
		value := retiredAt.Time
		group.RetiredAt = &value
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT target_id FROM edge_group_members WHERE group_id = $1 ORDER BY added_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var targetID string
		if err := rows.Scan(&targetID); err != nil {
			return nil, err
		}
		group.Members = append(group.Members, targetID)
		group.MemberCount++
	}
	return &group, nil
}

func decodeEdgeGroupBody(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxEdgeGroupBody)
	if err := json.NewDecoder(r.Body).Decode(value); err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return true
}

func writeEdgeGroupJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func responseError(w http.ResponseWriter, status int, code, message string) {
	writeEdgeGroupJSON(w, status, map[string]any{"error": code, "message": message})
}

func nullableEdgeUUID(value string) any {
	if _, err := uuid.Parse(value); err != nil {
		return nil
	}
	return value
}
