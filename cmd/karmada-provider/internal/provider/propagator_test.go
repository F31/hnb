package provider

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func newFakePropagator(t *testing.T) (*Propagator, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	scheme := runtime.NewScheme()
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{
		{Group: "policy.karmada.io", Version: "v1alpha1", Resource: "propagationpolicies"}: "PropagationPolicyList",
		{Group: "cluster.karmada.io", Version: "v1alpha1", Resource: "clusters"}:           "ClusterList",
	})
	return &Propagator{dynClient: client}, client
}

func TestApplyPropagationPolicyUsesClusterNames(t *testing.T) {
	prop, client := newFakePropagator(t)
	ctx := context.Background()

	if err := prop.ApplyPropagationPolicyWithClusters(ctx, "edge-hello", "edge-demo", map[string]string{"region": "la"}, []string{"edge-165-la"}, "Duplicated"); err != nil {
		t.Fatalf("apply: %v", err)
	}

	gvr := schema.GroupVersionResource{Group: "policy.karmada.io", Version: "v1alpha1", Resource: "propagationpolicies"}
	policy, err := client.Resource(gvr).Namespace("edge-demo").Get(ctx, "edge-hello", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	spec, ok, err := unstructured.NestedMap(policy.Object, "spec")
	if err != nil || !ok {
		t.Fatalf("spec: ok=%v err=%v", ok, err)
	}
	if spec["propagateDeps"] != true {
		t.Fatalf("propagateDeps = %v, want true", spec["propagateDeps"])
	}
	placement, ok, err := unstructured.NestedMap(spec, "placement")
	if err != nil || !ok {
		t.Fatalf("placement: ok=%v err=%v", ok, err)
	}
	affinity, ok, err := unstructured.NestedMap(placement, "clusterAffinity")
	if err != nil || !ok {
		t.Fatalf("clusterAffinity: ok=%v err=%v", ok, err)
	}
	names, ok, err := unstructured.NestedStringSlice(affinity, "clusterNames")
	if err != nil || !ok {
		t.Fatalf("clusterNames: ok=%v err=%v", ok, err)
	}
	if len(names) != 1 || names[0] != "edge-165-la" {
		t.Fatalf("clusterNames = %v", names)
	}
	if _, ok := affinity["labelSelector"]; ok {
		t.Fatal("clusterNames must take precedence over labels")
	}
	rs, ok, err := unstructured.NestedMap(placement, "replicaScheduling")
	if err != nil || !ok {
		t.Fatalf("replicaScheduling: ok=%v err=%v", ok, err)
	}
	if rs["replicaDivisionPreference"] != "Duplicated" {
		t.Fatalf("replicaDivisionPreference = %v", rs["replicaDivisionPreference"])
	}

	policy.SetLabels(map[string]string{"propagationpolicy.karmada.io/permanent-id": "stable-id"})
	policy.SetAnnotations(map[string]string{"karmada.io/keep": "true"})
	if _, err := client.Resource(gvr).Namespace("edge-demo").Update(ctx, policy, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("seed immutable labels: %v", err)
	}
	if err := prop.ApplyPropagationPolicyWithClusters(ctx, "edge-hello", "edge-demo", nil, nil, "Duplicated"); err != nil {
		t.Fatalf("update: %v", err)
	}
	policy, err = client.Resource(gvr).Namespace("edge-demo").Get(ctx, "edge-hello", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get updated: %v", err)
	}
	placement, _, _ = unstructured.NestedMap(policy.Object, "spec", "placement")
	if _, ok := placement["clusterAffinity"]; ok {
		t.Fatal("empty selectors must not create a clusterAffinity")
	}
	if got := policy.GetLabels()["propagationpolicy.karmada.io/permanent-id"]; got != "stable-id" {
		t.Fatalf("immutable label = %q, want stable-id", got)
	}
	if got := policy.GetAnnotations()["karmada.io/keep"]; got != "true" {
		t.Fatalf("annotation = %q, want true", got)
	}

	if err := prop.DeletePropagationPolicy(ctx, "edge-hello", "edge-demo"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := client.Resource(gvr).Namespace("edge-demo").Get(ctx, "edge-hello", metav1.GetOptions{}); err == nil {
		t.Fatal("expected deleted policy to be absent")
	}
}

func TestListMemberClustersAndHealth(t *testing.T) {
	prop, client := newFakePropagator(t)
	ctx := context.Background()
	gvr := schema.GroupVersionResource{Group: "cluster.karmada.io", Version: "v1alpha1", Resource: "clusters"}

	healthy := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cluster.karmada.io/v1alpha1",
		"kind":       "Cluster",
		"metadata": map[string]any{
			"name":   "edge-165-la",
			"labels": map[string]any{"region": "la"},
		},
		"status": map[string]any{
			"conditions": []any{map[string]any{"type": "Ready", "status": "True"}},
		},
	}}
	degraded := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cluster.karmada.io/v1alpha1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": "edge-b"},
	}}
	if _, err := client.Resource(gvr).Create(ctx, healthy, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create healthy: %v", err)
	}
	if _, err := client.Resource(gvr).Create(ctx, degraded, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create degraded: %v", err)
	}

	members, err := prop.ListMemberClusters(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("members = %d, want 2", len(members))
	}
	health, err := prop.GetClusterHealth(ctx, "edge-165-la")
	if err != nil || health != "healthy" {
		t.Fatalf("health = %q, err=%v", health, err)
	}
	health, err = prop.GetClusterHealth(ctx, "edge-b")
	if err != nil || health != "unknown" {
		t.Fatalf("health = %q, err=%v", health, err)
	}
}
