package provider

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"
)

func (m *KubernetesManager) managePersistentVolume(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	switch input.Action {
	case "pv-create":
		return createPersistentVolume(ctx, client, execution, input)
	case "pv-delete":
		return deletePersistentVolume(ctx, client, execution, input)
	default:
		return nil, invalid("unsupported PV action %q", input.Action)
	}
}

func createPersistentVolume(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	name, _ := input.Parameters["name"].(string)
	capacity, _ := input.Parameters["capacity"].(string)
	accessMode, _ := input.Parameters["accessMode"].(string)
	server, _ := input.Parameters["nfsServer"].(string)
	path, _ := input.Parameters["nfsPath"].(string)
	if issues := validation.IsDNS1123Subdomain(name); len(issues) > 0 {
		return nil, invalid("PV name must be a DNS-1123 subdomain")
	}
	requested, err := resource.ParseQuantity(strings.TrimSpace(capacity))
	if err != nil || requested.Sign() <= 0 {
		return nil, invalid("capacity must be a positive Kubernetes quantity")
	}
	mode := corev1.PersistentVolumeAccessMode(strings.TrimSpace(accessMode))
	switch mode {
	case corev1.ReadWriteOnce, corev1.ReadOnlyMany, corev1.ReadWriteMany, corev1.ReadWriteOncePod:
	default:
		return nil, invalid("accessMode must be ReadWriteOnce, ReadOnlyMany, ReadWriteMany, or ReadWriteOncePod")
	}
	server = strings.TrimSpace(server)
	path = strings.TrimSpace(path)
	if server == "" || len(server) > 253 || strings.ContainsAny(server, " \t\r\n") {
		return nil, invalid("nfsServer must be a non-empty host or IP")
	}
	if !validNFSPath(path) {
		return nil, invalid("nfsPath must be an absolute path without parent traversal")
	}
	existing, err := client.CoreV1().PersistentVolumes().Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		if existing.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue ||
			existing.Annotations[kubernetesTargetAnnotation] != input.TargetID ||
			existing.Annotations[kubernetesIdemAnnotation] != execution.IdempotencyKey {
			return nil, fail(409, ErrorResourceConflict, false, "PersistentVolume already exists and is not an exact replay")
		}
		return pvOutputs("pv.already-exists", existing), nil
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
	annotations[kubernetesOperationAnnotation] = execution.OperationID
	annotations[kubernetesIdemAnnotation] = execution.IdempotencyKey
	annotations[kubernetesActionAnnotation] = input.Action
	volumeMode := corev1.PersistentVolumeFilesystem
	pv := &corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels, Annotations: annotations},
		Spec: corev1.PersistentVolumeSpec{
			Capacity:                      corev1.ResourceList{corev1.ResourceStorage: requested},
			AccessModes:                   []corev1.PersistentVolumeAccessMode{mode},
			PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain,
			VolumeMode:                    &volumeMode,
			PersistentVolumeSource: corev1.PersistentVolumeSource{
				NFS: &corev1.NFSVolumeSource{Server: server, Path: path, ReadOnly: false},
			},
		},
	}
	created, err := client.CoreV1().PersistentVolumes().Create(ctx, pv, metav1.CreateOptions{})
	if err != nil {
		return nil, targetError("create PersistentVolume", err)
	}
	return pvOutputs("pv.created", created), nil
}

func deletePersistentVolume(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	name, _ := input.Parameters["name"].(string)
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	ack, _ := input.Parameters["dataRetentionAcknowledged"].(string)
	if name == "" || expectedUID == "" || ack != "true" {
		return nil, invalid("PV name, expectedUID, and dataRetentionAcknowledged=true are required")
	}
	pv, err := client.CoreV1().PersistentVolumes().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return map[string]string{"action": "pv.already-deleted", "name": name, "uid": expectedUID, "dataRetained": "true"}, nil
		}
		return nil, targetError("get PersistentVolume", err)
	}
	if string(pv.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "PersistentVolume UID does not match expected UID")
	}
	if pv.Annotations[kubernetesManagedByAnnotation] != kubernetesProviderValue || pv.Annotations[kubernetesTargetAnnotation] != input.TargetID {
		return nil, fail(409, ErrorResourceConflict, false, "PersistentVolume is not managed by this provider")
	}
	if pv.Spec.ClaimRef != nil || pv.Status.Phase == corev1.VolumeBound || pv.Status.Phase == corev1.VolumeReleased {
		return nil, fail(409, ErrorResourceConflict, false, "PersistentVolume is bound or released; use the retained-volume workflow")
	}
	if err := client.CoreV1().PersistentVolumes().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("delete PersistentVolume", err)
	}
	return map[string]string{"action": "pv.deleted-data-retained", "name": name, "uid": expectedUID, "dataRetained": "true"}, nil
}

func validNFSPath(value string) bool {
	if value == "" || len(value) > 1024 || !strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func pvOutputs(action string, pv *corev1.PersistentVolume) map[string]string {
	return map[string]string{
		"action": action, "name": pv.Name, "uid": string(pv.UID), "resourceVersion": pv.ResourceVersion,
	}
}
