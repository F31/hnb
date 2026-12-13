package projection

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

// Reader supplies facts. *facts.Store implements it; tests implement it with
// literals so the reconcile logic needs neither PostgreSQL nor a cluster.
type Reader interface {
	RuntimeTargets(ctx context.Context) ([]facts.RuntimeTarget, error)
	Operations(ctx context.Context) ([]facts.Operation, error)
	Releases(ctx context.Context) ([]facts.Release, error)
	VerifiedArtifactDigests(ctx context.Context, digests []string) (map[string]bool, error)
	BackupPolicies(ctx context.Context) ([]facts.BackupPolicy, error)
	MaintenancePolicies(ctx context.Context) ([]facts.MaintenancePolicy, error)
}

// Writer persists projections. Implementations must treat ApplySpec and
// ApplyStatus as idempotent: the controller re-applies the same content on
// purpose after a deleted or half-written projection.
type Writer interface {
	// Get returns nil (and no error) when the object does not exist.
	Get(ctx context.Context, resource Resource, name string) (*Object, error)
	ApplySpec(ctx context.Context, obj *Object) error
	ApplyStatus(ctx context.Context, obj *Object) error
	ListManaged(ctx context.Context, resource Resource) ([]*Object, error)
	Delete(ctx context.Context, resource Resource, name string) error
}

// ResourceReport is the outcome of one kind per pass.
type ResourceReport struct {
	Resource  Resource
	Facts     int
	Created   int
	Updated   int
	Unchanged int
	Pruned    int
	Drifted   []string
	Skipped   []string
}

// Controller reconciles facts into projections.
type Controller struct {
	Reader         Reader
	Writer         Writer
	ControllerName string
	Now            func() time.Time
	Logf           func(format string, args ...any)
}

func (c *Controller) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *Controller) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// RunOnce projects every kind once and returns a per-kind report.
//
// It never aborts the whole pass on one bad fact: a single row that cannot be
// projected (for example a release whose publisher tenant went missing) is
// reported and skipped, so the other facts still converge.
func (c *Controller) RunOnce(ctx context.Context) ([]ResourceReport, error) {
	var (
		reports []ResourceReport
		errs    []error
	)

	runtimeTargets, err := c.Reader.RuntimeTargets(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("read runtime_targets: %w", err))
	} else if report, err := c.reconcile(ctx, RuntimeTarget, RenderRuntimeTargets(runtimeTargets)); err != nil {
		errs = append(errs, fmt.Errorf("reconcile %s: %w", RuntimeTarget.Kind, err))
	} else {
		reports = append(reports, report)
	}

	operations, err := c.Reader.Operations(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("read operations: %w", err))
	} else if report, err := c.reconcile(ctx, HnbOperation, RenderOperations(operations)); err != nil {
		errs = append(errs, fmt.Errorf("reconcile %s: %w", HnbOperation.Kind, err))
	} else {
		reports = append(reports, report)
	}

	releases, err := c.Reader.Releases(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("read releases: %w", err))
	} else if report, err := c.reconcileReleases(ctx, releases); err != nil {
		errs = append(errs, fmt.Errorf("reconcile %s: %w", HnbRelease.Kind, err))
	} else {
		reports = append(reports, report)
	}

	policies, err := c.Reader.BackupPolicies(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("read backup_policies: %w", err))
	} else if report, err := c.reconcile(ctx, HnbBackupPolicy, RenderBackupPolicies(policies)); err != nil {
		errs = append(errs, fmt.Errorf("reconcile %s: %w", HnbBackupPolicy.Kind, err))
	} else {
		reports = append(reports, report)
	}

	maintenance, err := c.Reader.MaintenancePolicies(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("read cluster_node_maintenance_policies: %w", err))
	} else if report, err := c.reconcile(ctx, HnbMaintenancePolicy, RenderMaintenancePolicies(maintenance)); err != nil {
		errs = append(errs, fmt.Errorf("reconcile %s: %w", HnbMaintenancePolicy.Kind, err))
	} else {
		reports = append(reports, report)
	}

	return reports, errors.Join(errs...)
}

func (c *Controller) reconcileReleases(ctx context.Context, releases []facts.Release) (ResourceReport, error) {
	digests := map[string]struct{}{}
	for _, r := range releases {
		for _, a := range r.Artifacts {
			digests[a.Digest] = struct{}{}
		}
	}
	verified := map[string]bool{}
	if len(digests) > 0 {
		list := make([]string, 0, len(digests))
		for d := range digests {
			list = append(list, d)
		}
		sort.Strings(list)
		found, err := c.Reader.VerifiedArtifactDigests(ctx, list)
		if err != nil {
			return ResourceReport{Resource: HnbRelease}, err
		}
		verified = found
	}
	return c.reconcile(ctx, HnbRelease, RenderReleases(releases, verified))
}

