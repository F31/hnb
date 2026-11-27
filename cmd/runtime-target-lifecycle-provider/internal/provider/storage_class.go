package provider

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

func (m *KubernetesManager) manageStorageClass(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	action, _ := input.Parameters["storageClassAction"].(string)
	name, _ := input.Parameters["name"].(string)
	expectedUID, _ := input.Parameters["storageClassUid"].(string)
	name, action = strings.TrimSpace(name), strings.TrimSpace(action)
	if err := validation.IsDNS1123Subdomain(name); len(err) > 0 {
		return nil, invalid("StorageClass name must be a DNS-1123 subdomain")
	}
	if action != "apply" && action != "delete" {
		return nil, invalid("storageClassAction must be apply or delete")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	existing, getErr := client.StorageV1().StorageClasses().Get(ctx, name, metav1.GetOptions{})
	if getErr != nil && !apierrors.IsNotFound(getErr) {
		return nil, targetError("get StorageClass", getErr)
	}
	if action == "delete" {
		if apierrors.IsNotFound(getErr) {
			return map[string]string{"action": "storage-class.already-deleted", "name": name}, nil
		}
		if err := verifyManagedStorageClass(existing, input.TargetID, execution.TenantID); err != nil {
			return nil, err
		}
		if expectedUID != "" && string(existing.UID) != expectedUID {
			return nil, fail(409, ErrorResourceConflict, false, "StorageClass UID does not match expected UID")
		}
		if err := client.StorageV1().StorageClasses().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return nil, targetError("delete StorageClass", err)
		}
		return map[string]string{"action": "storage-class.deleted", "name": name, "uid": string(existing.UID)}, nil
	}
	desired, err := desiredStorageClass(execution, input, name)
	if err != nil {
		return nil, err
	}
	if apierrors.IsNotFound(getErr) {
		if expectedUID != "" {
			return nil, fail(409, ErrorResourceConflict, false, "expected StorageClass UID does not exist")
		}
		created, err := client.StorageV1().StorageClasses().Create(ctx, desired, metav1.CreateOptions{})
		if err != nil {
			if apierrors.IsAlreadyExists(err) {
				return nil, fail(409, ErrorResourceConflict, false, "StorageClass already exists")
			}
			return nil, targetError("create StorageClass", err)
		}
		return storageClassOutputs("storage-class.created", created), nil
	}
	if err := verifyManagedStorageClass(existing, input.TargetID, execution.TenantID); err != nil {
		return nil, err
	}
	if expectedUID != "" && string(existing.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "StorageClass UID does not match expected UID")
	}
	if existing.Provisioner != desired.Provisioner {
		return nil, fail(409, ErrorResourceConflict, false, "StorageClass provisioner is immutable")
	}
	existing.Parameters = desired.Parameters
	existing.ReclaimPolicy = desired.ReclaimPolicy
	existing.VolumeBindingMode = desired.VolumeBindingMode
	existing.AllowVolumeExpansion = desired.AllowVolumeExpansion
	if existing.Annotations == nil {
		existing.Annotations = map[string]string{}
	}
	for key, value := range desired.Annotations {
		existing.Annotations[key] = value
	}
	updated, err := client.StorageV1().StorageClasses().Update(ctx, existing, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("update StorageClass", err)
	}
	return storageClassOutputs("storage-class.updated", updated), nil
}

func verifyManagedStorageClass(storageClass *storagev1.StorageClass, targetID, tenantID string) error {
	if storageClass.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue {
		return fail(409, ErrorResourceConflict, false, "StorageClass is not managed by this provider")
	}
	if storageClass.Annotations[kubernetesTargetAnnotation] != targetID {
		return fail(409, ErrorResourceConflict, false, "StorageClass belongs to a different target")
	}
	if tenant := storageClass.Annotations[kubernetesTenantAnnotation]; tenant != "" && tenant != tenantID {
		return fail(409, ErrorResourceConflict, false, "StorageClass belongs to a different tenant")
	}
	return nil
}

func desiredStorageClass(execution ExecutionContext, input LifecycleInput, name string) (*storagev1.StorageClass, error) {
	provisioner, _ := input.Parameters["provisioner"].(string)
	provisioner = strings.TrimSpace(provisioner)
	if provisioner == "" || len(provisioner) > 256 {
		return nil, invalid("StorageClass provisioner is required and must be <= 256 characters")
	}
	reclaimPolicy, _ := input.Parameters["reclaimPolicy"].(string)
	var reclaim corev1.PersistentVolumeReclaimPolicy
	switch strings.TrimSpace(reclaimPolicy) {
	case "", "Delete":
		reclaim = corev1.PersistentVolumeReclaimDelete
	case "Retain":
		reclaim = corev1.PersistentVolumeReclaimRetain
	default:
		return nil, invalid("reclaimPolicy must be Delete or Retain")
	}
	bindingMode, _ := input.Parameters["volumeBindingMode"].(string)
	var binding storagev1.VolumeBindingMode
	switch strings.TrimSpace(bindingMode) {
	case "", "Immediate":
		binding = storagev1.VolumeBindingImmediate
	case "WaitForFirstConsumer":
		binding = storagev1.VolumeBindingWaitForFirstConsumer
	default:
		return nil, invalid("volumeBindingMode must be Immediate or WaitForFirstConsumer")
	}
	allowExpansion := false
	if value, ok := input.Parameters["allowVolumeExpansion"].(bool); ok {
		allowExpansion = value
	}
	parameters := map[string]string{}
	if raw, ok := input.Parameters["storageClassParameters"].(map[string]any); ok {
		if len(raw) > 64 {
			return nil, invalid("storageClassParameters accepts at most 64 entries")
		}
		for key, value := range raw {
			text, ok := value.(string)
			if !ok || strings.TrimSpace(key) == "" || len(key) > 128 || len(text) > 4096 || strings.ContainsAny(text, "\x00\r\n") {
				return nil, invalid("storageClassParameters entries must be bounded strings")
			}
			parameters[key] = text
		}
	}
	return &storagev1.StorageClass{
		TypeMeta:    metav1.TypeMeta{APIVersion: "storage.k8s.io/v1", Kind: "StorageClass"},
		ObjectMeta:  metav1.ObjectMeta{Name: name, Annotations: storageClassAnnotations(execution, input)},
		Provisioner: provisioner, Parameters: parameters, ReclaimPolicy: &reclaim,
		VolumeBindingMode: &binding, AllowVolumeExpansion: &allowExpansion,
	}, nil
}

func storageClassAnnotations(execution ExecutionContext, input LifecycleInput) map[string]string {
	return map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue,
		kubernetesTenantAnnotation:    execution.TenantID,
		kubernetesTargetAnnotation:    input.TargetID,
		kubernetesOperationAnnotation: execution.OperationID,
		kubernetesIdemAnnotation:      execution.IdempotencyKey,
		kubernetesActionAnnotation:    input.Action,
	}
}

func storageClassOutputs(action string, storageClass *storagev1.StorageClass) map[string]string {
	return map[string]string{
		"action": action, "name": storageClass.Name, "uid": string(storageClass.UID),
		"resourceVersion": storageClass.ResourceVersion, "provisioner": storageClass.Provisioner,
	}
}
