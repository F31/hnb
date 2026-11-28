package provider

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
)

var clusterwidePolicyGVR = schema.GroupVersionResource{Group: "cilium.io", Version: "v2", Resource: "ciliumclusterwidecnetworkpolicies"}

func (m *KubernetesManager) manageClusterwidePolicy(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	action, _ := input.Parameters["action"].(string)
	name, _ := input.Parameters["name"].(string)
	if issues := validation.IsDNS1123Subdomain(name); len(issues) > 0 {
		return nil, invalid("clusterwide policy name must be a DNS-1123 subdomain")
	}
	dyn, err := m.dynamicClient(execution)
	if err != nil {
		return nil, err
	}
	return manageClusterwidePolicyWithClient(ctx, dyn, execution, input, action, name)
}

func manageClusterwidePolicyWithClient(ctx context.Context, dyn dynamic.Interface, execution ExecutionContext, input LifecycleInput, action, name string) (map[string]string, error) {
	if action == "delete" {
		expectedUID, _ := input.Parameters["expectedUID"].(string)
		if expectedUID == "" {
			return nil, invalid("clusterwide policy expectedUID is required")
		}
		existing, err := dyn.Resource(clusterwidePolicyGVR).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if apierrors.IsNotFound(err) {
				return map[string]string{"action": "deleted", "name": name, "uid": expectedUID}, nil
			}
			return nil, targetError("get clusterwide policy", err)
		}
		if string(existing.GetUID()) != expectedUID {
			return nil, fail(409, ErrorResourceConflict, false, "clusterwide policy UID does not match expected UID")
		}
		if existing.GetAnnotations()[kubernetesManagedByAnnotation] != kubernetesProviderValue || existing.GetAnnotations()[kubernetesTargetAnnotation] != input.TargetID {
			return nil, fail(409, ErrorResourceConflict, false, "clusterwide policy is not managed by this provider")
		}
		if err := dyn.Resource(clusterwidePolicyGVR).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return nil, targetError("delete clusterwide policy", err)
		}
		return map[string]string{"action": "deleted", "name": name, "uid": expectedUID}, nil
	}
	if action != "apply" {
		return nil, invalid("unsupported clusterwide policy action %q", action)
	}
	policy, ok := input.Parameters["policy"].(map[string]any)
	if !ok || len(policy) == 0 {
		return nil, invalid("clusterwide policy policy object is required")
	}
	existing, err := dyn.Resource(clusterwidePolicyGVR).Get(ctx, name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("get clusterwide policy", err)
	}
	if err == nil {
		if existing.GetAnnotations()[kubernetesManagedByAnnotation] != kubernetesProviderValue || existing.GetAnnotations()[kubernetesTargetAnnotation] != input.TargetID {
			return nil, fail(409, ErrorResourceConflict, false, "clusterwide policy exists and is not managed by this provider")
		}
		existing.Object["spec"] = policy
		existing.SetAnnotations(mergeOwnershipAnnotations(existing.GetAnnotations(), execution, input, action))
		updated, err := dyn.Resource(clusterwidePolicyGVR).Update(ctx, existing, metav1.UpdateOptions{})
		if err != nil {
			return nil, targetError("update clusterwide policy", err)
		}
		return clusterwidePolicyOutputs("updated", updated), nil
	}
	object := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cilium.io/v2",
		"kind":       "CiliumClusterwideNetworkPolicy",
		"metadata": map[string]any{
			"name":        name,
			"annotations": annotationMap(mergeOwnershipAnnotations(nil, execution, input, action)),
		},
		"spec": policy,
	}}
	created, err := dyn.Resource(clusterwidePolicyGVR).Create(ctx, object, metav1.CreateOptions{})
	if err != nil {
		return nil, targetError("create clusterwide policy", err)
	}
	return clusterwidePolicyOutputs("created", created), nil
}

func annotationMap(values map[string]string) map[string]any {
	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func mergeOwnershipAnnotations(annotations map[string]string, execution ExecutionContext, input LifecycleInput, action string) map[string]string {
	out := map[string]string{}
	for key, value := range annotations {
		out[key] = value
	}
	out[kubernetesManagedByAnnotation] = kubernetesProviderValue
	out[kubernetesTargetAnnotation] = input.TargetID
	out[kubernetesTenantAnnotation] = execution.TenantID
	out[kubernetesOperationAnnotation] = execution.OperationID
	out[kubernetesIdemAnnotation] = execution.IdempotencyKey
	out[kubernetesActionAnnotation] = action
	return out
}

func clusterwidePolicyOutputs(action string, object *unstructured.Unstructured) map[string]string {
	return map[string]string{
		"action": action, "name": object.GetName(), "uid": string(object.GetUID()),
		"resourceVersion": object.GetResourceVersion(),
	}
}
