package provider

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func clusterwideExecution() ExecutionContext {
	return ExecutionContext{TenantID: "tenant-a", OperationID: "op-a", IdempotencyKey: "idem-a"}
}

func TestManageClusterwidePolicyCreateUpdateDelete(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{clusterwidePolicyGVR: "CiliumClusterwideNetworkPolicyList"})
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{"action": "apply", "name": "allow-web", "policy": map[string]any{"endpointSelector": map[string]any{}, "ingress": []any{}}}}
	outputs, err := manageClusterwidePolicyWithClient(context.Background(), dyn, clusterwideExecution(), input, "apply", "allow-web")
	if err != nil || outputs["action"] != "created" {
		t.Fatalf("create outputs=%+v err=%v", outputs, err)
	}
	obj, err := dyn.Resource(clusterwidePolicyGVR).Get(context.Background(), "allow-web", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if obj.GetAnnotations()[kubernetesManagedByAnnotation] != kubernetesProviderValue || obj.GetAnnotations()[kubernetesTargetAnnotation] != "target-a" {
		t.Fatalf("ownership = %+v", obj.GetAnnotations())
	}

	input.Parameters["policy"] = map[string]any{"endpointSelector": map[string]any{"matchLabels": map[string]any{"app": "web"}}, "ingress": []any{}}
	if outputs, err = manageClusterwidePolicyWithClient(context.Background(), dyn, clusterwideExecution(), input, "apply", "allow-web"); err != nil || outputs["action"] != "updated" {
		t.Fatalf("update outputs=%+v err=%v", outputs, err)
	}

	uid := string(obj.GetUID())
	if uid == "" {
		uid = "uid-a"
		obj.SetUID(types.UID(uid))
		_, _ = dyn.Resource(clusterwidePolicyGVR).Update(context.Background(), obj, metav1.UpdateOptions{})
	}
	deleteInput := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{"action": "delete", "name": "allow-web", "expectedUID": uid}}
	if _, err := manageClusterwidePolicyWithClient(context.Background(), dyn, clusterwideExecution(), deleteInput, "delete", "allow-web"); err != nil {
		t.Fatal(err)
	}
}

func TestManageClusterwidePolicyRejectsForeignObject(t *testing.T) {
	foreign := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "cilium.io/v2", "kind": "CiliumClusterwideNetworkPolicy", "metadata": map[string]any{"name": "foreign"}}}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{clusterwidePolicyGVR: "CiliumClusterwideNetworkPolicyList"})
	if _, err := dyn.Resource(clusterwidePolicyGVR).Create(context.Background(), foreign, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	input := LifecycleInput{TargetID: "target-a", Parameters: map[string]any{"action": "apply", "name": "foreign", "policy": map[string]any{"endpointSelector": map[string]any{}}}}
	if _, err := manageClusterwidePolicyWithClient(context.Background(), dyn, clusterwideExecution(), input, "apply", "foreign"); err == nil {
		t.Fatal("foreign clusterwide policy was overwritten")
	}
}
