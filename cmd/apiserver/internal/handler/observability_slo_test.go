package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/pkg/iam"
)

func TestSLOHandlerAggregatesOperationCapacityAndCertificateState(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expiry := time.Now().UTC().Add(20 * 24 * time.Hour)
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("query"), "hnb_tls_certificate_expiry_timestamp_seconds") {
			t.Fatalf("unexpected PromQL: %s", r.URL.Query().Get("query"))
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"result": []any{
			map[string]any{"value": []any{time.Now().Unix(), strconv.FormatInt(expiry.Unix(), 10)}},
		}}})
	}))
	defer prom.Close()
	mock.ExpectQuery("FROM operations o").WithArgs("tenant-a").WillReturnRows(
		sqlmock.NewRows([]string{"count", "stalled", "threshold"}).AddRow(4, 1, "30m"))
	mock.ExpectQuery("FROM slo_snapshots").WithArgs("tenant-a").WillReturnRows(
		sqlmock.NewRows([]string{"samples", "average", "last"}).AddRow(3, 75.5, time.Now()))
	mock.ExpectQuery("FROM runtime_target_storage_inventory").WithArgs("tenant-a").WillReturnRows(
		sqlmock.NewRows([]string{"targets", "known", "not_reported", "stale", "observed"}).AddRow(2, 5, 0, 0, time.Now()))
	h := NewSLOHandler(db, prom.URL)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/observability/slo", nil)
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: "tenant-a"}))
	recorder := httptest.NewRecorder()
	h.Get(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var envelope struct {
		Data sloResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	got := envelope.Data
	if got.Operations.Status != "Degraded" || got.Operations.CompliancePercent == nil || *got.Operations.CompliancePercent != 75 {
		t.Fatalf("operations = %+v", got.Operations)
	}
	if got.Operations.RollingSamples != 3 || got.Operations.RollingErrorBudgetPercent == nil || *got.Operations.RollingErrorBudgetPercent != 75.5 {
		t.Fatalf("rolling operations = %+v", got.Operations)
	}
	if got.Capacity.Status != "Healthy" {
		t.Fatalf("capacity = %+v", got.Capacity)
	}
	if got.Certificates.Status != "Warning" || got.Certificates.DaysRemaining == nil || *got.Certificates.DaysRemaining < 19 {
		t.Fatalf("certificates = %+v", got.Certificates)
	}
}

func TestSLOHandlerReturnsUnknownWhenBackendsHaveNoEvidence(t *testing.T) {
	h := NewSLOHandler(nil, "")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/observability/slo", nil)
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: "tenant-a"}))
	recorder := httptest.NewRecorder()
	h.Get(recorder, req)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"Unknown"`) {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
