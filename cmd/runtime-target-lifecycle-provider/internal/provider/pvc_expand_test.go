package provider

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

func pvcExpansionFixture(allow bool, size string, uid string) (kubernetes.Interface, *corev1.PersistentVolumeClaim) {
	scName := "hnb-topolvm"
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "default", UID: "uid-1"}, Spec: corev1.PersistentVolumeClaimSpec{
		StorageClassName: &scName, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(size)}},
	}}
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: scName, UID: "sc-uid"}, AllowVolumeExpansion: &allow}
	return fake.NewSimpleClientset(claim, class), claim
}

func TestExpandPVC(t *testing.T) {
	client, _ := pvcExpansionFixture(true, "10Gi", "uid-1")
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "data", "expectedUID": "uid-1", "requestedSize": "20Gi"}}
	outputs, err := manager.expandPVC(context.Background(), execution, input)
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "pvc.expanded" || outputs["previousSize"] != "10Gi" || outputs["size"] != "20Gi" {
		t.Fatalf("outputs = %+v", outputs)
	}
	claim, err := client.CoreV1().PersistentVolumeClaims("default").Get(context.Background(), "data", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	request := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	if request.String() != "20Gi" {
		t.Fatalf("request = %s", request.String())
	}
	input.Parameters["requestedSize"] = "20Gi"
	outputs, err = manager.expandPVC(context.Background(), execution, input)
	if err != nil || outputs["action"] != "pvc.already-expanded" {
		t.Fatalf("idempotent expansion = %+v err=%v", outputs, err)
	}
	input.Parameters["requestedSize"] = "5Gi"
	if _, err := manager.expandPVC(context.Background(), execution, input); err == nil {
		t.Fatal("PVC shrink was allowed")
	}
	input.Parameters["expectedUID"] = "other"
	if _, err := manager.expandPVC(context.Background(), execution, input); err == nil {
		t.Fatal("PVC UID mismatch was allowed")
	}
}

func TestExpandPVCRequiresExpansionCapableStorageClass(t *testing.T) {
	client, _ := pvcExpansionFixture(false, "10Gi", "uid-1")
	profile := mustProfile(t, "runtime-target.lifecycle.kubernetes")
	manager := NewKubernetesManagerWithClient(profile, func([]byte) (kubernetes.Interface, error) { return client, nil })
	execution := ExecutionContext{Inputs: map[string]any{"_resolvedSecretContent": "dummy"}}
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "data", "expectedUID": "uid-1", "requestedSize": "20Gi"}}
	if _, err := manager.expandPVC(context.Background(), execution, input); err == nil {
		t.Fatal("non-expandable StorageClass was allowed")
	}
}
