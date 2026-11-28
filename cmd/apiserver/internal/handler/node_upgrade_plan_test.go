package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestBuildNodeUpgradePlanOrdersWorkersBeforeControlPlane(t *testing.T) {
	plan := buildNodeUpgradePlan([]nodeUpgradeInput{
		{NodeID: "cp-1", Name: "cp-1", Role: "control_plane", Status: "Ready", Zone: "az-1", KubeletVersion: "v1.35.0", WorkloadHost: true},
		{NodeID: "worker-1", Name: "worker-1", Role: "worker", Status: "Ready", Zone: "az-2", KubeletVersion: "v1.35.0"},
		{NodeID: "worker-2", Name: "worker-2", Role: "worker", Status: "Ready", Zone: "az-3", KubeletVersion: "v1.35.0"},
	}, "v1.36.0")
	if plan.Status != "ready" || len(plan.Steps) != 3 || plan.Steps[0].Name != "worker-1" || plan.Steps[2].Name != "cp-1" {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(plan.Warnings[0], "fused control-plane") {
		t.Fatalf("warnings = %v", plan.Warnings)
	}
}

func TestBuildNodeUpgradePlanBlocksNotReadyAndReportsInSync(t *testing.T) {
	blocked := buildNodeUpgradePlan([]nodeUpgradeInput{{Name: "worker-1", Role: "worker", Status: "NotReady", KubeletVersion: "v1.35.0"}}, "v1.36.0")
	if blocked.Status != "blocked" || blocked.Checks[0].Status != "blocked" {
		t.Fatalf("blocked = %+v", blocked)
	}
	synced := buildNodeUpgradePlan([]nodeUpgradeInput{{Name: "worker-1", Role: "worker", Status: "Ready", KubeletVersion: "v1.36.0"}}, "v1.36.0")
	if synced.Status != "in-sync" || len(synced.Steps) != 0 {
		t.Fatalf("synced = %+v", synced)
	}
}

func TestNodeUpgradePlanHandler(t *testing.T) {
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
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/nodes/upgrade-plan?targetVersion=v1.36.0", nil))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.GetNodeUpgradePlan(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"name":"worker-1"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
