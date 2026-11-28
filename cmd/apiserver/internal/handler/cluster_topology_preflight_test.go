package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTopologyPreflightReadsNodeProjection(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WithArgs("cluster-a", "tenant-a", "").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	rows := sqlmock.NewRows([]string{"role", "os", "arch", "labels"})
	for _, node := range []struct{ role, zone string }{
		{"control_plane", "az-1"}, {"control_plane", "az-2"}, {"control_plane", "az-3"},
		{"worker", "az-1"}, {"worker", "az-2"}, {"worker", "az-3"},
	} {
		labels := `{"topology.kubernetes.io/zone":"` + node.zone + `"}`
		rows.AddRow(node.role, "Ubuntu 24.04.3 LTS", "amd64", []byte(labels))
	}
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a").WillReturnRows(rows)
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/topology/preflight?topology=separated", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.TopologyPreflight(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"status":"warning"`, `"controlPlane":3`, `"workers":3`, `"zones":3`, `"id":"worker-count","status":"pass"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
	if !strings.Contains(body, `"control-plane-taint","status":"unknown"`) {
		t.Fatalf("taint check missing: %s", body)
	}
}

func TestTopologyPreflightBlocksInsufficientWorkers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	rows := sqlmock.NewRows([]string{"role", "os", "arch", "labels"})
	for _, zone := range []string{"az-1", "az-2", "az-3"} {
		rows.AddRow("control_plane", "Ubuntu 24.04", "amd64", []byte(`{"topology.kubernetes.io/zone":"`+zone+`"}`))
	}
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a").WillReturnRows(rows)
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/topology/preflight?topology=ha3n&minWorkers=2", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.TopologyPreflight(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"blocked"`) || !strings.Contains(rec.Body.String(), "additional workload hosts") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
