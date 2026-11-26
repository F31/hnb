package provider

import (
	"context"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

func (m *KubernetesManager) manageStorageDelete(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	typed, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	switch input.Action {
	case "snapshot-delete":
		dyn, err := m.dynamicClient(execution)
		if err != nil {
			return nil, err
		}
		return deleteVolumeSnapshot(ctx, typed, dyn, input)
	case "pvc-delete":
		return deletePVCWithRetention(ctx, typed, input)
	default:
		return nil, invalid("unsupported storage delete action %q", input.Action)
	}
}

func deleteVolumeSnapshot(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	if namespace == "" || name == "" || expectedUID == "" {
		return nil, invalid("snapshot namespace, name, and expectedUID are required")
	}
	_ = typed
	if dyn == nil {
		return nil, invalid("snapshot client is unavailable")
	}
	snapshot, err := snapshotByName(ctx, dyn, namespace, name)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return map[string]string{"action": "snapshot.already-deleted", "namespace": namespace, "name": name, "uid": expectedUID}, nil
	}
	if string(snapshot.GetUID()) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot UID does not match expected UID")
	}
	if snapshot.GetLabels()["hnb.io/managed-by"] != storageManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "VolumeSnapshot is not owned by the storage provider")
	}
	if err := dyn.Resource(volumeSnapshotGVR).Namespace(namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("delete VolumeSnapshot", err)
	}
	return map[string]string{"action": "snapshot.deleted", "namespace": namespace, "name": name, "uid": expectedUID}, nil
}

func deletePVCWithRetention(ctx context.Context, typed kubernetes.Interface, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	mode, _ := input.Parameters["mode"].(string)
	authorized, _ := input.Parameters["dataCleanupAuthorized"].(string)
	if namespace == "" || name == "" || expectedUID == "" || (mode != "retain" && mode != "delete") {
		return nil, invalid("PVC namespace, name, expectedUID, and mode retain|delete are required")
	}
	claim, err := typed.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return map[string]string{"action": "pvc.already-deleted", "namespace": namespace, "name": name, "uid": expectedUID}, nil
		}
		return nil, targetError("get PVC", err)
	}
	if string(claim.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "PVC UID does not match expected UID")
	}
	if claim.Spec.VolumeName != "" {
		pv, err := typed.CoreV1().PersistentVolumes().Get(ctx, claim.Spec.VolumeName, metav1.GetOptions{})
		if err != nil {
			return nil, targetError("get bound PV", err)
		}
		if pv.Spec.PersistentVolumeReclaimPolicy != corev1.PersistentVolumeReclaimRetain && mode == "retain" {
			return nil, fail(409, ErrorResourceConflict, false, "bound PV reclaim policy is Delete; retain mode is unavailable")
		}
		if pv.Spec.PersistentVolumeReclaimPolicy == corev1.PersistentVolumeReclaimRetain && mode == "delete" {
			return nil, fail(409, ErrorResourceConflict, false, "bound PV uses Retain; use retained-volume sanitize workflow for data cleanup")
		}
	}
	if mode == "delete" && authorized != "true" {
		return nil, fail(409, ErrorResourceConflict, false, "explicit dataCleanupAuthorized=true is required for destructive PVC deletion")
	}
	dependencies, err := pvcDependencies(ctx, typed, namespace, name)
	if err != nil {
		return nil, err
	}
	if len(dependencies) > 0 {
		return nil, fail(409, ErrorResourceConflict, false, "PVC is still referenced by %s", strings.Join(dependencies, ", "))
	}
	if err := typed.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("delete PVC", err)
	}
	action := "pvc.deleted"
	if mode == "retain" {
		action = "pvc.deleted-retained"
	}
	return map[string]string{"action": action, "namespace": namespace, "name": name, "uid": expectedUID, "volumeName": claim.Spec.VolumeName, "reclaimMode": mode}, nil
}

func pvcDependencies(ctx context.Context, client kubernetes.Interface, namespace, claimName string) ([]string, error) {
	pods, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, targetError("list Pod dependencies", err)
	}
	dependencies := []string{}
	for _, pod := range pods.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil && volume.PersistentVolumeClaim.ClaimName == claimName {
				dependencies = append(dependencies, "Pod "+pod.Name)
				break
			}
		}
	}
	statefulSets, err := client.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, targetError("list StatefulSet dependencies", err)
	}
	for _, statefulSet := range statefulSets.Items {
		for _, claim := range statefulSetClaimNames(&statefulSet) {
			if claim == claimName {
				dependencies = append(dependencies, "StatefulSet "+statefulSet.Name)
				break
			}
		}
	}
	return dependencies, nil
}

func statefulSetClaimNames(statefulSet *appsv1.StatefulSet) []string {
	claims := []string{}
	for _, volume := range statefulSet.Spec.Template.Spec.Volumes {
		if volume.PersistentVolumeClaim != nil {
			claims = append(claims, volume.PersistentVolumeClaim.ClaimName)
		}
	}
	for _, claim := range statefulSet.Spec.VolumeClaimTemplates {
		claims = append(claims, claim.Name)
	}
	return claims
}