func (c *Controller) reconcile(ctx context.Context, resource Resource, projections []Projection) (ResourceReport, error) {
	report := ResourceReport{Resource: resource, Facts: len(projections)}

	existing, err := c.Writer.ListManaged(ctx, resource)
	if err != nil {
		return report, fmt.Errorf("list %s: %w", resource.Plural, err)
	}
	live := make(map[string]*Object, len(existing))
	for _, obj := range existing {
		live[obj.Name] = obj
	}

	seen := make(map[string]struct{}, len(projections))
	for _, p := range projections {
		seen[p.Name] = struct{}{}
		if err := p.validate(); err != nil {
			report.Skipped = append(report.Skipped, p.Name+": "+err.Error())
			continue
		}
		outcome, drift, err := c.applyOne(ctx, p, live[p.Name])
		if err != nil {
			return report, fmt.Errorf("%s/%s: %w", resource.Kind, p.Name, err)
		}
		switch outcome {
		case "created":
			report.Created++
		case "updated":
			report.Updated++
		default:
			report.Unchanged++
		}
		if drift != "" {
			report.Drifted = append(report.Drifted, p.Name+": "+drift)
		}
	}

	names := make([]string, 0, len(live))
	for name := range live {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := seen[name]; ok {
			continue
		}
		obj := live[name]
		// Only ever delete what this controller wrote. A same-labelled object
		// whose provenance names another controller is someone else's fact
		// projection, and deleting it would be this controller asserting
		// ownership it does not have.
		if provenanceString(obj.Spec, "controller") != c.ControllerName {
			continue
		}
		if err := c.Writer.Delete(ctx, resource, name); err != nil {
			return report, fmt.Errorf("prune %s/%s: %w", resource.Kind, name, err)
		}
		report.Pruned++
	}
	return report, nil
}

func (c *Controller) applyOne(ctx context.Context, p Projection, existing *Object) (string, string, error) {
	digest, err := Digest(p.Spec)
	if err != nil {
		return "", "", err
	}
	now := c.now()

	prevVersion, prevDigest, prevDriftStart := bookkeeping(existing)
	specInObject := ""
	if existing != nil {
		specInObject = provenanceString(existing.Spec, "digest")
	}

	// A projection records a digest of its own spec. If the content no longer
	// hashes to that recorded value, someone edited the object while the digest
	// kept claiming the old content — the tampering case HARD-006 6.7 exists to
	// catch. Comparing digests alone cannot see this, because the digest field
	// itself is unchanged by such an edit.
	selfConsistent := true
	if existing != nil && specInObject != "" {
		self, err := specSelfDigest(existing.Spec)
		if err != nil {
			return "", "", err
		}
		selfConsistent = self == specInObject
	}

	specChanged := existing == nil || specInObject != digest || !selfConsistent

	version := int64(1)
	if existing != nil {
		version = prevVersion
		if specChanged {
			version = prevVersion + 1
		}
		if version < 1 {
			version = 1
		}
	}

	// Drift means: the object on the cluster does not agree with the fact row,
	// or the controller is not its writer. It is reported, never auto-approved
	// and never turned into an Operation.
	drift := ""
	switch {
	case existing == nil:
	case !selfConsistent:
		drift = "spec content does not match its recorded digest"
	case prevDigest == "":
		drift = "projection existed before this controller wrote it"
	case specInObject != prevDigest && specInObject != digest:
		drift = "spec was written by another field manager"
	}

	obj := &Object{
		Resource:    p.Resource,
		Name:        p.Name,
		Labels:      p.labels(c.ControllerName),
		Annotations: map[string]string{AnnotationKey: AnnotationVal},
		Spec:        cloneMap(p.Spec),
	}
	obj.Spec["provenance"] = map[string]any{
		"controller":        c.ControllerName,
		"factTable":         p.Resource.FactTable,
		"factId":            p.FactID,
		"projectionVersion": version,
		"digest":            digest,
		"projectedAt":       now.Format(time.RFC3339),
	}

	status := cloneMap(p.Status)
	status["projection"] = map[string]any{
		"version":     version,
		"digest":      digest,
		"projectedAt": now.Format(time.RFC3339),
	}
	if drift != "" {
		start := now.Format(time.RFC3339)
		if prevDriftStart != "" {
			start = prevDriftStart
		}
		status["drift"] = map[string]any{
			"detected":        true,
			"reason":          drift,
			"firstDetectedAt": start,
		}
	}
	obj.Status = status

	if existing == nil {
		if err := c.Writer.ApplySpec(ctx, obj); err != nil {
			return "", drift, err
		}
		if err := c.Writer.ApplyStatus(ctx, obj); err != nil {
			return "", drift, err
		}
		return "created", drift, nil
	}

	statusChanged := canonical(statusCore(status)) != canonical(statusCore(existing.Status))

	if specChanged {
		if err := c.Writer.ApplySpec(ctx, obj); err != nil {
			return "", drift, err
		}
	}
	if specChanged || statusChanged {
		if err := c.Writer.ApplyStatus(ctx, obj); err != nil {
			return "", drift, err
		}
		return "updated", drift, nil
	}
	return "unchanged", drift, nil
}

