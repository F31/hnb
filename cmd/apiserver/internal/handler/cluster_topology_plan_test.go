package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTopologyPlanSuggestsWorkers(t *testing.T) {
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
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/topology/plan?topology=ha3n&minWorkers=2", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.GetTopologyPlan(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"add-workers"`) || !strings.Contains(rec.Body.String(), `"count":2`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
