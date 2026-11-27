package provider

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

func (m *KubernetesManager) createPVC(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	className, _ := input.Parameters["storageClassName"].(string)
	classUID, _ := input.Parameters["storageClassUID"].(string)
	accessMode, _ := input.Parameters["accessMode"].(string)
	requestedSize, _ := input.Parameters["requestedSize"].(string)
	if err := validation.IsDNS1123Subdomain(name); len(err) > 0 {
		return nil, invalid("PVC name must be a DNS-1123 subdomain")
	}
	if namespace == "" || len(namespace) > 63 || className == "" || len(className) > 253 {
		return nil, invalid("PVC namespace and storageClassName are required")
	}
	requested, err := resource.ParseQuantity(strings.TrimSpace(requestedSize))
	if err != nil || requested.Sign() <= 0 {
		return nil, invalid("requestedSize must be a positive Kubernetes quantity")
	}
	mode := corev1.PersistentVolumeAccessMode(strings.TrimSpace(accessMode))
	switch mode {
	case corev1.ReadWriteOnce, corev1.ReadOnlyMany, corev1.ReadWriteMany, corev1.ReadWriteOncePod:
	default:
		return nil, invalid("accessMode must be ReadWriteOnce, ReadOnlyMany, ReadWriteMany, or ReadWriteOncePod")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	if _, err := client.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{}); err != nil {
		return nil, targetError("get PVC namespace", err)
	}
	storageClass, err := client.StorageV1().StorageClasses().Get(ctx, className, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get PVC StorageClass", err)
	}
	if classUID != "" && string(storageClass.UID) != classUID {
		return nil, fail(409, ErrorResourceConflict, false, "StorageClass UID does not match expected UID")
	}
	existing, err := client.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		if existing.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue || existing.Annotations[kubernetesTargetAnnotation] != input.TargetID {
			return nil, fail(409, ErrorResourceConflict, false, "PVC already exists and is not managed by this provider")
		}
		return pvcOutputs("pvc.already-exists", existing), nil
	}
	labels, err := boundedStringMap(input.Parameters["labels"], false)
	if err != nil {
		return nil, err
	}
	annotations, err := boundedStringMap(input.Parameters["annotations"], true)
	if err != nil {
		return nil, err
	}
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[kubernetesManagedByAnnotation] = kubernetesProviderValue
	annotations[kubernetesTargetAnnotation] = input.TargetID
	annotations[kubernetesTenantAnnotation] = execution.TenantID
	claim := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels, Annotations: annotations},
		Spec: corev1.PersistentVolumeClaimSpec{
			StorageClassName: &className,
			AccessModes:      []corev1.PersistentVolumeAccessMode{mode},
			Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: requested}},
		},
	}
	created, err := client.CoreV1().PersistentVolumeClaims(namespace).Create(ctx, claim, metav1.CreateOptions{})
	if err != nil {
		return nil, targetError("create PVC", err)
	}
	return pvcOutputs("pvc.created", created), nil
}

func boundedStringMap(value any, rejectHNBKeys bool) (map[string]string, error) {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, nil
	}
	if len(raw) > 64 {
		return nil, invalid("metadata accepts at most 64 entries")
	}
	result := map[string]string{}
	for key, item := range raw {
		text, ok := item.(string)
		if !ok || strings.TrimSpace(key) == "" || len(key) > 128 || len(text) > 4096 || strings.ContainsAny(text, "\x00\r\n") {
			return nil, invalid("metadata entries must be bounded strings")
		}
		if rejectHNBKeys {
			switch key {
			case kubernetesManagedByAnnotation, kubernetesTargetAnnotation, kubernetesTenantAnnotation, kubernetesOperationAnnotation, kubernetesIdemAnnotation, kubernetesActionAnnotation:
				return nil, invalid("metadata must not override HNB ownership annotations")
			}
		}
		result[key] = text
	}
	return result, nil
}

func pvcOutputs(action string, claim *corev1.PersistentVolumeClaim) map[string]string {
	return map[string]string{
		"action": action, "namespace": claim.Namespace, "name": claim.Name, "uid": string(claim.UID),
		"resourceVersion": claim.ResourceVersion,
	}
}