func (p Projection) labels(controller string) map[string]string {
	return map[string]string{
		LabelFactTable: p.Resource.FactTable,
		LabelManagedBy: controller,
	}
}

// validate rejects a fact that cannot satisfy the CRD's required fields. The
// apiserver would reject it too; failing here keeps the error message tied to
// the offending fact row instead of a server response.
func (p Projection) validate() error {
	var missing []string
	require := func(field, value string) {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, field)
		}
	}
	switch p.Resource {
	case RuntimeTarget:
		require("targetId", p.FactID)
		require("tenantId", p.TenantID)
		require("targetType", stringField(p.Spec, "targetType"))
		require("connectionType", stringField(p.Spec, "connectionType"))
		if n, ok := p.Spec["staleThresholdSeconds"].(int64); !ok || n < 1 {
			missing = append(missing, "staleThresholdSeconds")
		}
	case HnbOperation:
		require("operationId", p.FactID)
		require("tenantId", p.TenantID)
		require("operationType", stringField(p.Spec, "operationType"))
		require("idempotencyKey", stringField(p.Spec, "idempotencyKey"))
	case HnbRelease:
		require("releaseId", p.FactID)
		require("productId", stringField(p.Spec, "productId"))
		require("version", stringField(p.Spec, "version"))
		require("manifestDigest", stringField(p.Spec, "manifestDigest"))
		require("releaseStatus", stringField(p.Spec, "releaseStatus"))
	case HnbBackupPolicy:
		require("policyId", p.FactID)
		require("clusterId", stringField(p.Spec, "clusterId"))
		require("tenantId", p.TenantID)
		require("name", stringField(p.Spec, "name"))
		require("policyStatus", stringField(p.Spec, "policyStatus"))
	case HnbMaintenancePolicy:
		require("clusterId", p.FactID)
		require("tenantId", p.TenantID)
		if _, ok := p.Spec["maxUnavailable"]; !ok {
			missing = append(missing, "maxUnavailable")
		}
		if _, ok := p.Spec["drainTimeoutSeconds"]; !ok {
			missing = append(missing, "drainTimeoutSeconds")
		}
		if _, ok := p.Spec["requirePdbAck"]; !ok {
			missing = append(missing, "requirePdbAck")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("fact cannot satisfy required fields: %s", strings.Join(missing, ", "))
	}
	return nil
}

// specSelfDigest hashes an object's spec without its provenance block, which is
// what `provenance.digest` claims to describe. A mismatch means the object's
// content was changed after the controller wrote it.
func specSelfDigest(spec map[string]any) (string, error) {
	stripped := cloneMap(spec)
	delete(stripped, "provenance")
	return Digest(stripped)
}

func bookkeeping(existing *Object) (version int64, digest, driftStart string) {
	if existing == nil {
		return 0, "", ""
	}
	if projection, ok := existing.Status["projection"].(map[string]any); ok {
		version = intField(projection, "version")
		digest = stringField(projection, "digest")
	}
	if drift, ok := existing.Status["drift"].(map[string]any); ok {
		driftStart = stringField(drift, "firstDetectedAt")
	}
	return version, digest, driftStart
}

// statusCore strips controller bookkeeping that legitimately changes every pass,
// so an idle reconcile does not rewrite an object whose content is unchanged.
func statusCore(status map[string]any) map[string]any {
	out := cloneMap(status)
	delete(out, "projection")
	if drift, ok := out["drift"].(map[string]any); ok {
		drift = cloneMap(drift)
		delete(drift, "firstDetectedAt")
		out["drift"] = drift
	}
	return out
}

func provenanceString(spec map[string]any, key string) string {
	provenance, ok := spec["provenance"].(map[string]any)
	if !ok {
		return ""
	}
	return stringField(provenance, key)
}

func stringField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func intField(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	case int:
		return int64(v)
	}
	return 0
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch typed := v.(type) {
		case map[string]any:
			out[k] = cloneMap(typed)
		default:
			out[k] = v
		}
	}
	return out
}
