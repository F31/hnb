package provider

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (m *KubernetesManager) expandPVC(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	requestedSize, _ := input.Parameters["requestedSize"].(string)
	if strings.TrimSpace(namespace) == "" || strings.TrimSpace(name) == "" || strings.TrimSpace(expectedUID) == "" {
		return nil, invalid("PVC namespace, name, and expectedUID are required")
	}
	requested, err := resource.ParseQuantity(strings.TrimSpace(requestedSize))
	if err != nil || requested.Sign() <= 0 {
		return nil, invalid("requestedSize must be a positive Kubernetes quantity")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	claim, err := client.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get PVC", err)
	}
	if string(claim.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "PVC UID does not match expected UID")
	}
	if claim.Spec.StorageClassName == nil || strings.TrimSpace(*claim.Spec.StorageClassName) == "" {
		return nil, fail(409, ErrorResourceConflict, false, "PVC has no StorageClass")
	}
	storageClass, err := client.StorageV1().StorageClasses().Get(ctx, *claim.Spec.StorageClassName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get PVC StorageClass", err)
	}
	if expectedClassUID, _ := input.Parameters["storageClassUID"].(string); strings.TrimSpace(expectedClassUID) != "" && string(storageClass.UID) != expectedClassUID {
		return nil, fail(409, ErrorResourceConflict, false, "PVC StorageClass UID does not match expected UID")
	}
	if storageClass.AllowVolumeExpansion == nil || !*storageClass.AllowVolumeExpansion {
		return nil, fail(409, ErrorResourceConflict, false, "StorageClass %q does not allow volume expansion", storageClass.Name)
	}
	current, ok := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	if !ok {
		return nil, fail(409, ErrorResourceConflict, false, "PVC has no storage request")
	}
	switch requested.Cmp(current) {
	case -1:
		return nil, fail(409, ErrorResourceConflict, false, "PVC shrink is not supported")
	case 0:
		return map[string]string{"action": "pvc.already-expanded", "uid": expectedUID, "size": requested.String(), "previousSize": current.String()}, nil
	}
	claim.Spec.Resources.Requests[corev1.ResourceStorage] = requested
	updated, err := client.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, claim, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("update PVC", err)
	}
	return map[string]string{
		"action": "pvc.expanded", "namespace": namespace, "name": name, "uid": string(updated.UID),
		"storageClassUid": string(storageClass.UID), "previousSize": current.String(), "size": requested.String(),
	}, nil
}
