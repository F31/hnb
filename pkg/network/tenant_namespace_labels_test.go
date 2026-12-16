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
		{Group: "", Version: "v1", Resource: "resourcequotas"}:                   "ResourceQuotaList",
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
	if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileStandard); err != nil {
		t.Fatalf("apply isolation: %v", err)
	}
	ns, err := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get namespace: %v", err)
	}
	labels := ns.GetLabels()
	for key, want := range map[string]string{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: "standard",
		"hnb.io/tenant":                "tenant-a",
		"hnb.io/workspace":             "ws-1",
		"existing":                     "keep",
	} {
		if labels[key] != want {
			t.Fatalf("label %s = %q, want %q (labels=%#v)", key, labels[key], want, labels)
		}
	}
}

func TestApplyTenantIsolationRejectsConflictingNamespaceLabel(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{tenantlabels.LabelTenantID: "tenant-b"})
	isolation := &KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileStandard)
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
		if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileStandard); err == nil {
			t.Fatal("missing namespace must fail closed")
		}
	}
}

func TestApplyTenantIsolationRejectsEmptyQuotaProfileBeforeUpdate(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{"existing": "keep"})
	for _, isolation := range []TenantIsolationManager{
		&KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
		&CiliumTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
		&CalicoTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }},
	} {
		err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", "")
		if !errors.Is(err, tenantlabels.ErrUnknownQuotaProfile) {
			t.Fatalf("empty quota profile error = %v, want ErrUnknownQuotaProfile", err)
		}
	}
	ns, err := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get namespace: %v", err)
	}
	labels := ns.GetLabels()
	if _, present := labels[tenantlabels.LabelQuotaProfile]; present {
		t.Fatalf("empty quota profile wrote label: %#v", labels)
	}
	if labels[tenantlabels.LabelTenantID] != "" || labels["existing"] != "keep" {
		t.Fatalf("namespace labels changed on rejected profile: %#v", labels)
	}
}

func TestApplyTenantIsolationRejectsUnknownQuotaProfile(t *testing.T) {
	client := newTenantIsolationFake(nil)
	isolation := &CiliumTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", "gigantic")
	if !errors.Is(err, tenantlabels.ErrUnknownQuotaProfile) {
		t.Fatalf("unknown quota profile error = %v, want ErrUnknownQuotaProfile", err)
	}
	ns, getErr := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if getErr != nil {
		t.Fatalf("get namespace: %v", getErr)
	}
	if ns.GetLabels()[tenantlabels.LabelQuotaProfile] != "" {
		t.Fatalf("unknown profile wrote label: %#v", ns.GetLabels())
	}
}

func TestApplyTenantIsolationRejectsConflictingQuotaProfile(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{tenantlabels.LabelQuotaProfile: "large"})
	isolation := &CalicoTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileSmall)
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("quota profile conflict error = %v, want ErrConflictingLabel", err)
	}
	ns, getErr := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if getErr != nil {
		t.Fatalf("get namespace: %v", getErr)
	}
	if ns.GetLabels()[tenantlabels.LabelQuotaProfile] != "large" {
		t.Fatalf("conflicting quota profile was rewritten: %#v", ns.GetLabels())
	}
}

func getTenantQuota(t *testing.T, client dynamic.Interface, namespace string) (*unstructured.Unstructured, error) {
	t.Helper()
	return client.Resource(resourceQuotaGVR).Namespace(namespace).Get(context.Background(), tenantlabels.TenantQuotaName, metav1.GetOptions{})
}

func putTenantQuota(t *testing.T, client dynamic.Interface, namespace string, hard map[string]any, labels map[string]any) {
	t.Helper()
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "ResourceQuota",
		"metadata": map[string]any{
			"name":      tenantlabels.TenantQuotaName,
			"namespace": namespace,
			"labels":    labels,
		},
		"spec": map[string]any{"hard": hard},
	}}
	if _, err := client.Resource(resourceQuotaGVR).Namespace(namespace).Create(context.Background(), obj, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create existing quota: %v", err)
	}
}

