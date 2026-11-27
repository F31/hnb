package provider

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

func pvcCreateClient() kubernetes.Interface {
	allow := true
	return fake.NewSimpleClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "default"}},
		&storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "hnb-fast", UID: "sc-uid"}, AllowVolumeExpansion: &allow},
	)
}

func TestCreatePVCSetsOwnershipMetadata(t *testing.T) {
	client := pvcCreateClient()
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{TenantID: "tenant-a", Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{
		"namespace": "default", "name": "data", "storageClassName": "hnb-fast", "storageClassUID": "sc-uid",
		"accessMode": "ReadWriteOnce", "requestedSize": "10Gi",
		"labels": map[string]any{"app": "db"}, "annotations": map[string]any{"hnb.io/managed-by": "spoof"},
	}}
	if _, err := manager.createPVC(context.Background(), execution, input); err == nil {
		t.Fatal("HNB annotation override was accepted")
	}
	input.Parameters["annotations"] = map[string]any{"team": "storage"}
	outputs, err := manager.createPVC(context.Background(), execution, input)
	if err != nil || outputs["action"] != "pvc.created" {
		t.Fatalf("outputs=%+v err=%v", outputs, err)
	}
	claim, err := client.CoreV1().PersistentVolumeClaims("default").Get(context.Background(), "data", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if claim.Labels["app"] != "db" || claim.Annotations["team"] != "storage" || claim.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue || claim.Annotations[kubernetesTargetAnnotation] != "target-a" {
		t.Fatalf("claim metadata = %+v %+v", claim.Labels, claim.Annotations)
	}
	request := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	if request.String() != "10Gi" || claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName != "hnb-fast" {
		t.Fatalf("claim spec = %+v", claim.Spec)
	}
}

func TestCreatePVCRejectsUIDMismatchAndUnownedExistingClaim(t *testing.T) {
	client := pvcCreateClient()
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{
		"namespace": "default", "name": "data", "storageClassName": "hnb-fast", "storageClassUID": "other",
		"accessMode": "ReadWriteOnce", "requestedSize": "10Gi",
	}}
	if _, err := manager.createPVC(context.Background(), execution, input); err == nil {
		t.Fatal("StorageClass UID mismatch was accepted")
	}
	_, _ = client.CoreV1().PersistentVolumeClaims("default").Create(context.Background(), &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "existing", Namespace: "default"}}, metav1.CreateOptions{})
	input.Parameters["name"] = "existing"
	input.Parameters["storageClassUID"] = "sc-uid"
	if _, err := manager.createPVC(context.Background(), execution, input); err == nil {
		t.Fatal("unowned existing PVC was accepted")
	}
}
