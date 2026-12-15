package network

import (
	"context"
	"fmt"

	"github.com/F31/hnb/pkg/tenantlabels"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// ensureTenantNamespaceLabels writes the 4.5 admission identity labels onto an
// existing tenant namespace. The legacy hnb.io/tenant and hnb.io/workspace
// labels used by the network policies are kept in sync. A namespace that
// already carries a different hnb.cloud identity fails closed instead of
// being rewritten; a missing namespace is an error (the platform never
// creates namespaces implicitly here).
func ensureTenantNamespaceLabels(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID string) error {
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "namespaces"}
	nsObj, err := client.Resource(gvr).Get(ctx, k8sNamespace, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get namespace %s: %w", k8sNamespace, err)
	}
	labels := nsObj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["hnb.io/tenant"] = tenantID
	labels["hnb.io/workspace"] = workspaceID
	merged, err := tenantlabels.WithNamespaceLabels(labels, tenantID, workspaceID)
	if err != nil {
		return fmt.Errorf("label namespace %s: %w", k8sNamespace, err)
	}
	nsObj.SetLabels(merged)
	if _, err := client.Resource(gvr).Update(ctx, nsObj, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("label namespace %s: %w", k8sNamespace, err)
	}
	return nil
}
