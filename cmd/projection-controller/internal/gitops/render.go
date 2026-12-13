package gitops

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

// Render turns one unit into a bundle for the requested delivery controller.
// It is pure: no cluster call, no database read, no clock. Two calls with the
// same unit and flavor produce byte-identical YAML, which is what makes the
// bundle digest meaningful.
func Render(u Unit, flavor Flavor) (Bundle, error) {
	if reasons := refuse(u); len(reasons) > 0 {
		return Bundle{}, &Refusal{ApplicationID: u.ApplicationID, Reasons: reasons}
	}
	chart := chartArtifacts(u.Artifacts)[0]

	ref, err := ociRef(chart)
	if err != nil {
		return Bundle{}, &Refusal{ApplicationID: u.ApplicationID, Reasons: []string{err.Error()}}
	}

	name := ApplicationName(u)
	argoNS := firstNonEmpty(u.ArgoNamespace, defaultArgoNamespace)
	argoProject := firstNonEmpty(u.ArgoProject, defaultArgoProject)
	fluxNS := firstNonEmpty(u.FluxNamespace, defaultFluxNamespace)
	chartName := firstNonEmpty(chart.ChartName, lastSegment(chart.Repository), chart.Name)

	record := Record{
		SchemaVersion: SchemaVersion,
		Contract:      Contract,
		Flavor:        string(flavor),
		Unit: UnitRef{
			ApplicationID: u.ApplicationID,
			TenantID:      u.TenantID,
			Name:          u.Name,
			Namespace:     u.Namespace,
		},
		Release: ReleaseRef{
			Version: u.ReleaseVersion,
			Digest:  u.ReleaseDigest,
			Status:  u.ReleaseStatus,
		},
		Approval: Approval{
			RuntimeIntentID: u.RuntimeIntentID,
			OperationID:     u.OperationID,
			OperationType:   u.OperationType,
			ApprovedBy:      u.ApprovedBy,
			PlanDigest:      u.PlanDigest,
		},
		Delivery: Delivery{
			Chart:          chartName,
			OCIRef:         ref,
			Repository:     strings.Trim(chart.Repository, "/"),
			Digest:         chart.Digest,
			MediaType:      chart.MediaType,
			ArgoNamespace:  argoNS,
			ArgoProject:    argoProject,
			FluxNamespace:  fluxNS,
			SyncInterval:   defaultInterval,
			SelfHeal:       u.SelfHeal,
			DestinationNS:  u.Namespace,
			CreateNS:       true,
			DeliverySource: DeliverySourceGitOps,
		},
		Ownership: ownership(u),
		Artifacts: artifactRefs(u.Artifacts),
		Objects:   objectRefs(flavor, name, u, argoNS, fluxNS),
	}
	record.Digest = DigestOf(record)

	var objects []Object
	switch flavor {
	case Flux:
		objects = fluxObjects(u, record, name, chartName, ref, chart.Digest, fluxNS)
	default:
		objects = argoObjects(u, record, name, chartName, ref, argoNS, argoProject)
	}

	return Bundle{Flavor: flavor, Record: record, Digest: record.Digest, Objects: objects}, nil
}

// YAML renders the bundle as a multi-document stream: the object documents
// first, then the record, so `kubectl apply -f` on the stream applies the
// workload declarations and the record stays readable at the end.
func (b Bundle) YAML() ([]byte, error) {
	var sb strings.Builder
	for _, obj := range b.Objects {
		raw, err := yaml.Marshal(obj.Body)
		if err != nil {
			return nil, fmt.Errorf("marshal %s %s: %w", obj.Kind, obj.Name, err)
		}
		sb.WriteString("---\n")
		sb.Write(raw)
	}
	record, err := yaml.Marshal(b.Record)
	if err != nil {
		return nil, fmt.Errorf("marshal handoff record: %w", err)
	}
	sb.WriteString("---\n# hnb.io/gitops-handoff record; digest covers this document only.\n")
	sb.Write(record)
	return []byte(sb.String()), nil
}

func ownership(u Unit) Ownership {
	note := "cluster objects rendered from the chart are owned by the delivery controller; approval and projection facts stay in PostgreSQL and the platform CRDs"
	if u.SelfHeal {
		note += "; selfHeal is on, so any field declared platform-owned in a Govern-mode namespace would be reverted by sync (PROV-012)"
	}
	return Ownership{
		ClusterObjects: DeliverySourceGitOps,
		PlatformFacts:  "hnb",
		Note:           note,
	}
}

func objectRefs(flavor Flavor, name string, u Unit, argoNS, fluxNS string) []ObjectRef {
	if flavor == Flux {
		return []ObjectRef{
			{APIVersion: "source.toolkit.fluxcd.io/v1", Kind: "OCIRepository", Namespace: fluxNS, Name: name},
			{APIVersion: "helm.toolkit.fluxcd.io/v2", Kind: "HelmRelease", Namespace: fluxNS, Name: name},
		}
	}
	return []ObjectRef{
		{APIVersion: "argoproj.io/v1alpha1", Kind: "Application", Namespace: argoNS, Name: name},
	}
}

