package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTopologyApplyBindsAddWorkers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("FROM cluster_topology_specs").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"topology", "min_workers", "spec_version"}).AddRow("separated", 2, 3))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"role", "os", "arch", "labels"}).
		AddRow("control_plane", "Ubuntu 24.04.3 LTS", "amd64", []byte(`{"topology.kubernetes.io/zone":"az-1"}`)).
		AddRow("control_plane", "Ubuntu 24.04.3 LTS", "amd64", []byte(`{"topology.kubernetes.io/zone":"az-2"}`)).
		AddRow("control_plane", "Ubuntu 24.04.3 LTS", "amd64", []byte(`{"topology.kubernetes.io/zone":"az-3"}`)))
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/topology/apply", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.ApplyTopology(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"bound"`) || !strings.Contains(rec.Body.String(), `"count":3`) || !strings.Contains(rec.Body.String(), `"intentKind":"AddNodesRuntimeTarget"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTopologyApplyBlocksFusedLabeling(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("FROM cluster_topology_specs").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"topology", "min_workers", "spec_version"}).AddRow("fused3", 2, 1))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"role", "os", "arch", "labels"}).
		AddRow("control_plane", "Ubuntu 24.04.3 LTS", "amd64", []byte(`{"topology.kubernetes.io/zone":"az-1"}`)))
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/topology/apply", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.ApplyTopology(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"blocked"`) || !strings.Contains(rec.Body.String(), "not executable") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
