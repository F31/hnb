package network

import (
	"context"
	"fmt"

	"github.com/F31/hnb/pkg/tenantlabels"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var (
	namespaceGVR     = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "namespaces"}
	resourceQuotaGVR = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "resourcequotas"}
)

// ensureTenantNamespaceIsolation writes the 4.5 admission identity and quota
// state for an existing tenant namespace. It runs every validation and
// read-only preflight first (namespace read + label merge, profile resolution,
// quota render + existing-quota comparison) and only then performs writes, so
// a rejected profile, a conflicting namespace label or a conflicting existing
// ResourceQuota leaves the cluster untouched:
//
//   - the namespace gets hnb.cloud/tenant-id, hnb.cloud/workspace-id and
//     hnb.cloud/quota-profile (the legacy hnb.io/tenant and hnb.io/workspace
//     labels used by the network policies are kept in sync); a namespace that
//     already carries a different hnb.cloud identity fails closed instead of
//     being rewritten, and a missing namespace is an error (the platform
//     never creates namespaces implicitly here);
//   - the single ResourceQuota hnb-tenant-quota is rendered from the closed
//     profile catalog (tenantlabels.RenderTenantQuota): absent -> created,
//     present -> accepted only when its namespace, labels and hard limits
//     exactly match the rendered object, otherwise it fails closed with
//     ErrConflictingLabel and is never overwritten (there is no Update call on
//     resourcequotas anywhere in this file).
//
// The writes are two API calls and are not atomic at the API-server level:
// if the namespace Update succeeds and the quota Create then fails, the
// namespace carries the label without the quota. A retry re-runs the whole
// preflight and converges (the absent quota is then created).
func ensureTenantNamespaceIsolation(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) error {
	nsObj, err := prepareTenantNamespaceLabels(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)
	if err != nil {
		return err
	}
	desiredQuota, createQuota, err := prepareTenantQuota(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)
	if err != nil {
		return err
	}
	if _, err := client.Resource(namespaceGVR).Update(ctx, nsObj, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("label namespace %s: %w", k8sNamespace, err)
	}
	if createQuota {
		if _, err := client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Create(ctx, desiredQuota, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("create tenant quota %s/%s: %w", k8sNamespace, desiredQuota.GetName(), err)
		}
	}
	return nil
}

// prepareTenantNamespaceLabels is the read-only half of the namespace label
// write: it resolves the closed quota profile, reads the namespace and returns
// a copy carrying the merged labels ready for Update. quotaProfile must name a
// profile from the closed tenantlabels catalog (empty or unknown names fail
// closed) and is written as hnb.cloud/quota-profile.
func prepareTenantNamespaceLabels(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) (*unstructured.Unstructured, error) {
	if _, err := tenantlabels.ResolveQuotaProfile(quotaProfile); err != nil {
		return nil, fmt.Errorf("label namespace %s: %w", k8sNamespace, err)
	}
	nsObj, err := client.Resource(namespaceGVR).Get(ctx, k8sNamespace, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("get namespace %s: %w", k8sNamespace, err)
	}
	labels := nsObj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["hnb.io/tenant"] = tenantID
	labels["hnb.io/workspace"] = workspaceID
	merged, err := tenantlabels.WithTenantNamespaceLabels(labels, tenantID, workspaceID, quotaProfile)
	if err != nil {
		return nil, fmt.Errorf("label namespace %s: %w", k8sNamespace, err)
	}
	nsObj.SetLabels(merged)
	return nsObj, nil
}

// prepareTenantQuota is the read-only half of the quota ensure: it renders the
// desired hnb-tenant-quota ResourceQuota from the closed profile and compares
// it with any existing object. It returns the desired object and whether it
// still has to be created (existing object absent or already matching). An
// existing object whose namespace, labels or hard limits differ from the
// rendered profile fails closed with ErrConflictingLabel.
func prepareTenantQuota(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) (*unstructured.Unstructured, bool, error) {
	desired, err := tenantlabels.RenderTenantQuota(tenantID, workspaceID, quotaProfile)
	if err != nil {
		return nil, false, fmt.Errorf("render tenant quota for namespace %s: %w", k8sNamespace, err)
	}
	hard := make(map[string]any, len(desired.HardLimits))
	for key, value := range desired.HardLimits {
		hard[key] = value
	}
	labels := make(map[string]any, len(desired.Labels))
	for key, value := range desired.Labels {
		labels[key] = value
	}
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "ResourceQuota",
		"metadata": map[string]any{
			"name":      desired.Name,
			"namespace": k8sNamespace,
			"labels":    labels,
		},
		"spec": map[string]any{"hard": hard},
	}}
	existing, err := client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			return nil, false, fmt.Errorf("get tenant quota %s/%s: %w", k8sNamespace, desired.Name, err)
		}
		return obj, true, nil
	}
	if !tenantQuotaMatches(existing, desired, k8sNamespace) {
		return nil, false, fmt.Errorf("tenant quota %s/%s differs from assigned profile %q: %w", k8sNamespace, desired.Name, quotaProfile, tenantlabels.ErrConflictingLabel)
	}
	return obj, false, nil
}

// tenantQuotaMatches reports whether an existing ResourceQuota already has
// exactly the rendered hard limits and labels (no extra hard keys, labels or
// mutated values are accepted).
func tenantQuotaMatches(existing *unstructured.Unstructured, desired tenantlabels.TenantQuota, k8sNamespace string) bool {
	if existing.GetNamespace() != k8sNamespace {
		return false
	}
	existingLabels := existing.GetLabels()
	if len(existingLabels) != len(desired.Labels) {
		return false
	}
	for key, value := range desired.Labels {
		if existingLabels[key] != value {
			return false
		}
	}
	hard, found, err := unstructured.NestedStringMap(existing.Object, "spec", "hard")
	if err != nil || !found || len(hard) != len(desired.HardLimits) {
		return false
	}
	for key, value := range desired.HardLimits {
		if hard[key] != value {
			return false
		}
	}
	return true
}
