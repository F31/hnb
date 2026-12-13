// Package projection renders PostgreSQL facts into the platform.hnb.io
// CustomResources defined in deploy/charts/hnb/templates/crd-*.yaml and keeps
// those objects in sync.
//
// Two rules shape everything here:
//
//  1. A projection is derived, never an instruction. Nothing in this package
//     creates Operations, approves intents or changes scheduling.
//  2. A projection must be safe to delete. Every object is rendered from the
//     current fact rows on every pass, so a deleted object comes back without
//     any stored state to recover.
package projection

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// Group and Version of the projection API.
	Group   = "platform.hnb.io"
	Version = "v1alpha1"

	LabelFactTable = "platform.hnb.io/fact-table"
	LabelManagedBy = "app.kubernetes.io/managed-by"
	AnnotationKey  = "hnb.io/contract"
	AnnotationVal  = "projection-read-model"
)

// Resource identifies one projected kind. `FactTable` is both the label value
// used for pruning and the value written into `spec.provenance.factTable`, so
// the CRD enum and the SQL source cannot drift apart silently.
type Resource struct {
	Kind      string
	Plural    string
	FactTable string
}

var (
	RuntimeTarget   = Resource{Kind: "RuntimeTarget", Plural: "runtimetargets", FactTable: "runtime_targets"}
	HnbOperation    = Resource{Kind: "HnbOperation", Plural: "hnboperations", FactTable: "operations"}
	HnbRelease      = Resource{Kind: "HnbRelease", Plural: "hnbreleases", FactTable: "releases"}
	HnbBackupPolicy = Resource{
		Kind: "HnbBackupPolicy", Plural: "hnbbackuppolicies", FactTable: "backup_policies",
	}
	HnbMaintenancePolicy = Resource{
		Kind: "HnbMaintenancePolicy", Plural: "hnbmaintenancepolicies",
		FactTable: "cluster_node_maintenance_policies",
	}
)

// Resources lists every projected kind in a stable order.
func Resources() []Resource {
	return []Resource{RuntimeTarget, HnbOperation, HnbRelease, HnbBackupPolicy, HnbMaintenancePolicy}
}

// Object is the transport-neutral shape handed to a Writer. Keeping the
// controller free of k8s types means the reconcile logic is testable without a
// cluster or a fake dynamic client.
type Object struct {
	Resource    Resource
	Name        string
	Labels      map[string]string
	Annotations map[string]string
	Spec        map[string]any
	Status      map[string]any
}

// Projection is one fact rendered into one object.
type Projection struct {
	Resource Resource
	Name     string
	FactID   string
	TenantID string
	// Spec is the projected fact payload *without* provenance. The controller
	// adds provenance so the digest and the object it describes are produced in
	// exactly one place.
	Spec map[string]any
	// Status is the observed status core, without `status.projection` and
	// `status.drift` (both are controller bookkeeping).
	Status map[string]any
}

// ObjectName builds `<tenantShort>-<factId>`, the naming rule recorded in
// docs/deployment/declarative-projection.md §4. The tenant prefix is readability
// plus collision-avoidance inside one namespace; the fact id (a UUID) is what
// makes the name unique.
func ObjectName(tenantID, factID string) string {
	prefix := shortTenant(tenantID)
	fact := strings.ToLower(strings.TrimSpace(factID))
	if prefix == "" {
		prefix = "t"
	}
	name := prefix + "-" + fact
	if len(name) > 253 {
		name = name[:253]
	}
	return strings.Trim(name, "-.")
}

func shortTenant(tenantID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(tenantID)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 8 {
		out = strings.Trim(out[:8], "-")
	}
	return out
}

// Digest is the content hash written into `spec.provenance.digest`. encoding/json
// sorts map keys, so the same payload always hashes to the same value; that is
// what makes a no-op pass skip the write instead of churning the object.
func Digest(payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal projection payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// canonical renders a value as JSON for equality checks. Numbers that arrive as
// float64 from a decoded API object and as int64 from this package both marshal
// to the same text, which is why comparison uses this instead of DeepEqual.
func canonical(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("!unmarshalable:%v", err)
	}
	return string(raw)
}