func argoObjects(u Unit, record Record, name, chartName, ref, argoNS, project string) []Object {
	body := map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "Application",
		"metadata": map[string]any{
			"name":        name,
			"namespace":   argoNS,
			"labels":      labels(u, record),
			"annotations": annotations(u, record),
		},
		"spec": map[string]any{
			"project": project,
			"source": map[string]any{
				"repoURL":        ref,
				"chart":          chartName,
				"targetRevision": record.Delivery.Digest,
				"helm":           map[string]any{"releaseName": name},
			},
			"destination": map[string]any{
				"server":    destinationServer,
				"namespace": u.Namespace,
			},
			"syncPolicy": map[string]any{
				"automated":   map[string]any{"prune": true, "selfHeal": u.SelfHeal},
				"syncOptions": []any{"CreateNamespace=true"},
			},
		},
	}
	return []Object{{APIVersion: "argoproj.io/v1alpha1", Kind: "Application", Namespace: argoNS, Name: name, Body: body}}
}

func fluxObjects(u Unit, record Record, name, chartName, ref, digest, fluxNS string) []Object {
	oci := map[string]any{
		"apiVersion": "source.toolkit.fluxcd.io/v1",
		"kind":       "OCIRepository",
		"metadata": map[string]any{
			"name":        name,
			"namespace":   fluxNS,
			"labels":      labels(u, record),
			"annotations": annotations(u, record),
		},
		"spec": map[string]any{
			"url":      ref,
			"ref":      map[string]any{"digest": digest},
			"interval": defaultInterval,
		},
	}

	release := map[string]any{
		"apiVersion": "helm.toolkit.fluxcd.io/v2",
		"kind":       "HelmRelease",
		"metadata": map[string]any{
			"name":        name,
			"namespace":   fluxNS,
			"labels":      labels(u, record),
			"annotations": annotations(u, record),
		},
		"spec": map[string]any{
			"interval":        defaultInterval,
			"chartRef":        map[string]any{"kind": "OCIRepository", "name": name, "namespace": fluxNS},
			"targetNamespace": u.Namespace,
			"install":         map[string]any{"createNamespace": true},
			"upgrade":         map[string]any{"cleanupOnFail": true},
		},
	}

	return []Object{
		{APIVersion: "source.toolkit.fluxcd.io/v1", Kind: "OCIRepository", Namespace: fluxNS, Name: name, Body: oci},
		{APIVersion: "helm.toolkit.fluxcd.io/v2", Kind: "HelmRelease", Namespace: fluxNS, Name: name, Body: release},
	}
}

func labels(u Unit, record Record) map[string]any {
	return map[string]any{
		LabelContract:                  "gitops-handoff",
		LabelTenant:                    u.TenantID,
		LabelApplication:               u.ApplicationID,
		"app.kubernetes.io/managed-by": "hnb-gitops-handoff",
	}
}

func annotations(u Unit, record Record) map[string]any {
	return map[string]any{
		AnnContract:       Contract,
		AnnReleaseDigest:  record.Release.Digest,
		AnnBundleDigest:   record.Digest,
		AnnTenant:         u.TenantID,
		AnnApplication:    u.ApplicationID,
		AnnOperation:      record.Approval.OperationID,
		AnnApprovedBy:     record.Approval.ApprovedBy,
		AnnIntent:         record.Approval.RuntimeIntentID,
		AnnDeliverySource: DeliverySourceGitOps,
	}
}

// artifactRefs lists every pinned artifact of the release, including the ones
// the delivery controller does not consume directly: the chart's values may
// reference them, and a handoff that hides part of the release cannot be audited.
func artifactRefs(artifacts []Artifact) []ArtifactRef {
	out := make([]ArtifactRef, 0, len(artifacts))
	for _, a := range artifacts {
		verification := "pending"
		if a.Verified {
			verification = "verified"
		}
		lifecycle := "active"
		if !a.Active {
			lifecycle = "inactive"
		}
		out = append(out, ArtifactRef{
			Name:               a.Name,
			Digest:             a.Digest,
			Purpose:            a.Purpose,
			ArtifactType:       a.ArtifactType,
			VerificationStatus: verification,
			LifecycleState:     lifecycle,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Digest < out[j].Digest
	})
	return out
}

func ociRef(chart Artifact) (string, error) {
	registry := strings.TrimSpace(chart.RegistryURL)
	parsed, err := url.Parse(registry)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("chart registry URL %q is not a usable OCI registry", chart.RegistryURL)
	}
	if parsed.Scheme != "" && parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", fmt.Errorf("chart registry URL %q must be http(s) or host-only", chart.RegistryURL)
	}
	return "oci://" + parsed.Host + "/" + strings.Trim(chart.Repository, "/") + "@" + chart.Digest, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func lastSegment(repository string) string {
	parts := strings.Split(strings.Trim(repository, "/"), "/")
	return parts[len(parts)-1]
}
