package provider

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func snapshotFixture(ready bool, restoreSize string) (*unstructured.Unstructured, *unstructured.Unstructured) {
	snapshot := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot",
		"metadata": map[string]any{"name": "daily", "namespace": "default", "uid": "snap-uid", "labels": map[string]any{"hnb.io/managed-by": storageManagedBy}},
		"status":   map[string]any{"readyToUse": ready, "restoreSize": restoreSize, "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
	}}
	class := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshotClass",
		"metadata": map[string]any{"name": "csi-snap"}, "driver": "topolvm.io",
	}}
	return snapshot, class
}

func snapshotDynamic(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	for _, kind := range []string{"VolumeSnapshot", "VolumeSnapshotClass"} {
		gvk := schema.GroupVersionKind{Group: "snapshot.storage.k8s.io", Version: "v1", Kind: kind}
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(kind+"List"), &unstructured.UnstructuredList{})
	}
	listKinds := map[schema.GroupVersionResource]string{
		volumeSnapshotGVR: "VolumeSnapshotList", volumeSnapshotClassGVR: "VolumeSnapshotClassList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, objects...)
}

func snapshotTyped(uid string, size string) kubernetes.Interface {
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "hnb-topolvm", UID: "sc-uid"}, Provisioner: "topolvm.io"}
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "default", UID: "uid-1"}, Spec: corev1.PersistentVolumeClaimSpec{
		StorageClassName: &class.Name, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(size)}},
	}}
	return fake.NewSimpleClientset(class, claim)
}

func TestCreateVolumeSnapshotAndRestore(t *testing.T) {
	ctx := context.Background()
	_, class := snapshotFixture(true, "20Gi")
	dyn := snapshotDynamic(class)
	dyn.PrependReactor("create", "volumesnapshots", func(action k8stesting.Action) (bool, runtime.Object, error) {
		obj := action.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		obj.Object["status"] = map[string]any{"readyToUse": true, "restoreSize": "20Gi", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}
		return false, nil, nil
	})
	typed := snapshotTyped("uid-1", "10Gi")
	if _, err := createVolumeSnapshot(ctx, typed, dyn, LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "daily", "sourcePVC": "data", "snapshotClassName": "csi-snap", "expectedPVCUID": "uid-1"}}); err != nil {
		t.Fatal(err)
	}
	created, err := snapshotByName(ctx, dyn, "default", "daily")
	if err != nil || created == nil {
		t.Fatalf("snapshot = %v err=%v", created, err)
	}
	// Replace the newly created object's status with a ready snapshot for restore.
	created.Object["status"] = map[string]any{"readyToUse": true, "restoreSize": "20Gi", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}
	created.SetUID("snap-uid")
	if _, err := dyn.Resource(volumeSnapshotGVR).Namespace("default").Update(ctx, created, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	outputs, err := restoreVolumeSnapshot(ctx, typed, dyn, LifecycleInput{Parameters: map[string]any{"namespace": "default", "snapshotName": "daily", "name": "restored", "storageClassName": "hnb-topolvm", "expectedSnapshotUID": "snap-uid", "size": "20Gi"}})
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "snapshot.restored" {
		t.Fatalf("outputs = %+v", outputs)
	}
	claim, err := typed.CoreV1().PersistentVolumeClaims("default").Get(ctx, "restored", metav1.GetOptions{})
	if err != nil || claim.Spec.DataSource == nil || claim.Spec.DataSource.Name != "daily" {
		t.Fatalf("restored PVC = %+v err=%v", claim, err)
	}
}

func TestRestoreRequiresReadySnapshotAndUID(t *testing.T) {
	ctx := context.Background()
	snapshot, class := snapshotFixture(false, "20Gi")
	dyn := snapshotDynamic(snapshot, class)
	typed := snapshotTyped("uid-1", "10Gi")
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "snapshotName": "daily", "name": "restored", "storageClassName": "hnb-topolvm", "expectedSnapshotUID": "snap-uid"}}
	if _, err := restoreVolumeSnapshot(ctx, typed, dyn, input); err == nil {
		t.Fatal("unready snapshot restore was allowed")
	}
	input.Parameters["expectedSnapshotUID"] = "other"
	if _, err := restoreVolumeSnapshot(ctx, typed, dyn, input); err == nil {
		t.Fatal("snapshot UID mismatch was allowed")
	}
}

func TestClonePersistentVolumeClaimDoesNotShrink(t *testing.T) {
	ctx := context.Background()
	typed := snapshotTyped("uid-1", "10Gi")
	input := LifecycleInput{Parameters: map[string]any{"namespace": "default", "name": "clone", "sourcePVC": "data", "storageClassName": "hnb-topolvm", "expectedPVCUID": "uid-1", "size": "5Gi"}}
	if _, err := clonePersistentVolumeClaim(ctx, typed, input); err == nil {
		t.Fatal("shrunken clone was allowed")
	}
	input.Parameters["size"] = "10Gi"
	outputs, err := clonePersistentVolumeClaim(ctx, typed, input)
	if err != nil || outputs["action"] != "pvc.cloned" {
		t.Fatalf("outputs=%+v err=%v", outputs, err)
	}
	claim, err := typed.CoreV1().PersistentVolumeClaims("default").Get(ctx, "clone", metav1.GetOptions{})
	if err != nil || claim.Spec.DataSource == nil || claim.Spec.DataSource.Kind != "PersistentVolumeClaim" {
		t.Fatalf("cloned PVC = %+v err=%v", claim, err)
	}
}

func TestSnapshotReadyWaitAndTimeout(t *testing.T) {
	ctx := context.Background()
	ready, class := snapshotFixture(true, "20Gi")
	dyn := snapshotDynamic(ready, class)
	if ok, reason, _, err := waitForSnapshotReady(ctx, dyn, "default", "daily"); err != nil || !ok || reason != "" {
		t.Fatalf("ready wait = %v %q %v", ok, reason, err)
	}

	pending, class := snapshotFixture(false, "20Gi")
	dyn = snapshotDynamic(pending, class)
	oldTimeout := snapshotReadyTimeout
	snapshotReadyTimeout = 50 * time.Millisecond
	defer func() { snapshotReadyTimeout = oldTimeout }()
	if ok, _, _, err := waitForSnapshotReady(ctx, dyn, "default", "daily"); err == nil || ok {
		t.Fatalf("pending wait = %v err=%v", ok, err)
	}
}
