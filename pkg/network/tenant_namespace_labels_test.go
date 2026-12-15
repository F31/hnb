package network

import (
	"context"
	"errors"
	"testing"

	"github.com/F31/hnb/pkg/tenantlabels"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func tenantNamespaceGVR() schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "namespaces"}
}

func newTenantIsolationFake(labels map[string]string) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: "", Version: "v1", Resource: "namespaces"}:                       "NamespaceList",
		{Group: "", Version: "v1", Resource: "networkpolicies"}:                  "NetworkPolicyList",
		{Group: "projectcalico.org", Version: "v3", Resource: "networkpolicies"}: "NetworkPolicyList",
		{Group: "cilium.io", Version: "v2", Resource: "ciliumnetworkpolicies"}:   "CiliumNetworkPolicyList",
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind)
	ns := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "Namespace",
		"metadata": map[string]any{
			"name":   "t-acme-w-prod",
			"labels": toStringAnyMap(labels),
		},
	}}
	if _, err := client.Resource(tenantNamespaceGVR()).Create(context.Background(), ns, metav1.CreateOptions{}); err != nil {
		panic(err)
	}
	return client
}

func toStringAnyMap(in map[string]string) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func TestApplyTenantIsolationLabelsNamespaceWithPolicyIdentity(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{"existing": "keep"})
	isolation := &KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1"); err != nil {
		t.Fatalf("apply isolation: %v", err)
	}
	ns, err := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get namespace: %v", err)
	}
	labels := ns.GetLabels()
	for key, want := range map[string]string{
		tenantlabels.LabelTenantID:    "tenant-a",
		tenantlabels.LabelWorkspaceID: "ws-1",
		"hnb.io/tenant":               "tenant-a",
		"hnb.io/workspace":            "ws-1",
		"existing":                    "keep",
	} {
		if labels[key] != want {
			t.Fatalf("label %s = %q, want %q (labels=%#v)", key, labels[key], want, labels)
		}
	}
}

func TestApplyTenantIsolationRejectsConflictingNamespaceLabel(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{tenantlabels.LabelTenantID: "tenant-b"})
	isolation := &KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1")
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("error = %v, want ErrConflictingLabel", err)
	}
	ns, getErr := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if getErr != nil {
		t.Fatalf("get namespace: %v", getErr)
	}
	if ns.GetLabels()[tenantlabels.LabelTenantID] != "tenant-b" {
		t.Fatalf("conflicting label was rewritten: %#v", ns.GetLabels())
	}
}

func TestApplyTenantIsolationFailsClosedWhenNamespaceMissing(t *testing.T) {
	client := newTenantIsolationFake(nil)
	if err := client.Resource(tenantNamespaceGVR()).Delete(context.Background(), "t-acme-w-prod", metav1.DeleteOptions{}); err != nil {
		t.Fatalf("delete namespace: %v", err)
	}
	for _, isolation := range []TenantIsolationManager{
		&KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
		&CiliumTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
		&CalicoTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
	} {
		if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1"); err == nil {
			t.Fatal("missing namespace must fail closed")
		}
	}
}
