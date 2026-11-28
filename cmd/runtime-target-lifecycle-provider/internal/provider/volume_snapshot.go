package provider

import (
	"context"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const storageManagedBy = "hnb-storage"

var (
	snapshotReadyTimeout   = 2 * time.Minute
	volumeSnapshotGVR      = schema.GroupVersionResource{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots"}
	volumeSnapshotClassGVR = schema.GroupVersionResource{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotclasses"}
)

func (m *KubernetesManager) manageVolumeSnapshot(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	typed, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	restConfig, err := clientcmd.RESTConfigFromKubeConfig([]byte(execution.Inputs["_resolvedSecretContent"].(string)))
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "invalid kubeconfig: %v", err)
	}
	dyn, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "create snapshot client: %v", err)
	}
	switch input.Action {
	case "snapshot-create":
		return createVolumeSnapshot(ctx, typed, dyn, input)
	case "snapshot-restore":
		return restoreVolumeSnapshot(ctx, typed, dyn, input)
	case "pvc-clone":
		return clonePersistentVolumeClaim(ctx, typed, input)
	default:
		return nil, invalid("unsupported storage action %q", input.Action)
	}
}

func createVolumeSnapshot(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	sourcePVC, _ := input.Parameters["sourcePVC"].(string)
	className, _ := input.Parameters["snapshotClassName"].(string)
	pvcUID, _ := input.Parameters["expectedPVCUID"].(string)
	if namespace == "" || name == "" || sourcePVC == "" || className == "" || pvcUID == "" {
		return nil, invalid("namespace, name, sourcePVC, snapshotClassName, and expectedPVCUID are required")
	}
	claim, err := typed.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, sourcePVC, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get source PVC", err)
	}
	if string(claim.UID) != pvcUID {
		return nil, fail(409, ErrorResourceConflict, false, "source PVC UID does not match expected UID")
	}
	if claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName == "" {
		return nil, fail(409, ErrorResourceConflict, false, "source PVC has no StorageClass")
	}
	class, err := typed.StorageV1().StorageClasses().Get(ctx, *claim.Spec.StorageClassName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get source StorageClass", err)
	}
	snapshotClass, err := dyn.Resource(volumeSnapshotClassGVR).Get(ctx, className, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get VolumeSnapshotClass", err)
	}
	if driver, _, _ := unstructured.NestedString(snapshotClass.Object, "driver"); driver != class.Provisioner {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshotClass driver does not match PVC provisioner")
	}
	existing, err := snapshotByName(ctx, dyn, namespace, name)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		obj := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot",
			"metadata": map[string]any{"name": name, "namespace": namespace, "labels": map[string]any{"hnb.io/managed-by": storageManagedBy}},
			"spec":     map[string]any{"volumeSnapshotClassName": className, "source": map[string]any{"persistentVolumeClaimName": sourcePVC}},
		}}
		existing, err = dyn.Resource(volumeSnapshotGVR).Namespace(namespace).Create(ctx, obj, metav1.CreateOptions{})
		if err != nil {
			return nil, targetError("create VolumeSnapshot", err)
		}
	} else if existing.GetLabels()["hnb.io/managed-by"] != storageManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot is not owned by the storage provider")
	}
	ready, reason, restoreSize := snapshotStatus(existing)
	if !ready {
		if snapshotReadyTimeout <= 0 {
			return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot %q is not ReadyToUse: %s", name, reason)
		}
		ready, reason, restoreSize, err = waitForSnapshotReady(ctx, dyn, namespace, name)
		if err != nil {
			return nil, err
		}
	}
	return map[string]string{
		"action": "snapshot.created", "namespace": namespace, "name": name, "uid": string(existing.GetUID()),
		"namespace/sourcePVC": sourcePVC, "snapshotClassName": className, "readyToUse": boolString(ready),
		"readyReason": reason, "restoreSize": restoreSize,
	}, nil
}

func restoreVolumeSnapshot(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	snapshotName, _ := input.Parameters["snapshotName"].(string)
	name, _ := input.Parameters["name"].(string)
	className, _ := input.Parameters["storageClassName"].(string)
	expectedUID, _ := input.Parameters["expectedSnapshotUID"].(string)
	if namespace == "" || snapshotName == "" || name == "" || className == "" || expectedUID == "" {
		return nil, invalid("namespace, snapshotName, name, storageClassName, and expectedSnapshotUID are required")
	}
	snapshot, err := snapshotByName(ctx, dyn, namespace, snapshotName)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, fail(404, ErrorResourceConflict, false, "VolumeSnapshot %q was not found", snapshotName)
	}
	if string(snapshot.GetUID()) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot UID does not match expected UID")
	}
	ready, reason, restoreSize := snapshotStatus(snapshot)
	if !ready {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot is not ReadyToUse: %s", reason)
	}
	if _, err := typed.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
		return nil, fail(409, ErrorResourceConflict, false, "target PVC %q already exists", name)
	}
	if _, err := typed.StorageV1().StorageClasses().Get(ctx, className, metav1.GetOptions{}); err != nil {
		return nil, targetError("get restore StorageClass", err)
	}
	requested := quantityParameter(input, "size", restoreSize, "1Gi")
	claim := pvcFromDataSource(namespace, name, className, requested, map[string]any{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot", "name": snapshotName,
	})
	created, err := typed.CoreV1().PersistentVolumeClaims(namespace).Create(ctx, claim, metav1.CreateOptions{})
	if err != nil {
		return nil, targetError("restore PVC", err)
	}
	return map[string]string{"action": "snapshot.restored", "namespace": namespace, "name": name, "uid": string(created.UID), "snapshotName": snapshotName, "size": requested.String()}, nil
}

