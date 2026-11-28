package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestBuildNodeChangePlanAddRemoveReplace(t *testing.T) {
	nodes := []nodeUpgradeInput{{NodeID: "n1", Name: "worker-1", Role: "worker", Status: "Ready"}, {NodeID: "cp1", Name: "cp-1", Role: "control_plane", Status: "Ready"}}
	add, err := buildNodeChangePlan(nodeChangeRequest{Action: "add", Nodes: []string{"worker-2"}}, nodes)
	if err != nil || add.Status != "ready" || len(add.Steps) != 3 {
		t.Fatalf("add = %+v err=%v", add, err)
	}
	if _, err := buildNodeChangePlan(nodeChangeRequest{Action: "add", Nodes: []string{"worker-1"}}, nodes); err == nil {
		t.Fatal("duplicate add accepted")
	}
	remove, err := buildNodeChangePlan(nodeChangeRequest{Action: "remove", NodeID: "cp1"}, nodes)
	if err != nil || remove.Status != "blocked" || remove.Checks[0].ID != "control-plane-quorum" {
		t.Fatalf("remove = %+v err=%v", remove, err)
	}
	replace, err := buildNodeChangePlan(nodeChangeRequest{Action: "replace", NodeID: "n1", Replacement: "worker-9"}, nodes)
	if err != nil || replace.Status != "ready" || replace.Steps[0].Action != "add-replacement" {
		t.Fatalf("replace = %+v err=%v", replace, err)
	}
}

func TestNodeChangePlanHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT target_type").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("kubernetes"))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"id", "name", "role", "node_status", "zone", "kubelet_version", "workload_host"}).
		AddRow("node-1", "worker-1", "worker", "Ready", "az-1", "v1.35.0", false))
	handler := NewResourceClusterHandler(db, "")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/nodes/change-plan", strings.NewReader(`{"action":"remove","nodeId":"node-1"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.GetNodeChangePlan(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"action":"drain"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
