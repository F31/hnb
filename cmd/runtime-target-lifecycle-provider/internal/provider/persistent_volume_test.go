package provider

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func pvInput(action, name, uid string) LifecycleInput {
	params := map[string]any{"action": action, "name": name}
	if action == "pv-create" {
		params["capacity"], params["accessMode"] = "10Gi", "ReadWriteOnce"
		params["nfsServer"], params["nfsPath"] = "nfs.example.test", "/exports/data"
		params["labels"] = map[string]any{"app": "db"}
		params["annotations"] = map[string]any{"hnb.io/alias": "database"}
	} else {
		params["expectedUID"], params["dataRetentionAcknowledged"] = uid, "true"
	}
	return LifecycleInput{TargetID: "target-a", Action: action, Parameters: params}
}

func pvExecution() ExecutionContext {
	return ExecutionContext{TenantID: "tenant-a", OperationID: "op-a", StepID: "step-a", IdempotencyKey: "idem-pv"}
}

func TestCreatePersistentVolumeValidatesAndStampsOwnership(t *testing.T) {
	client := fake.NewSimpleClientset()
	outputs, err := createPersistentVolume(context.Background(), client, pvExecution(), pvInput("pv-create", "pv-data", ""))
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "pv.created" {
		t.Fatalf("outputs = %+v", outputs)
	}
	pv, err := client.CoreV1().PersistentVolumes().Get(context.Background(), "pv-data", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Spec.Capacity.Storage().String() != "10Gi" || pv.Spec.PersistentVolumeReclaimPolicy != corev1.PersistentVolumeReclaimRetain {
		t.Fatalf("pv spec = %+v", pv.Spec)
	}
	if pv.Spec.NFS == nil || pv.Spec.NFS.Server != "nfs.example.test" || pv.Spec.NFS.Path != "/exports/data" {
		t.Fatalf("nfs source = %+v", pv.Spec.NFS)
	}
	if pv.Labels["app"] != "db" || pv.Annotations["hnb.io/alias"] != "database" {
		t.Fatalf("metadata = %+v/%+v", pv.Labels, pv.Annotations)
	}
	if pv.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue || pv.Annotations[kubernetesTargetAnnotation] != "target-a" || pv.Annotations[kubernetesTenantAnnotation] != "tenant-a" {
		t.Fatalf("ownership = %+v", pv.Annotations)
	}
	if _, err := createPersistentVolume(context.Background(), client, pvExecution(), pvInput("pv-create", "pv-data", "")); err != nil {
		t.Fatal(err)
	}
	changed := pvExecution()
	changed.IdempotencyKey = "other-idem"
	if _, err := createPersistentVolume(context.Background(), client, changed, pvInput("pv-create", "pv-data", "")); err == nil {
		t.Fatal("different idempotency key replay was accepted")
	}
	for _, mutate := range []func(*LifecycleInput){
		func(in *LifecycleInput) { in.Parameters["nfsPath"] = "../escape" },
		func(in *LifecycleInput) { in.Parameters["nfsServer"] = "bad host" },
		func(in *LifecycleInput) { in.Parameters["accessMode"] = "Invalid" },
		func(in *LifecycleInput) { in.Parameters["capacity"] = "-1Gi" },
	} {
		in := pvInput("pv-create", "pv-bad", "")
		mutate(&in)
		if _, err := createPersistentVolume(context.Background(), client, pvExecution(), in); err == nil {
			t.Fatal("invalid PV input was accepted")
		}
	}
}

func TestDeletePersistentVolumeRejectsBoundAndUnmanaged(t *testing.T) {
	client := fake.NewSimpleClientset()
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv-data", UID: "pv-uid", Annotations: map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue, kubernetesTargetAnnotation: "target-a",
	}}}
	if _, err := client.CoreV1().PersistentVolumes().Create(context.Background(), pv, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := deletePersistentVolume(context.Background(), client, pvExecution(), pvInput("pv-delete", "pv-data", "pv-uid")); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CoreV1().PersistentVolumes().Get(context.Background(), "pv-data", metav1.GetOptions{}); err == nil {
		t.Fatal("PV was not deleted")
	}

	bound := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv-bound", UID: "pv-uid-2", Annotations: map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue, kubernetesTargetAnnotation: "target-a",
	}}, Spec: corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Name: "data", Namespace: "default"}}}
	if _, err := client.CoreV1().PersistentVolumes().Create(context.Background(), bound, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := deletePersistentVolume(context.Background(), client, pvExecution(), pvInput("pv-delete", "pv-bound", "pv-uid-2")); err == nil || !strings.Contains(err.Error(), "retained-volume") {
		t.Fatalf("bound PV deletion error = %v", err)
	}

	unmanaged := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv-foreign", UID: "pv-uid-3"}}
	if _, err := client.CoreV1().PersistentVolumes().Create(context.Background(), unmanaged, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := deletePersistentVolume(context.Background(), client, pvExecution(), pvInput("pv-delete", "pv-foreign", "pv-uid-3")); err == nil {
		t.Fatal("unmanaged PV deletion was allowed")
	}
}