func clonePersistentVolumeClaim(ctx context.Context, typed kubernetes.Interface, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	sourceName, _ := input.Parameters["sourcePVC"].(string)
	className, _ := input.Parameters["storageClassName"].(string)
	expectedUID, _ := input.Parameters["expectedPVCUID"].(string)
	if namespace == "" || name == "" || sourceName == "" || className == "" || expectedUID == "" {
		return nil, invalid("namespace, name, sourcePVC, storageClassName, and expectedPVCUID are required")
	}
	source, err := typed.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, sourceName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get clone source PVC", err)
	}
	if string(source.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "source PVC UID does not match expected UID")
	}
	if _, err := typed.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
		return nil, fail(409, ErrorResourceConflict, false, "target PVC %q already exists", name)
	}
	if _, err := typed.StorageV1().StorageClasses().Get(ctx, className, metav1.GetOptions{}); err != nil {
		return nil, targetError("get clone StorageClass", err)
	}
	sourceSize := source.Spec.Resources.Requests[corev1.ResourceStorage]
	requested := quantityParameter(input, "size", sourceSize.String(), "1Gi")
	if requested.Cmp(sourceSize) < 0 {
		return nil, fail(409, ErrorResourceConflict, false, "clone volume cannot be smaller than the source PVC")
	}
	claim := pvcFromDataSource(namespace, name, className, requested, map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim", "name": sourceName,
	})
	created, err := typed.CoreV1().PersistentVolumeClaims(namespace).Create(ctx, claim, metav1.CreateOptions{})
	if err != nil {
		return nil, targetError("clone PVC", err)
	}
	return map[string]string{"action": "pvc.cloned", "namespace": namespace, "name": name, "uid": string(created.UID), "sourcePVC": sourceName, "size": requested.String()}, nil
}

func waitForSnapshotReady(ctx context.Context, dyn dynamic.Interface, namespace, name string) (bool, string, string, error) {
	deadline := time.Now().Add(snapshotReadyTimeout)
	for {
		snapshot, err := snapshotByName(ctx, dyn, namespace, name)
		if err != nil {
			return false, "", "", err
		}
		if snapshot == nil {
			return false, "", "", fail(404, ErrorResourceConflict, false, "VolumeSnapshot %q disappeared while waiting for readiness", name)
		}
		ready, reason, restoreSize := snapshotStatus(snapshot)
		if ready {
			return true, "", restoreSize, nil
		}
		if time.Now().After(deadline) {
			return false, reason, "", fail(409, ErrorResourceConflict, false, "VolumeSnapshot %q did not become ReadyToUse within %s: %s", name, snapshotReadyTimeout, reason)
		}
		select {
		case <-ctx.Done():
			return false, reason, "", targetError("wait for VolumeSnapshot readiness", ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

func snapshotByName(ctx context.Context, dyn dynamic.Interface, namespace, name string) (*unstructured.Unstructured, error) {
	list, err := dyn.Resource(volumeSnapshotGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, targetError("list VolumeSnapshots", err)
	}
	for index := range list.Items {
		if list.Items[index].GetName() == name {
			return &list.Items[index], nil
		}
	}
	return nil, nil
}

func snapshotStatus(snapshot *unstructured.Unstructured) (bool, string, string) {
	ready, _, _ := unstructured.NestedBool(snapshot.Object, "status", "readyToUse")
	size, _, _ := unstructured.NestedString(snapshot.Object, "status", "restoreSize")
	reason := ""
	for _, raw := range nestedSlice(snapshot.Object, "status", "conditions") {
		condition, _ := raw.(map[string]any)
		if condition["type"] == "Ready" && condition["status"] == "False" {
			reason, _ = condition["reason"].(string)
		}
	}
	return ready, reason, size
}

func nestedSlice(object map[string]any, fields ...string) []any {
	value, _, _ := unstructured.NestedSlice(object, fields...)
	return value
}

func pvcFromDataSource(namespace, name, className string, size resource.Quantity, source map[string]any) *corev1.PersistentVolumeClaim {
	storageClass := className
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: map[string]string{"hnb.io/managed-by": storageManagedBy}},
		Spec: corev1.PersistentVolumeClaimSpec{
			StorageClassName: &storageClass,
			AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
			DataSource:       &corev1.TypedLocalObjectReference{APIGroup: dataSourceAPIGroup(source["apiVersion"].(string)), Kind: source["kind"].(string), Name: source["name"].(string)},
		},
	}
}

func quantityParameter(input LifecycleInput, key, fallback, defaultSize string) resource.Quantity {
	value, _ := input.Parameters[key].(string)
	if strings.TrimSpace(value) == "" {
		value = fallback
	}
	parsed, err := resource.ParseQuantity(value)
	if err != nil || parsed.Sign() <= 0 {
		return resource.MustParse(defaultSize)
	}
	return parsed
}

func dataSourceAPIGroup(apiVersion string) *string {
	if apiVersion == "v1" {
		return nil
	}
	group, _, _ := strings.Cut(apiVersion, "/")
	if group == "" || group == "v1" {
		return nil
	}
	return &group
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
