package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/pkg/iam"
)

func TestEdgeGroupCreateUsesTrustedTenant(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`INSERT INTO edge_groups`).
		WithArgs("tenant-a", "edge-west", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("group-1"))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/edge-groups", strings.NewReader(`{"name":"edge-west"}`))
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}))
	rec := httptest.NewRecorder()
	NewEdgeGroupHandler(db).Create(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"tenantId":"tenant-a"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEdgeGroupMembersRejectNonEdgeTargets(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE edge_groups`).WithArgs(sqlmock.AnyArg(), "group-1", "tenant-a").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM edge_group_members`).WithArgs("group-1").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT target_type FROM runtime_targets`).WithArgs("11111111-1111-1111-1111-111111111111", "tenant-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectRollback()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/edge-groups/group-1/members", strings.NewReader(`{"targetIds":["11111111-1111-1111-1111-111111111111"]}`))
	req.SetPathValue("id", "group-1")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}))
	rec := httptest.NewRecorder()
	NewEdgeGroupHandler(db).SetMembers(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEdgeGroupRetireFencesGenerationAndKeepsMembers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectExec(`UPDATE edge_groups SET retired_at`).WithArgs(sqlmock.AnyArg(), "group-1", "tenant-a").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id, tenant_id, name, generation, offline_grace_seconds, cache_policy, retired_at, created_at, updated_at FROM edge_groups`).
		WithArgs("group-1", "tenant-a").
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "name", "generation", "offline_grace_seconds", "cache_policy", "retired_at", "created_at", "updated_at"}).
			AddRow("group-1", "tenant-a", "edge-west", 2, 300, "retain", nil, time.Now(), time.Now()))
	mock.ExpectQuery(`SELECT target_id FROM edge_group_members`).WithArgs("group-1").
		WillReturnRows(sqlmock.NewRows([]string{"target_id"}).AddRow("11111111-1111-1111-1111-111111111111"))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/edge-groups/group-1:retire", nil)
	req.SetPathValue("id", "group-1")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}))
	rec := httptest.NewRecorder()
	NewEdgeGroupHandler(db).Retire(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"memberCount":1`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEdgeGroupUpdatePolicyRejectsInvalidValues(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/edge-groups/group-1", strings.NewReader(`{"offlineGraceSeconds":90000,"cachePolicy":"purge"}`))
	req.SetPathValue("id", "group-1")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}))
	rec := httptest.NewRecorder()
	NewEdgeGroupHandler(db).UpdatePolicy(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEdgeGroupUpdatePolicyPersistsWithoutChangingGeneration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectExec(`UPDATE edge_groups SET offline_grace_seconds`).
		WithArgs(600, "purge", sqlmock.AnyArg(), "group-1", "tenant-a").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id, tenant_id, name, generation, offline_grace_seconds, cache_policy, retired_at, created_at, updated_at FROM edge_groups`).
		WithArgs("group-1", "tenant-a").
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "name", "generation", "offline_grace_seconds", "cache_policy", "retired_at", "created_at", "updated_at"}).
			AddRow("group-1", "tenant-a", "edge-west", 2, 600, "purge", nil, time.Now(), time.Now()))
	mock.ExpectQuery(`SELECT target_id FROM edge_group_members`).WithArgs("group-1").
		WillReturnRows(sqlmock.NewRows([]string{"target_id"}))
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/edge-groups/group-1", strings.NewReader(`{"offlineGraceSeconds":600,"cachePolicy":"purge"}`))
	req.SetPathValue("id", "group-1")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}))
	rec := httptest.NewRecorder()
	NewEdgeGroupHandler(db).UpdatePolicy(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cachePolicy":"purge"`) || !strings.Contains(rec.Body.String(), `"generation":2`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
