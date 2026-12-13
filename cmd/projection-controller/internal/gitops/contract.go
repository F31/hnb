// Package gitops renders the GitOps handoff contract described in
// docs/deployment/gitops-handoff.md: one deployment instance (a row of
// `applications`) turned into a digest-pinned bundle that Argo CD or Flux can
// sync.
//
// Three rules shape the contract:
//
//  1. The bundle is derived from facts, never an instruction. Rendering a
//     bundle queues no work; applying it is a delivery-controller decision.
//  2. Every reference is digest-pinned. A tag is not accepted anywhere in the
//     record, because a tag can be repointed after approval.
//  3. A unit without an approved Operation is refused. This is what makes the
//     GitOps path unable to bypass approval (R0 6.7): the refusal is not a
//     convention, it is a validation error.
package gitops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

const (
	// SchemaVersion of the machine-readable handoff record.
	SchemaVersion = "v1"
	// Contract identifies the human-facing contract this record implements.
	Contract = "hnb.io/gitops-handoff/v1alpha1"

	AnnContract       = "hnb.io/gitops-handoff"
	AnnReleaseDigest  = "hnb.io/release-digest"
	AnnBundleDigest   = "hnb.io/bundle-digest"
	AnnTenant         = "hnb.io/tenant"
	AnnApplication    = "hnb.io/application"
	AnnOperation      = "hnb.io/approval-operation"
	AnnApprovedBy     = "hnb.io/approved-by"
	AnnIntent         = "hnb.io/runtime-intent"
	AnnDeliverySource = "hnb.io/delivery-source"

	LabelContract    = "hnb.io/contract"
	LabelTenant      = "hnb.io/tenant"
	LabelApplication = "hnb.io/application"

	DeliverySourceGitOps = "gitops"

	defaultArgoNamespace = "argocd"
	defaultArgoProject   = "default"
	defaultFluxNamespace = "flux-system"
	defaultInterval      = "10m"
	destinationServer    = "https://kubernetes.default.svc"
)

// digestPattern and repositoryPattern are the same shapes `pkg/appstore`
// enforces in DescribeArtifact (lowercase sha256; safe OCI repository path).
// They are repeated here rather than imported so this controller does not take
// the appstore module's dependency graph for two regexes; the handoff test
// asserts the resulting `oci://` reference matches the appstore ref form
// `<host>/<repository>@<digest>`.
var (
	digestPattern     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repositoryPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)
	namePattern       = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
)

// Flavor is the delivery controller the bundle is rendered for.
type Flavor string

const (
	// ArgoCD renders one `argoproj.io/v1alpha1 Application` that pulls the chart
	// straight from the OCI registry.
	ArgoCD Flavor = "argocd"
	// Flux renders an `OCIRepository` plus a `HelmRelease` that references it.
	Flux Flavor = "flux"
)

// ParseFlavor accepts the flavor names used on the command line and in the HTTP
// API, so an unknown value fails loudly instead of silently defaulting.
func ParseFlavor(raw string) (Flavor, error) {
	switch Flavor(strings.ToLower(strings.TrimSpace(raw))) {
	case "", ArgoCD:
		return ArgoCD, nil
	case Flux:
		return Flux, nil
	default:
		return "", fmt.Errorf("unsupported gitops flavor %q (want %q or %q)", raw, ArgoCD, Flux)
	}
}

// Artifact is one pinned artifact of the delivered release.
type Artifact struct {
	Name         string
	Repository   string
	RegistryURL  string
	MediaType    string
	Digest       string
	Purpose      string
	ArtifactType string
	Verified     bool
	Active       bool
	// ChartName is the Helm chart name when the artifact metadata declares one;
	// otherwise the last repository segment is used.
	ChartName string
}

// Unit is one deployment instance ready to be handed off.
type Unit struct {
	ApplicationID   string
	TenantID        string
	Name            string
	Namespace       string
	ReleaseVersion  string
	ReleaseDigest   string
	ReleaseStatus   string
	RuntimeIntentID string
	OperationID     string
	OperationType   string
	ApprovedBy      string
	PlanDigest      string
	Artifacts       []Artifact

	// Placement knobs. Empty values fall back to the defaults recorded in the
	// contract document; they are part of the record so a bundle is reproducible.
	ArgoNamespace string
	ArgoProject   string
	FluxNamespace string
	// SelfHeal is false by default: in a Govern-mode namespace that declares
	// platform-owned workload fields, self-heal would revert those fields and
	// turn the ownership partition into a fight (PROV-012).
	SelfHeal bool
}

// Object is one rendered Kubernetes object of the bundle.
type Object struct {
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
	Body       map[string]any
}

// Refusal is the validation error of a unit that must not be handed off.
type Refusal struct {
	ApplicationID string
	Reasons       []string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("handoff refused for application %s: %s", r.ApplicationID, strings.Join(r.Reasons, "; "))
}

