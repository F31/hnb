// Package tenantlabels is the single source of truth for the HARD-004 / 4.5
// tenant admission labels consumed by the Kyverno and OPA Gatekeeper policy
// bundles.
//
// The policy bundles require tenant namespaces (t-<tenant>-w-<workspace>) to
// carry hnb.cloud/tenant-id and hnb.cloud/workspace-id, tenant-labelled Pods to
// run only in such a namespace, and tenant namespaces to carry an assigned
// hnb.cloud/quota-profile. This package implements the label values, the
// closed quota-profile catalog and deterministic ResourceQuota rendering
// (quotaprofile.go), and fail-closed merge rules for the code paths that
// label tenant-scoped objects; it does NOT apply any object to a cluster and
// does NOT apply or evaluate admission policies.
package tenantlabels

import (
	"errors"
	"fmt"
	"regexp"
)

const (
	// LabelTenantID marks a tenant namespace or tenant workload with its tenant.
	LabelTenantID = "hnb.cloud/tenant-id"
	// LabelWorkspaceID marks a tenant namespace with its workspace.
	LabelWorkspaceID = "hnb.cloud/workspace-id"
	// LabelQuotaProfile is the platform-assigned quota profile label required
	// by the admission policies. Assigned from the closed catalog in
	// quotaprofile.go by the tenant namespace labeling path.
	LabelQuotaProfile = "hnb.cloud/quota-profile"
)

var (
	// tenantNamespacePattern mirrors defaults.tenantNamespaceNamePattern in
	// docs/security/admission-policies.yaml and the Rego/Kyverno guards.
	tenantNamespacePattern = regexp.MustCompile(`^t-[a-z0-9-]+-w-[a-z0-9-]+$`)
	// labelValuePattern is the Kubernetes label value grammar without the
	// empty-string alternative: non-empty, <=63 chars, alphanumeric ends.
	labelValuePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,61}[A-Za-z0-9])?$`)
)

var (
	// ErrInvalidLabelValue is returned for an empty or malformed label value.
	ErrInvalidLabelValue = errors.New("tenantlabels: invalid label value")
	// ErrConflictingLabel is returned when an object already carries a
	// different hnb.cloud identity label; the platform never rewrites it.
	ErrConflictingLabel = errors.New("tenantlabels: conflicting tenant label")
)

// IsTenantNamespace reports whether name follows the policy's tenant
// namespace convention. Platform-managed namespaces (hnb-*, hnb-system,
// kube-system) are intentionally not tenant namespaces.
func IsTenantNamespace(name string) bool {
	return tenantNamespacePattern.MatchString(name)
}

func validateValue(key, value string) error {
	if !labelValuePattern.MatchString(value) {
		return fmt.Errorf("%w: %s", ErrInvalidLabelValue, key)
	}
	return nil
}

// WithWorkloadLabels returns a copy of base with the tenant workload label
// added. It is intended only for objects placed in a tenant namespace.
func WithWorkloadLabels(base map[string]string, tenantID string) (map[string]string, error) {
	if err := validateValue(LabelTenantID, tenantID); err != nil {
		return nil, err
	}
	return merge(base, map[string]string{LabelTenantID: tenantID})
}

// WithNamespaceLabels returns a copy of base with the tenant and workspace
// identity labels added. A conflicting existing hnb.cloud label fails closed.
func WithNamespaceLabels(base map[string]string, tenantID, workspaceID string) (map[string]string, error) {
	if err := validateValue(LabelTenantID, tenantID); err != nil {
		return nil, err
	}
	if err := validateValue(LabelWorkspaceID, workspaceID); err != nil {
		return nil, err
	}
	return merge(base, map[string]string{
		LabelTenantID:    tenantID,
		LabelWorkspaceID: workspaceID,
	})
}

func merge(base, want map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(base)+len(want))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range want {
		if existing, ok := out[k]; ok && existing != v {
			return nil, fmt.Errorf("%w: %s", ErrConflictingLabel, k)
		}
		out[k] = v
	}
	return out, nil
}
