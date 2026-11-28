package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestBackupPoliciesReadModel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery("FROM backup_policies").
		WithArgs("cluster-a", "daily").
		WillReturnRows(sqlmock.NewRows([]string{"name", "cluster", "status", "backup_method", "next_backup_at", "created_at"}).
			AddRow("daily", "prod", "enabled", "full", now.Add(time.Hour), now))
	handler := NewBackupInventoryHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/backups/policies?keyword=daily", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Policies(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"daily"`) || !strings.Contains(rec.Body.String(), `"nextBackupAt":"2026-11-27T13:00:00Z"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBackupRepositoriesReadModelEmpty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM backup_repositories").
		WithArgs("cluster-a", "").
		WillReturnRows(sqlmock.NewRows([]string{"name", "cluster", "access_url", "region", "bucket", "availability", "force_path_style"}))
	handler := NewBackupInventoryHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/backups/repositories", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Repositories(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBuildBackupPlanOrdersComponents(t *testing.T) {
	plan, err := buildBackupPlan([]string{"harbor", "etcd", "nats", "postgres", "etcd"}, backupRepositoryItem{Name: "primary", Availability: "available"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != "ready" || len(plan.Steps) != 4 || plan.Steps[0].Component != "etcd" || plan.Steps[3].Component != "harbor" {
		t.Fatalf("plan = %+v", plan)
	}
	blocked, err := buildBackupPlan([]string{"postgres"}, backupRepositoryItem{Name: "dr", Availability: "unavailable"})
	if err != nil || blocked.Status != "blocked" || blocked.Checks[0].Status != "blocked" {
		t.Fatalf("blocked = %+v err=%v", blocked, err)
	}
}

func TestBackupPlanHandlerUsesRepository(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM backup_repositories").
		WithArgs("cluster-a", "primary").
		WillReturnRows(sqlmock.NewRows([]string{"name", "cluster", "access_url", "region", "bucket", "availability", "force_path_style"}).
			AddRow("primary", "prod", "s3://backup", "cn-east-1", "hnb", "available", true))
	handler := NewBackupInventoryHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/backups/plan", strings.NewReader(`{"components":["postgres","etcd"],"repository":"primary"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Plan(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"component":"etcd"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBuildRestorePlanBlocksFailedBackup(t *testing.T) {
	plan, err := buildRestorePlan([]string{"postgres", "etcd"}, "backup-1", "prod", "failed", "restore")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != "blocked" || plan.Checks[0].Status != "blocked" || plan.Steps[0].Component != "etcd" {
		t.Fatalf("plan = %+v", plan)
	}
	ready, err := buildRestorePlan([]string{"postgres"}, "backup-1", "prod", "success", "restore")
	if err != nil || ready.Status != "ready" || ready.Steps[0].ID != "restore-postgres" {
		t.Fatalf("ready = %+v err=%v", ready, err)
	}
}

func TestRestorePlanHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM backup_tasks").
		WithArgs("cluster-a", "backup-1").
		WillReturnRows(sqlmock.NewRows([]string{"source_cluster", "status"}).AddRow("prod", "success"))
	handler := NewBackupInventoryHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/backups/restore-plan", strings.NewReader(`{"backupFile":"backup-1","components":["harbor","etcd"],"targetNamespace":"restore"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.RestorePlan(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"component":"etcd"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
