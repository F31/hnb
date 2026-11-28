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

func TestTopologySpecReturnsDefaultWhenUnset(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM cluster_topology_specs").WithArgs("cluster-a").WillReturnError(sql.ErrNoRows)
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/topology/spec", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.GetTopologySpec(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"topology":"separated"`) || !strings.Contains(rec.Body.String(), `"persisted":false`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTopologySpecSavesAndRejectsStaleVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("SELECT spec_version").WithArgs("cluster-a").WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO cluster_topology_specs").WithArgs("cluster-a", "ha3n", 2, "subject-a").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("FROM cluster_topology_specs").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"spec_version", "created_at", "updated_at"}).AddRow(1, time.Now(), time.Now()))

	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPut, "/api/v1/resources/clusters/cluster-a/topology/spec", strings.NewReader(`{"topology":"ha3n","minWorkers":2,"expectedVersion":0}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.PutTopologySpec(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"specVersion":1`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("SELECT spec_version").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"spec_version"}).AddRow(2))
	req = withTrusted(httptest.NewRequest(http.MethodPut, "/api/v1/resources/clusters/cluster-a/topology/spec", strings.NewReader(`{"topology":"fused3","minWorkers":2,"expectedVersion":1}`)))
	req.SetPathValue("id", "cluster-a")
	rec = httptest.NewRecorder()
	handler.PutTopologySpec(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale status=%d body=%s", rec.Code, rec.Body.String())
	}
}
