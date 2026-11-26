package provider

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func storageDeletePVC(pvcName, pvName string, reclaim corev1.PersistentVolumeReclaimPolicy) (*corev1.PersistentVolumeClaim, *corev1.PersistentVolume) {
	class := "hnb-topolvm"
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: "default", UID: "pvc-uid"}, Spec: corev1.PersistentVolumeClaimSpec{
		StorageClassName: &class, VolumeName: pvName, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")}},
	}}
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: pvName, UID: "pv-uid"}, Spec: corev1.PersistentVolumeSpec{
		PersistentVolumeReclaimPolicy: reclaim, Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")},
	}}
	return claim, pv
}

func TestDeleteVolumeSnapshotChecksOwnershipAndUID(t *testing.T) {
	ctx := context.Background()
	managed, class := snapshotFixture(true, "10Gi")
	dyn := snapshotDynamic(managed, class)
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "daily", "expectedUID": "other"}}
	if _, err := deleteVolumeSnapshot(ctx, nil, dyn, input); err == nil {
		t.Fatal("snapshot UID mismatch was allowed")
	}
	input.Parameters["expectedUID"] = "snap-uid"
	if _, err := deleteVolumeSnapshot(ctx, nil, dyn, input); err != nil {
		t.Fatal(err)
	}
	input.Parameters["name"] = "missing"
	if outputs, err := deleteVolumeSnapshot(ctx, nil, dyn, input); err != nil || outputs["action"] != "snapshot.already-deleted" {
		t.Fatalf("outputs=%+v err=%v", outputs, err)
	}
}

func TestDeletePVCWithRetentionChecksDependenciesAndPVPolicy(t *testing.T) {
	ctx := context.Background()
	claim, pv := storageDeletePVC("data", "pv-data", corev1.PersistentVolumeReclaimRetain)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "default"}, Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}}}}}}
	client := fake.NewSimpleClientset(claim, pv, pod)
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "data", "expectedUID": "pvc-uid", "mode": "retain"}}
	if _, err := deletePVCWithRetention(ctx, client, input); err == nil {
		t.Fatal("PVC with Pod dependency was deleted")
	}
	if _, err := client.CoreV1().Pods("default").UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := client.CoreV1().Pods("default").Delete(ctx, "app", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	outputs, err := deletePVCWithRetention(ctx, client, input)
	if err != nil || outputs["action"] != "pvc.deleted-retained" {
		t.Fatalf("outputs=%+v err=%v", outputs, err)
	}
	if _, err := client.CoreV1().PersistentVolumes().Get(ctx, "pv-data", metav1.GetOptions{}); err != nil {
		t.Fatal("Retain PV was deleted")
	}

	claim2, pv2 := storageDeletePVC("cache", "pv-cache", corev1.PersistentVolumeReclaimDelete)
	client = fake.NewSimpleClientset(claim2, pv2)
	input = LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "cache", "expectedUID": "pvc-uid", "mode": "delete"}}
	if _, err := deletePVCWithRetention(ctx, client, input); err == nil {
		t.Fatal("destructive deletion without authorization was allowed")
	}
	input.Parameters["dataCleanupAuthorized"] = "true"
	if _, err := deletePVCWithRetention(ctx, client, input); err != nil {
		t.Fatal(err)
	}
}

func TestDeletePVCRejectsRetainPVWithoutSanitizeWorkflow(t *testing.T) {
	ctx := context.Background()
	claim, pv := storageDeletePVC("data", "pv-data", corev1.PersistentVolumeReclaimRetain)
	client := fake.NewSimpleClientset(claim, pv)
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "data", "expectedUID": "pvc-uid", "mode": "delete", "dataCleanupAuthorized": "true"}}
	if _, err := deletePVCWithRetention(ctx, client, input); err == nil {
		t.Fatal("Retain PV destructive delete bypassed sanitize workflow")
	}
	_ = appsv1.SchemeGroupVersion
}