// Bundle is the rendered handoff of one unit.
type Bundle struct {
	Flavor  Flavor
	Record  Record
	Digest  string
	Objects []Object
}

// Record is the machine-readable half of the bundle. It is what a drift checker
// reads back: the objects are rendered deterministically from it.
type Record struct {
	SchemaVersion string        `json:"schemaVersion"`
	Contract      string        `json:"contract"`
	Flavor        string        `json:"flavor"`
	Unit          UnitRef       `json:"unit"`
	Release       ReleaseRef    `json:"release"`
	Approval      Approval      `json:"approval"`
	Delivery      Delivery      `json:"delivery"`
	Ownership     Ownership     `json:"ownership"`
	Artifacts     []ArtifactRef `json:"artifacts"`
	Objects       []ObjectRef   `json:"objects"`
	Digest        string        `json:"digest,omitempty"`
}

type UnitRef struct {
	ApplicationID string `json:"applicationId"`
	TenantID      string `json:"tenantId"`
	Name          string `json:"name"`
	Namespace     string `json:"namespace"`
}

type ReleaseRef struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
	Status  string `json:"status"`
}

type Approval struct {
	RuntimeIntentID string `json:"runtimeIntentId,omitempty"`
	OperationID     string `json:"operationId"`
	OperationType   string `json:"operationType,omitempty"`
	ApprovedBy      string `json:"approvedBy"`
	PlanDigest      string `json:"planDigest,omitempty"`
}

// Delivery describes the pinned chart the delivery controller will sync.
type Delivery struct {
	Chart          string `json:"chart"`
	OCIRef         string `json:"ociRef"`
	Repository     string `json:"repository"`
	Digest         string `json:"digest"`
	MediaType      string `json:"mediaType,omitempty"`
	ArgoNamespace  string `json:"argoNamespace,omitempty"`
	ArgoProject    string `json:"argoProject,omitempty"`
	FluxNamespace  string `json:"fluxNamespace,omitempty"`
	SyncInterval   string `json:"syncInterval"`
	SelfHeal       bool   `json:"selfHeal"`
	DestinationNS  string `json:"destinationNamespace"`
	CreateNS       bool   `json:"createNamespace"`
	DeliverySource string `json:"deliverySource"`
}

// Ownership records the PROV-012 partition the bundle relies on. It states who
// writes what, so "the platform did not bypass GitOps" and "GitOps did not
// bypass the platform" are both checkable from the record alone.
type Ownership struct {
	ClusterObjects string `json:"clusterObjects"`
	PlatformFacts  string `json:"platformFacts"`
	Note           string `json:"note"`
}

type ArtifactRef struct {
	Name               string `json:"name"`
	Digest             string `json:"digest"`
	Purpose            string `json:"purpose"`
	ArtifactType       string `json:"artifactType"`
	VerificationStatus string `json:"verificationStatus"`
	LifecycleState     string `json:"lifecycleState"`
}

type ObjectRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
}

