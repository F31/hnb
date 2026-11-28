package handler

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNodeMaintenancePolicyDefaults(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("FROM cluster_node_maintenance_policies").WithArgs("cluster-a").WillReturnError(sql.ErrNoRows)
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/maintenance-policy", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.GetNodeMaintenancePolicy(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"maxUnavailable":1`) || !strings.Contains(rec.Body.String(), `"drainTimeoutSeconds":600`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNodeMaintenancePolicyUpdate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("INSERT INTO cluster_node_maintenance_policies").
		WithArgs("cluster-a", 1, 900, false).
		WillReturnRows(sqlmock.NewRows([]string{"max_unavailable", "drain_timeout_seconds", "require_pdb_ack"}).AddRow(1, 900, false))
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPut, "/api/v1/resources/clusters/cluster-a/maintenance-policy", strings.NewReader(`{"maxUnavailable":1,"drainTimeoutSeconds":900,"requirePdbAcknowledgement":false}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.UpdateNodeMaintenancePolicy(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"drainTimeoutSeconds":900`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNodeMaintenancePolicyRejectsParallelDrain(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPut, "/api/v1/resources/clusters/cluster-a/maintenance-policy", strings.NewReader(`{"maxUnavailable":2,"drainTimeoutSeconds":900,"requirePdbAcknowledgement":true}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.UpdateNodeMaintenancePolicy(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
