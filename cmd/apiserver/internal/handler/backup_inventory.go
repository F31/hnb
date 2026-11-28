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
)

type BackupInventoryHandler struct {
	db *sql.DB
}

func NewBackupInventoryHandler(db *sql.DB) *BackupInventoryHandler {
	return &BackupInventoryHandler{db: db}
}

type backupPolicyItem struct {
	Name         string `json:"name"`
	Cluster      string `json:"cluster"`
	Status       string `json:"status"`
	BackupMethod string `json:"backupMethod"`
	NextBackupAt string `json:"nextBackupAt"`
	CreatedAt    string `json:"createdAt"`
}

type backupTaskItem struct {
	BackupFileName string `json:"backupFileName"`
	SourceCluster  string `json:"sourceCluster"`
	BackupPolicy   string `json:"backupPolicy"`
	StartTime      string `json:"startTime"`
	EndTime        string `json:"endTime"`
	Status         string `json:"status"`
	Progress       int    `json:"progress"`
	ExecType       string `json:"execType"`
}

type restoreTaskItem struct {
	Name            string `json:"name"`
	TargetCluster   string `json:"targetCluster"`
	TargetNamespace string `json:"targetNamespace"`
	RestoredFile    string `json:"restoredFile"`
	Status          string `json:"status"`
	Progress        int    `json:"progress"`
	Description     string `json:"description"`
	CreatedAt       string `json:"createdAt"`
}

type backupRepositoryItem struct {
	Name           string `json:"name"`
	Cluster        string `json:"cluster"`
	AccessURL      string `json:"accessUrl"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	Availability   string `json:"availability"`
	ForcePathStyle bool   `json:"forcePathStyle"`
}

func (h *BackupInventoryHandler) Policies(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT p.name, COALESCE(t.name, ''), p.status, p.backup_method, p.next_backup_at, p.created_at
		FROM backup_policies p
		LEFT JOIN runtime_targets t ON t.id = p.cluster_id
		WHERE p.cluster_id = $1 AND ($2 = '' OR p.name ILIKE '%' || $2 || '%')
		ORDER BY p.created_at DESC`, clusterID, strings.TrimSpace(r.URL.Query().Get("keyword")))
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()
	items := make([]backupPolicyItem, 0)
	for rows.Next() {
		var item backupPolicyItem
		var next sql.NullTime
		var created time.Time
		if err := rows.Scan(&item.Name, &item.Cluster, &item.Status, &item.BackupMethod, &next, &created); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		item.NextBackupAt = formatOptionalTime(next)
		item.CreatedAt = created.Format(time.RFC3339)
		items = append(items, item)
	}
	response.Success(w, map[string]any{"items": items})
}

func (h *BackupInventoryHandler) Tasks(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT backup_file_name, source_cluster, backup_policy, start_time, end_time, status, progress, exec_type
		FROM backup_tasks
		WHERE cluster_id = $1 AND ($2 = '' OR backup_file_name ILIKE '%' || $2 || '%')
		ORDER BY start_time DESC NULLS LAST, created_at DESC`, clusterID, strings.TrimSpace(r.URL.Query().Get("keyword")))
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()
	items := make([]backupTaskItem, 0)
	for rows.Next() {
		var item backupTaskItem
		var start, end sql.NullTime
		if err := rows.Scan(&item.BackupFileName, &item.SourceCluster, &item.BackupPolicy, &start, &end, &item.Status, &item.Progress, &item.ExecType); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		item.StartTime = formatOptionalTime(start)
		item.EndTime = formatOptionalTime(end)
		items = append(items, item)
	}
	response.Success(w, map[string]any{"items": items})
}

func (h *BackupInventoryHandler) Restores(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT name, target_cluster, target_namespace, restored_file, status, progress, description, created_at
		FROM restore_tasks
		WHERE cluster_id = $1 AND ($2 = '' OR name ILIKE '%' || $2 || '%')
		ORDER BY created_at DESC`, clusterID, strings.TrimSpace(r.URL.Query().Get("keyword")))
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()
	items := make([]restoreTaskItem, 0)
	for rows.Next() {
		var item restoreTaskItem
		var created time.Time
		if err := rows.Scan(&item.Name, &item.TargetCluster, &item.TargetNamespace, &item.RestoredFile, &item.Status, &item.Progress, &item.Description, &created); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		item.CreatedAt = created.Format(time.RFC3339)
		items = append(items, item)
	}
	response.Success(w, map[string]any{"items": items})
}

func (h *BackupInventoryHandler) Repositories(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT r.name, COALESCE(t.name, ''), r.access_url, r.region, r.bucket, r.availability, r.force_path_style
		FROM backup_repositories r
		LEFT JOIN runtime_targets t ON t.id = r.cluster_id
		WHERE r.cluster_id = $1 AND ($2 = '' OR r.name ILIKE '%' || $2 || '%')
		ORDER BY r.created_at DESC`, clusterID, strings.TrimSpace(r.URL.Query().Get("keyword")))
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()
	items := make([]backupRepositoryItem, 0)
	for rows.Next() {
		var item backupRepositoryItem
		if err := rows.Scan(&item.Name, &item.Cluster, &item.AccessURL, &item.Region, &item.Bucket, &item.Availability, &item.ForcePathStyle); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		items = append(items, item)
	}
	response.Success(w, map[string]any{"items": items})
}

func formatOptionalTime(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.Format(time.RFC3339)
}

func (h *BackupInventoryHandler) Plan(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	var input struct {
		Components []string `json:"components"`
		Repository string   `json:"repository"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&input); err != nil || strings.TrimSpace(input.Repository) == "" {
		response.BadRequest(w, "backup plan requires components and a repository")
		return
	}
	var repository backupRepositoryItem
	err := h.db.QueryRowContext(r.Context(), `
		SELECT r.name, COALESCE(t.name, ''), r.access_url, r.region, r.bucket, r.availability, r.force_path_style
		FROM backup_repositories r
		LEFT JOIN runtime_targets t ON t.id = r.cluster_id
		WHERE r.cluster_id = $1 AND r.name = $2`, clusterID, input.Repository).
		Scan(&repository.Name, &repository.Cluster, &repository.AccessURL, &repository.Region, &repository.Bucket, &repository.Availability, &repository.ForcePathStyle)
	if errors.Is(err, sql.ErrNoRows) {
		response.NotFound(w, "backup repository not found")
		return
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	plan, err := buildBackupPlan(input.Components, repository)
	if err != nil {
		response.BadRequest(w, err.Error())
		return
	}
	response.Success(w, plan)
}

func (h *BackupInventoryHandler) RestorePlan(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	var input struct {
		BackupFile      string   `json:"backupFile"`
		Components      []string `json:"components"`
		TargetNamespace string   `json:"targetNamespace"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&input); err != nil || strings.TrimSpace(input.BackupFile) == "" {
		response.BadRequest(w, "restore plan requires a backup file")
		return
	}
	var sourceCluster, backupStatus string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT source_cluster, status FROM backup_tasks
		WHERE cluster_id = $1 AND backup_file_name = $2
		ORDER BY created_at DESC LIMIT 1`, clusterID, input.BackupFile).Scan(&sourceCluster, &backupStatus)
	if errors.Is(err, sql.ErrNoRows) {
		response.NotFound(w, "backup file not found")
		return
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	plan, err := buildRestorePlan(input.Components, input.BackupFile, sourceCluster, backupStatus, input.TargetNamespace)
	if err != nil {
		response.BadRequest(w, err.Error())
		return
	}
	response.Success(w, plan)
}
