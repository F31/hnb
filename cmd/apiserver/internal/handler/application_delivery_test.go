package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/pkg/iam"
	"github.com/lib/pq"
)

func TestApplicationDeliveryListIsTenantScopedAndReturnsLatest(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectQuery(regexp.QuoteMeta("WHERE tenant_id = $1")).
		WithArgs("tenant-a", "", "", "", 50).
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "target_id", "namespace", "release_id", "release_version", "revision", "resource_uid", "pvc_name", "ingress_name", "operation_id", "observation_generation", "observation_revision", "status", "created_at", "updated_at", "workload_name", "service_name"}).
			AddRow("delivery-1", "tenant-a", "target-a", "app", "release-1", "1.0.0", 2, "uid-1", "data", "route", "op-1", 3, 7, "Ready", now, now, "demo", "demo-svc"))
	handler := NewApplicationDeliveryHandler(db)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/application-deliveries", nil)
	request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{
		SubjectID: "subject-a", SubjectType: "user", MembershipID: "membership-a", TenantID: "tenant-a",
		ScopedPermissions: []iam.ScopedPermission{{ResourceKind: string(iam.ResourceApplicationDelivery), Action: iam.ActionList, TenantID: "tenant-a"}},
	}))
	recorder := httptest.NewRecorder()
	handler.List(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list status = %d %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data struct {
			Items []ApplicationDeliveryBinding `json:"items"`
			Total int                          `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.Total != 1 || payload.Data.Items[0].TenantID != "tenant-a" || payload.Data.Items[0].Revision != 2 || payload.Data.Items[0].PVCName != "data" {
		t.Fatalf("unexpected delivery payload: %+v", payload)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationDeliveryRejectsInvalidTargetBeforeQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := NewApplicationDeliveryHandler(db)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/application-deliveries?targetId=not-a-uuid", nil)
	request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{TenantID: "tenant-a"}))
	recorder := httptest.NewRecorder()
	handler.List(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid target status = %d", recorder.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationDeliveryCreateDefaultsRevisionAndStatus(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	columns := []string{"id", "tenant_id", "target_id", "namespace", "release_id", "release_version", "revision", "resource_uid", "pvc_name", "ingress_name", "operation_id", "observation_generation", "observation_revision", "status", "created_at", "updated_at", "workload_name", "service_name"}
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO application_delivery_bindings")).
		WithArgs("tenant-a", "11111111-1111-4111-8111-111111111111", "app", "release-1", "1.0.0", "pending", "", "", "Planned", "demo", "").
		WillReturnRows(sqlmock.NewRows(columns).
			AddRow("delivery-1", "tenant-a", "11111111-1111-4111-8111-111111111111", "app", "release-1", "1.0.0", 1, "pending", "", "", "", 0, 0, "Planned", now, now, "demo", ""))
	handler := NewApplicationDeliveryHandler(db)
	body := strings.NewReader(`{"targetId":"11111111-1111-4111-8111-111111111111","namespace":"app","releaseId":"release-1","releaseVersion":"1.0.0","workloadName":"demo"}`)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/application-deliveries", body)
	request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{TenantID: "tenant-a", SubjectID: "subject-a"}))
	recorder := httptest.NewRecorder()
	handler.Create(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data ApplicationDeliveryBinding `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.Revision != 1 || payload.Data.Status != "Planned" || payload.Data.ResourceUID != "pending" || payload.Data.WorkloadName != "demo" {
		t.Fatalf("unexpected create payload: %+v", payload.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationDeliveryCreateRejectsInvalidInputBeforeQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := NewApplicationDeliveryHandler(db)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/application-deliveries", strings.NewReader(`{"targetId":"not-a-uuid","namespace":"app","releaseId":"r","releaseVersion":"1","workloadName":"demo"}`))
	request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{TenantID: "tenant-a"}))
	recorder := httptest.NewRecorder()
	handler.Create(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid target status = %d", recorder.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationDeliveryCreateMapsUniqueAndForeignKeyConflicts(t *testing.T) {
	for name, code := range map[string]string{"duplicate": "23505", "foreign-key": "23503"} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO application_delivery_bindings")).
				WillReturnError(&pq.Error{Code: pq.ErrorCode(code)})
			handler := NewApplicationDeliveryHandler(db)
			body := strings.NewReader(`{"targetId":"11111111-1111-4111-8111-111111111111","namespace":"app","releaseId":"release-1","releaseVersion":"1.0.0","workloadName":"demo"}`)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/application-deliveries", body)
			request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{TenantID: "tenant-a"}))
			recorder := httptest.NewRecorder()
			handler.Create(recorder, request)
			want := http.StatusConflict
			if code == "23503" {
				want = http.StatusBadRequest
			}
			if recorder.Code != want {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, want, recorder.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
