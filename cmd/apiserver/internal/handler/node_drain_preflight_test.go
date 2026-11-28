package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/pkg/tunnel"
)

func TestBuildDrainPreflightFindsBlockers(t *testing.T) {
	pods := []kubePod{
		podFixture("api-0", "default", map[string]string{"app": "api"}, "StatefulSet", nil),
		podFixture("bare", "default", nil, "", nil),
		podFixture("cache-0", "default", map[string]string{"app": "cache"}, "StatefulSet", []string{"emptyDir"}),
	}
	pdbs := []kubePDB{pdbFixture("api-pdb", "default", map[string]string{"app": "api"}, 0)}
	plan := buildDrainPreflight("node-a", pods, pdbs)
	if plan.Status != "blocked" || len(plan.Blockers) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Blockers[0].Reason != "PodDisruptionBudget api-pdb allows no disruption" || plan.Blockers[1].Reason != "pod has no controller" || plan.Blockers[2].Reason != "pod uses emptyDir or hostPath storage" {
		t.Fatalf("blockers = %+v", plan.Blockers)
	}
}

func TestNodeDrainPreflightHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a", "node-1").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("node-a"))
	handler := NewNodeDrainPreflightHandler(db, nil)
	handler.proxy = func(_ string, req *tunnel.RequestPayload) (*tunnel.ResponsePayload, error) {
		if req.Path == "api/v1/pods" {
			body, _ := json.Marshal(map[string]any{"items": []any{podFixture("api-0", "default", map[string]string{"app": "api"}, "StatefulSet", nil)}})
			return &tunnel.ResponsePayload{StatusCode: 200, Body: body}, nil
		}
		body, _ := json.Marshal(map[string]any{"items": []any{pdbFixture("api-pdb", "default", map[string]string{"app": "api"}, 1)}})
		return &tunnel.ResponsePayload{StatusCode: 200, Body: body}, nil
	}
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/nodes/node-1/drain-preflight", nil))
	req.SetPathValue("id", "cluster-a")
	req.SetPathValue("nodeId", "node-1")
	rec := httptest.NewRecorder()
	handler.DrainPreflight(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"evictable":1`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func podFixture(name, namespace string, labels map[string]string, ownerKind string, volumes []string) kubePod {
	var pod kubePod
	pod.Metadata.Name, pod.Metadata.Namespace, pod.Metadata.Labels = name, namespace, labels
	if ownerKind != "" {
		pod.Metadata.OwnerReferences = []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		}{{Kind: ownerKind, Name: name}}
	}
	for _, volume := range volumes {
		var value any
		pod.Spec.Volumes = append(pod.Spec.Volumes, struct {
			Name     string `json:"name"`
			EmptyDir *any   `json:"emptyDir,omitempty"`
			HostPath *any   `json:"hostPath,omitempty"`
		}{Name: volume, EmptyDir: &value})
	}
	return pod
}

func pdbFixture(name, namespace string, labels map[string]string, disruptions int) kubePDB {
	var pdb kubePDB
	pdb.Metadata.Name, pdb.Metadata.Namespace = name, namespace
	pdb.Spec.Selector = &struct {
		MatchLabels      map[string]string `json:"matchLabels"`
		MatchExpressions []struct {
			Key      string   `json:"key"`
			Operator string   `json:"operator"`
			Values   []string `json:"values"`
		} `json:"matchExpressions"`
	}{MatchLabels: labels}
	pdb.Status.DisruptionsAllowed = disruptions
	return pdb
}

func contains(value, needle string) bool {
	return len(value) >= len(needle) && (value == needle || len(needle) == 0 || indexOf(value, needle) >= 0)
}
func indexOf(value, needle string) int {
	for i := 0; i+len(needle) <= len(value); i++ {
		if value[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
