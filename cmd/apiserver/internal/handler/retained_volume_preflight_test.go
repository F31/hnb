package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func readyRetainedVolumeInput() retainedVolumePreflightInput {
	return retainedVolumePreflightInput{
		VolumeID: "vol-1", WorkflowProviderRef: "provider/manual-release",
		PersistentVolume:      retainedVolumeResource{Name: "pv-1", UID: "pv-uid", ResourceVersion: "10", ReclaimPolicy: "Retain", Phase: "Released"},
		PersistentVolumeClaim: retainedVolumeResource{Name: "data", Namespace: "app", UID: "pvc-uid", ResourceVersion: "9", DeletionObserved: true},
	}
}

func TestRetainedVolumePreflightReadyRequiresObservationEvidence(t *testing.T) {
	plan := buildRetainedVolumePreflight(readyRetainedVolumeInput())
	if plan.Status != "ready" || !plan.ManualReleaseRequired || !plan.DataRetained || len(plan.Steps) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	input := readyRetainedVolumeInput()
	input.PersistentVolumeClaim.DeletionObserved = false
	input.PodDependencies = []string{"default/api-0"}
	blocked := buildRetainedVolumePreflight(input)
	if blocked.Status != "blocked" || len(blocked.Steps) != 0 {
		t.Fatalf("blocked = %+v", blocked)
	}
	for _, check := range blocked.Checks {
		if check.ID == "no-pod-dependencies" && check.Status != "blocked" {
			t.Fatalf("pod dependency not blocked: %+v", check)
		}
	}
}

func TestRetainedVolumePreflightHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	handler := NewResourceClusterHandler(db, "")
	body := `{"volumeId":"vol-1","workflowProviderRef":"provider","persistentVolume":{"name":"pv-1","uid":"u1","resourceVersion":"1","reclaimPolicy":"Retain","phase":"Released"},"persistentVolumeClaim":{"name":"data","namespace":"app","uid":"u2","resourceVersion":"2","deletionObserved":true}}`
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/volumes/retained-release-preflight", strings.NewReader(body)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.RetainedVolumePreflight(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) || !strings.Contains(rec.Body.String(), `"manualReleaseRequired":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