// DigestOf returns the content digest of a record, ignoring its own digest
// field so the value is not self-referential.
func DigestOf(record Record) string {
	payload := record
	payload.Digest = ""
	raw, err := json.Marshal(payload)
	if err != nil {
		// Every field is a string or bool, so this cannot fail; returning a
		// marker keeps the signature free of an impossible error path while
		// never silently producing a plausible digest.
		return "sha256:unmarshalable"
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Verify recomputes the record digest. It is the check a consumer runs before
// trusting a bundle it did not render itself.
func (r Record) Verify() error {
	if r.Digest == "" {
		return fmt.Errorf("record has no digest")
	}
	if got := DigestOf(r); got != r.Digest {
		return fmt.Errorf("record digest mismatch: recorded %s, computed %s", r.Digest, got)
	}
	return nil
}

// ApplicationName is the object name of the bundle: `<tenantShort>-<appName>`.
// Uniqueness rests on (tenant, name); BuildUnits refuses two units that would
// collide, because two Applications with one name silently sync one workload.
func ApplicationName(unit Unit) string {
	prefix := shortTenant(unit.TenantID)
	name := sanitize(unit.Name)
	if prefix == "" {
		prefix = "t"
	}
	if name == "" {
		name = "app"
	}
	full := prefix + "-" + name
	if len(full) > 253 {
		full = strings.Trim(full[:253], "-")
	}
	return strings.Trim(full, "-.")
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

func sanitize(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '.', r == '_':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// BuildUnits maps application rows to units and refuses the ones the contract
// cannot describe. Refusals are returned per application instead of aborting the
// whole batch, so one bad row does not hide the others.
func BuildUnits(apps []facts.Application) ([]Unit, map[string][]string) {
	units := make([]Unit, 0, len(apps))
	refused := map[string][]string{}
	seen := map[string]string{}

	for _, app := range apps {
		unit := UnitFrom(app)
		name := ApplicationName(unit)
		if other, ok := seen[name]; ok && other != unit.ApplicationID {
			refused[unit.ApplicationID] = append(refused[unit.ApplicationID],
				fmt.Sprintf("object name %q already used by application %s", name, other))
			continue
		}
		seen[name] = unit.ApplicationID
		units = append(units, unit)
	}

	sort.Slice(units, func(i, j int) bool { return units[i].ApplicationID < units[j].ApplicationID })
	return units, refused
}

// UnitFrom maps one application row to a unit. It is exported so the handoff
// endpoint renders a single requested application through exactly the same
// mapping the batch builder uses.
func UnitFrom(app facts.Application) Unit {
	unit := Unit{
		ApplicationID:   app.ID,
		TenantID:        app.TenantID,
		Name:            app.Name,
		Namespace:       app.Namespace,
		ReleaseVersion:  app.ReleaseVersion,
		ReleaseDigest:   app.ReleaseDigest,
		ReleaseStatus:   app.ReleaseStatus,
		RuntimeIntentID: app.RuntimeIntentID,
		OperationID:     app.OperationID,
		OperationType:   app.OperationType,
		ApprovedBy:      app.ApprovedBy,
		PlanDigest:      app.PlanDigest,
	}
	for _, a := range app.Artifacts {
		unit.Artifacts = append(unit.Artifacts, Artifact{
			Name:         a.Name,
			Repository:   a.Repository,
			RegistryURL:  a.RegistryURL,
			MediaType:    a.MediaType,
			Digest:       a.Digest,
			Purpose:      a.Purpose,
			ArtifactType: a.ArtifactType,
			Verified:     a.VerificationStatus == "verified",
			Active:       a.LifecycleState == "active",
			ChartName:    a.ChartName,
		})
	}
	return unit
}

func refuse(u Unit) []string {
	var reasons []string

	if strings.TrimSpace(u.ApplicationID) == "" {
		reasons = append(reasons, "applicationId is required")
	}
	if strings.TrimSpace(u.TenantID) == "" {
		reasons = append(reasons, "tenantId is required: the bundle is tenant-scoped")
	}
	if strings.TrimSpace(u.Namespace) == "" {
		reasons = append(reasons, "namespace is required: a handoff without a destination cannot be applied")
	}
	if !namePattern.MatchString(ApplicationName(u)) {
		reasons = append(reasons, fmt.Sprintf("derived object name %q is not a DNS-1123 label", ApplicationName(u)))
	}
	if u.ReleaseStatus != "published" {
		reasons = append(reasons, fmt.Sprintf("release status is %q; only a published release can be handed off", u.ReleaseStatus))
	}
	if !digestPattern.MatchString(u.ReleaseDigest) {
		reasons = append(reasons, fmt.Sprintf("release digest %q is not a lowercase sha256 digest", u.ReleaseDigest))
	}
	if strings.TrimSpace(u.OperationID) == "" || strings.TrimSpace(u.ApprovedBy) == "" {
		// This is the anti-bypass clause: without an approving Operation there is
		// nothing to hand off, so a GitOps-only deployment path cannot exist.
		reasons = append(reasons, "approval is missing: handoff requires an approved Operation (operation_id + approved_by)")
	}

	charts := chartArtifacts(u.Artifacts)
	switch len(charts) {
	case 0:
		reasons = append(reasons, "no helm_chart artifact: v1alpha1 delivers a Helm chart over OCI")
	case 1:
		chart := charts[0]
		if !digestPattern.MatchString(chart.Digest) {
			reasons = append(reasons, fmt.Sprintf("chart digest %q is not a lowercase sha256 digest", chart.Digest))
		}
		if !repositoryPattern.MatchString(strings.Trim(chart.Repository, "/")) {
			reasons = append(reasons, fmt.Sprintf("chart repository %q is not a safe OCI repository path", chart.Repository))
		}
		if strings.TrimSpace(chart.RegistryURL) == "" {
			reasons = append(reasons, "chart artifact has no registry URL: a GitOps handoff must name its registry")
		}
		if !chart.Verified {
			reasons = append(reasons, "chart artifact is not verified: an unverified digest is not handoff material")
		}
		if !chart.Active {
			reasons = append(reasons, "chart artifact is not active")
		}
	default:
		reasons = append(reasons, fmt.Sprintf("%d helm_chart artifacts: v1alpha1 delivers exactly one chart", len(charts)))
	}

	for _, a := range u.Artifacts {
		if !digestPattern.MatchString(a.Digest) {
			reasons = append(reasons, fmt.Sprintf("artifact %q digest %q is not a lowercase sha256 digest", a.Name, a.Digest))
		}
	}
	return reasons
}

func chartArtifacts(artifacts []Artifact) []Artifact {
	var out []Artifact
	for _, a := range artifacts {
		if a.ArtifactType == "helm_chart" {
			out = append(out, a)
		}
	}
	return out
}