func TestApplyTenantIsolationCreatesTenantQuotaFromProfile(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{"existing": "keep"})
	isolation := &CiliumTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileStandard); err != nil {
		t.Fatalf("apply isolation: %v", err)
	}
	quota, err := getTenantQuota(t, client, "t-acme-w-prod")
	if err != nil {
		t.Fatalf("get tenant quota: %v", err)
	}
	labels := quota.GetLabels()
	if labels[tenantlabels.LabelTenantID] != "tenant-a" ||
		labels[tenantlabels.LabelWorkspaceID] != "ws-1" ||
		labels[tenantlabels.LabelQuotaProfile] != tenantlabels.QuotaProfileStandard {
		t.Fatalf("quota labels = %#v", labels)
	}
	hard, found, err := unstructured.NestedStringMap(quota.Object, "spec", "hard")
	if err != nil || !found {
		t.Fatalf("quota hard limits missing: found=%v err=%v", found, err)
	}
	want := map[string]string{
		"pods":            "50",
		"requests.cpu":    "8",
		"requests.memory": "16Gi",
		"limits.cpu":      "16",
		"limits.memory":   "32Gi",
	}
	if len(hard) != len(want) {
		t.Fatalf("quota hard limits = %#v", hard)
	}
	for key, value := range want {
		if hard[key] != value {
			t.Fatalf("quota hard[%s] = %q, want %q", key, hard[key], value)
		}
	}
}

func TestApplyTenantIsolationIsIdempotentForMatchingQuota(t *testing.T) {
	client := newTenantIsolationFake(nil)
	isolation := &KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	for i := 0; i < 2; i++ {
		if err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileSmall); err != nil {
			t.Fatalf("apply #%d: %v", i+1, err)
		}
	}
	quota, err := getTenantQuota(t, client, "t-acme-w-prod")
	if err != nil {
		t.Fatalf("get tenant quota: %v", err)
	}
	hard, _, _ := unstructured.NestedStringMap(quota.Object, "spec", "hard")
	if hard["pods"] != "10" || hard["requests.cpu"] != "2" || hard["limits.memory"] != "8Gi" {
		t.Fatalf("quota hard limits = %#v", hard)
	}
}

func TestApplyTenantIsolationRejectsConflictingExistingQuota(t *testing.T) {
	client := newTenantIsolationFake(nil)
	putTenantQuota(t, client, "t-acme-w-prod", map[string]any{
		"pods":            "10",
		"requests.cpu":    "2",
		"requests.memory": "4Gi",
		"limits.cpu":      "4",
		"limits.memory":   "8Gi",
	}, map[string]any{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: tenantlabels.QuotaProfileSmall,
	})
	isolation := &CalicoTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileLarge)
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("existing quota conflict error = %v, want ErrConflictingLabel", err)
	}
	quota, getErr := getTenantQuota(t, client, "t-acme-w-prod")
	if getErr != nil {
		t.Fatalf("get tenant quota: %v", getErr)
	}
	hard, _, _ := unstructured.NestedStringMap(quota.Object, "spec", "hard")
	if hard["pods"] != "10" {
		t.Fatalf("existing quota was overwritten: %#v", hard)
	}
}

func TestApplyTenantIsolationRejectsQuotaWithMutatedHardLimit(t *testing.T) {
	client := newTenantIsolationFake(nil)
	putTenantQuota(t, client, "t-acme-w-prod", map[string]any{
		"pods":            "999",
		"requests.cpu":    "8",
		"requests.memory": "16Gi",
		"limits.cpu":      "16",
		"limits.memory":   "32Gi",
	}, map[string]any{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: tenantlabels.QuotaProfileStandard,
	})
	isolation := &CiliumTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileStandard)
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("mutated hard limit error = %v, want ErrConflictingLabel", err)
	}
	quota, getErr := getTenantQuota(t, client, "t-acme-w-prod")
	if getErr != nil {
		t.Fatalf("get tenant quota: %v", getErr)
	}
	hard, _, _ := unstructured.NestedStringMap(quota.Object, "spec", "hard")
	if hard["pods"] != "999" {
		t.Fatalf("mutated hard limit was overwritten: %#v", hard)
	}
}

func TestApplyTenantIsolationRejectsQuotaWithExtraHardKey(t *testing.T) {
	client := newTenantIsolationFake(nil)
	putTenantQuota(t, client, "t-acme-w-prod", map[string]any{
		"pods":             "10",
		"requests.cpu":     "2",
		"requests.memory":  "4Gi",
		"limits.cpu":       "4",
		"limits.memory":    "8Gi",
		"requests.storage": "1Gi",
	}, map[string]any{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: tenantlabels.QuotaProfileSmall,
	})
	isolation := &KubeOVNTenantIsolation{newClient: func(*RuntimeTarget) (dynamic.Interface, error) { return client, nil }}
	err := isolation.ApplyTenantIsolation(context.Background(), &RuntimeTarget{}, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileSmall)
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("extra hard key error = %v, want ErrConflictingLabel", err)
	}
}

