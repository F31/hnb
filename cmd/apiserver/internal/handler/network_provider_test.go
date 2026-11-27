package handler

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNetworkProviderUpsertQueuesPendingBinding(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WithArgs("cluster-a", "tenant-a", "").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT COALESCE").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery(`SELECT count\(\*\) FROM provider_bindings`).WithArgs("cluster-a", "cilium").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("FROM provider_bindings").WithArgs("cluster-a", "cilium").WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO provider_bindings").WillReturnResult(sqlmock.NewResult(1, 1))

	handler := NewNetworkProviderHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/network-providers", strings.NewReader(`{"provider":"cilium","version":"v1.20.1"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Upsert(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"phase":"pending"`) || !strings.Contains(rec.Body.String(), `"version":"v1.20.1"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkProviderRejectsUnpinnedOrUnknownProvider(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for range 3 {
		mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	}
	handler := NewNetworkProviderHandler(db)
	for _, body := range []string{
		`{"provider":"cilium","version":""}`,
		`{"provider":"cilium","version":"latest"}`,
		`{"provider":"multus","version":"v1.0.0"}`,
	} {
		req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/network-providers", strings.NewReader(body)))
		req.SetPathValue("id", "cluster-a")
		rec := httptest.NewRecorder()
		handler.Upsert(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body=%s status=%d", body, rec.Code)
		}
	}
}

func TestNetworkProviderDeleteMarksUninstalling(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM provider_bindings").WithArgs("cluster-a", "cilium").WillReturnRows(sqlmock.NewRows([]string{
		"id", "cluster_id", "provider", "version", "phase", "ref_count", "health_failures", "last_health_at", "last_error", "created_at", "updated_at",
	}).AddRow("binding-a", "cluster-a", "cilium", "v1.20.1", "ready", 0, 0, nil, nil, time.Now(), time.Now()))
	mock.ExpectExec("UPDATE provider_bindings").WithArgs("binding-a", "uninstalling", 0, nil).WillReturnResult(sqlmock.NewResult(1, 1))
	handler := NewNetworkProviderHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodDelete, "/api/v1/resources/clusters/cluster-a/network-providers/cilium", nil))
	req.SetPathValue("id", "cluster-a")
	req.SetPathValue("provider", "cilium")
	rec := httptest.NewRecorder()
	handler.Delete(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"phase":"uninstalling"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNetworkProviderRejectsConflictingCNI(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT COALESCE").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery(`SELECT count\(\*\) FROM provider_bindings`).WithArgs("cluster-a", "cilium").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	handler := NewNetworkProviderHandler(db)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/network-providers", strings.NewReader(`{"provider":"cilium","version":"v1.20.1"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Upsert(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "another network provider") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
