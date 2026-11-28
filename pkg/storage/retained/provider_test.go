package retained

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
)

func testInput() WorkflowInput {
	return WorkflowInput{
		SchemaVersion: "1.0.0", Workflow: "manualRelease", VolumeID: "volume-a",
		TargetID: "target-a", TargetProjectionVersion: 7,
		PersistentVolume:      resourceEvidence{Name: "pv-a", UID: "pv-uid", ResourceVersion: "10", ReclaimPolicy: "Retain", Phase: "Released"},
		PersistentVolumeClaim: resourceEvidence{Name: "data", Namespace: "app", UID: "pvc-uid", ResourceVersion: "9", DeletionObserved: true},
		ApprovalPolicy:        "explicit-operation-approval", ProviderConformanceEvidenceRef: "evidence://retained",
		IdempotencyKey: "idem-a", FencingGeneration: 3,
	}
}

func TestManualReleaseClearsClaimRefWithoutDeletingData(t *testing.T) {
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv-a", UID: types.UID("pv-uid"), ResourceVersion: "10"},
		Spec: corev1.PersistentVolumeSpec{PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain,
			ClaimRef: &corev1.ObjectReference{Name: "data", Namespace: "app"}},
		Status: corev1.PersistentVolumeStatus{Phase: corev1.VolumeReleased}}
	client := fake.NewSimpleClientset(pv)
	executor, err := NewExecutor(Config{ProviderID: "storage.retained-volume.kubernetes", TargetID: "target-a"}, client)
	if err != nil {
		t.Fatal(err)
	}
	result, err := executor.Execute(context.Background(), "step-a", "op-a", "idem-a", 3, testInput())
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "ManualReleaseRequired" || result.ManualRelease == nil || !result.ManualRelease.DataRetained {
		t.Fatalf("result = %+v", result)
	}
	updated, err := client.CoreV1().PersistentVolumes().Get(context.Background(), "pv-a", metav1.GetOptions{})
	if err != nil || updated.Spec.ClaimRef != nil {
		t.Fatalf("claimRef not cleared: %+v err=%v", updated.Spec.ClaimRef, err)
	}
}

func TestProviderFailsClosed(t *testing.T) {
	executor, err := NewExecutor(Config{ProviderID: "storage.retained-volume.kubernetes", TargetID: "target-a"}, fake.NewSimpleClientset())
	if err != nil {
		t.Fatal(err)
	}
	input := testInput()
	input.Workflow = "sanitize"
	if _, err := executor.Execute(context.Background(), "step-a", "op-a", "idem-a", 3, input); err == nil {
		t.Fatal("sanitize accepted without data-destruction evidence")
	}
	input = testInput()
	input.TargetID = "other"
	if _, err := executor.Execute(context.Background(), "step-a", "op-a", "idem-a", 3, input); err == nil {
		t.Fatal("wrong target accepted")
	}
	input = testInput()
	input.PodDependencies = []string{"app/api-0"}
	if _, err := executor.Execute(context.Background(), "step-a", "op-a", "idem-a", 3, input); err == nil {
		t.Fatal("pod dependency accepted")
	}
}

func TestExecuteHandlerReturnsContractOutputs(t *testing.T) {
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv-a", UID: types.UID("pv-uid"), ResourceVersion: "10"},
		Spec: corev1.PersistentVolumeSpec{PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain,
			ClaimRef: &corev1.ObjectReference{Name: "data", Namespace: "app"}},
		Status: corev1.PersistentVolumeStatus{Phase: corev1.VolumeReleased}}
	executor, _ := NewExecutor(Config{ProviderID: "storage.retained-volume.kubernetes", TargetID: "target-a"}, fake.NewSimpleClientset(pv))
	body := `{"schemaVersion":"2.0.0","execution":{"step_id":"step-a","operation_id":"op-a","provider_id":"storage.retained-volume.kubernetes","provider_version":"0.1.0","provider_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","provider_protocol_version":"2.0.0","inputs":{"schemaVersion":"1.0.0","workflow":"manualRelease","volumeId":"volume-a","targetId":"target-a","targetProjectionVersion":7,"persistentVolume":{"name":"pv-a","uid":"pv-uid","resourceVersion":"10","reclaimPolicy":"Retain","phase":"Released"},"persistentVolumeClaim":{"name":"data","namespace":"app","uid":"pvc-uid","resourceVersion":"9","deletionObserved":true},"podDependencies":[],"statefulSetDependencies":[],"approvalPolicy":"explicit-operation-approval","providerConformanceEvidenceRef":"evidence://retained","idempotencyKey":"idem-a","fencingGeneration":3},"idempotency_key":"idem-a","execution_attempt_id":"attempt-a","fencing_generation":"3"}}`
	req := httptest.NewRequest(http.MethodPost, "/v2/steps:execute", strings.NewReader(body))
	rec := httptest.NewRecorder()
	executor.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"succeeded"`) || !strings.Contains(rec.Body.String(), `"state":"ManualReleaseRequired"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