func TestEnsureTenantNamespaceIsolationRejectsEmptyProfileWithoutWrites(t *testing.T) {
	client := newTenantIsolationFake(map[string]string{"existing": "keep"})
	for _, profile := range []string{"", "gigantic"} {
		err := ensureTenantNamespaceIsolation(context.Background(), client, "t-acme-w-prod", "tenant-a", "ws-1", profile)
		if !errors.Is(err, tenantlabels.ErrUnknownQuotaProfile) {
			t.Fatalf("profile %q error = %v, want ErrUnknownQuotaProfile", profile, err)
		}
	}
	if _, err := getTenantQuota(t, client, "t-acme-w-prod"); err == nil {
		t.Fatal("rejected profile must not create a ResourceQuota")
	}
	ns, err := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get namespace: %v", err)
	}
	labels := ns.GetLabels()
	if labels[tenantlabels.LabelQuotaProfile] != "" || labels[tenantlabels.LabelTenantID] != "" || labels["existing"] != "keep" {
		t.Fatalf("rejected profile changed namespace labels: %#v", labels)
	}
}

func TestEnsureTenantNamespaceIsolationRejectsConflictingQuotaWithoutLabelWrite(t *testing.T) {
	// The namespace is clean, but an existing ResourceQuota disagrees with the
	// requested profile. The preflight must fail before the namespace label is
	// updated, leaving no half-written state (label updated, quota not).
	client := newTenantIsolationFake(map[string]string{"existing": "keep"})
	putTenantQuota(t, client, "t-acme-w-prod", map[string]any{
		"pods":            "10",
		"requests.cpu":    "2",
		"requests.memory": "4Gi",
		"limits.cpu":      "4",
		"limits.memory":   "8Gi",
	}, map[string]any{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: tenantlabels.QuotaProfileSmall,
	})
	err := ensureTenantNamespaceIsolation(context.Background(), client, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileLarge)
	if !errors.Is(err, tenantlabels.ErrConflictingLabel) {
		t.Fatalf("conflicting quota error = %v, want ErrConflictingLabel", err)
	}
	ns, getErr := client.Resource(tenantNamespaceGVR()).Get(context.Background(), "t-acme-w-prod", metav1.GetOptions{})
	if getErr != nil {
		t.Fatalf("get namespace: %v", getErr)
	}
	labels := ns.GetLabels()
	if labels[tenantlabels.LabelQuotaProfile] != "" || labels[tenantlabels.LabelTenantID] != "" || labels["existing"] != "keep" {
		t.Fatalf("namespace labels changed despite quota conflict: %#v", labels)
	}
	quota, getErr := getTenantQuota(t, client, "t-acme-w-prod")
	if getErr != nil {
		t.Fatalf("get tenant quota: %v", getErr)
	}
	hard, _, _ := unstructured.NestedStringMap(quota.Object, "spec", "hard")
	if hard["pods"] != "10" {
		t.Fatalf("existing quota was overwritten: %#v", hard)
	}
}

func TestEnsureTenantNamespaceIsolationNoResourceQuotaUpdate(t *testing.T) {
	client := newTenantIsolationFake(nil)
	putTenantQuota(t, client, "t-acme-w-prod", map[string]any{
		"pods":            "10",
		"requests.cpu":    "2",
		"requests.memory": "4Gi",
		"limits.cpu":      "4",
		"limits.memory":   "8Gi",
	}, map[string]any{
		tenantlabels.LabelTenantID:     "tenant-a",
		tenantlabels.LabelWorkspaceID:  "ws-1",
		tenantlabels.LabelQuotaProfile: tenantlabels.QuotaProfileSmall,
	})
	before := len(client.Actions())
	if err := ensureTenantNamespaceIsolation(context.Background(), client, "t-acme-w-prod", "tenant-a", "ws-1", tenantlabels.QuotaProfileSmall); err != nil {
		t.Fatalf("matching quota should pass: %v", err)
	}
	for _, action := range client.Actions()[before:] {
		if action.GetResource() == resourceQuotaGVR && action.GetVerb() != "get" {
			t.Fatalf("matching quota must not write resourcequotas: %#v", action)
		}
	}
}
