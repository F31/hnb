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

func TestManageStorageClassCreateUpdateDelete(t *testing.T) {
	client := fake.NewSimpleClientset()
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{TenantID: "tenant-a", OperationID: "op-a", StepID: "step-a", IdempotencyKey: "idem-a", Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{
		"storageClassAction": "apply", "name": "hnb-fast", "provisioner": "topolvm.io",
		"reclaimPolicy": "Retain", "volumeBindingMode": "WaitForFirstConsumer", "allowVolumeExpansion": true,
		"storageClassParameters": map[string]any{"fsType": "xfs"},
	}}
	outputs, err := manager.manageStorageClass(context.Background(), execution, input)
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "storage-class.created" {
		t.Fatalf("outputs = %+v", outputs)
	}
	class, err := client.StorageV1().StorageClasses().Get(context.Background(), "hnb-fast", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if class.ReclaimPolicy == nil || *class.ReclaimPolicy != corev1.PersistentVolumeReclaimRetain || class.VolumeBindingMode == nil || *class.VolumeBindingMode != storagev1.VolumeBindingWaitForFirstConsumer || !*class.AllowVolumeExpansion {
		t.Fatalf("class = %+v", class)
	}
	if class.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue || class.Annotations[kubernetesTargetAnnotation] != "target-a" || class.Parameters["fsType"] != "xfs" {
		t.Fatalf("annotations/parameters = %+v %+v", class.Annotations, class.Parameters)
	}

	input.Parameters["allowVolumeExpansion"] = false
	input.Parameters["storageClassParameters"] = map[string]any{"fsType": "ext4"}
	outputs, err = manager.manageStorageClass(context.Background(), execution, input)
	if err != nil || outputs["action"] != "storage-class.updated" {
		t.Fatalf("update outputs=%+v err=%v", outputs, err)
	}
	class, _ = client.StorageV1().StorageClasses().Get(context.Background(), "hnb-fast", metav1.GetOptions{})
	if class.Parameters["fsType"] != "ext4" || *class.AllowVolumeExpansion {
		t.Fatalf("updated class = %+v", class)
	}

	input.Parameters = map[string]any{"storageClassAction": "delete", "name": "hnb-fast", "storageClassUid": string(class.UID)}
	if _, err := manager.manageStorageClass(context.Background(), execution, input); err != nil {
		t.Fatal(err)
	}
	if _, err := client.StorageV1().StorageClasses().Get(context.Background(), "hnb-fast", metav1.GetOptions{}); err == nil {
		t.Fatal("StorageClass was not deleted")
	}
}

func TestManageStorageClassRejectsUnmanagedAndUIDMismatch(t *testing.T) {
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "user-class", UID: "user-uid"}}
	client := fake.NewSimpleClientset(class)
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{
		"storageClassAction": "delete", "name": "user-class", "storageClassUid": "user-uid",
	}}
	if _, err := manager.manageStorageClass(context.Background(), execution, input); err == nil {
		t.Fatal("unmanaged StorageClass was deleted")
	}
	input.Parameters = map[string]any{"storageClassAction": "apply", "name": "hnb-fast", "provisioner": "topolvm.io"}
	managed := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "hnb-fast", UID: "uid-a", Annotations: map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue, kubernetesTargetAnnotation: "target-a",
	}}}
	client = fake.NewSimpleClientset(managed)
	manager = NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	input.Parameters["storageClassUid"] = "other-uid"
	if _, err := manager.manageStorageClass(context.Background(), execution, input); err == nil {
		t.Fatal("StorageClass UID mismatch was accepted")
	}
}
