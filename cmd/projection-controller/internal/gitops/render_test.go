package gitops

import (
	"strings"
	"testing"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

const (
	digestChart = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	digestImage = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	digestRel   = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
)

func fixtureUnit() Unit {
	return Unit{
		ApplicationID:   "6f1cf2aa-1111-4c1d-9d5e-000000000001",
		TenantID:        "tenant-alpha",
		Name:            "warehouse",
		Namespace:       "tenant-alpha-warehouse",
		ReleaseVersion:  "1.4.2",
		ReleaseDigest:   digestRel,
		ReleaseStatus:   "published",
		RuntimeIntentID: "6f1cf2aa-2222-4c1d-9d5e-000000000002",
		OperationID:     "6f1cf2aa-3333-4c1d-9d5e-000000000003",
		OperationType:   "deploy",
		ApprovedBy:      "ops@example.com",
		PlanDigest:      "sha256:4444444444444444444444444444444444444444444444444444444444444444",
		Artifacts: []Artifact{
			{
				Name: "warehouse-chart", Repository: "hnb/warehouse", RegistryURL: "https://registry.example.com",
				MediaType: "application/vnd.oci.image.manifest.v1+json", Digest: digestChart,
				Purpose: "runtime", ArtifactType: "helm_chart", Verified: true, Active: true, ChartName: "warehouse",
			},
			{
				Name: "warehouse-image", Repository: "hnb/warehouse-image", RegistryURL: "https://registry.example.com",
				MediaType: "application/vnd.oci.image.manifest.v1+json", Digest: digestImage,
				Purpose: "runtime", ArtifactType: "oci_image", Verified: true, Active: true,
			},
		},
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	for _, flavor := range []Flavor{ArgoCD, Flux} {
		first, err := Render(fixtureUnit(), flavor)
		if err != nil {
			t.Fatalf("%s: render: %v", flavor, err)
		}
		second, err := Render(fixtureUnit(), flavor)
		if err != nil {
			t.Fatalf("%s: render again: %v", flavor, err)
		}
		a, err := first.YAML()
		if err != nil {
			t.Fatalf("%s: marshal: %v", flavor, err)
		}
		b, err := second.YAML()
		if err != nil {
			t.Fatalf("%s: marshal again: %v", flavor, err)
		}
		if string(a) != string(b) {
			t.Fatalf("%s: two renders of the same unit differ:\n%s\n---\n%s", flavor, a, b)
		}
		if first.Digest != second.Digest {
			t.Fatalf("%s: digest is not stable: %s vs %s", flavor, first.Digest, second.Digest)
		}
		if err := first.Record.Verify(); err != nil {
			t.Fatalf("%s: record does not verify: %v", flavor, err)
		}
	}
}

func TestDigestCoversApprovalAndDelivery(t *testing.T) {
	base, err := Render(fixtureUnit(), ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	approvalChanged := fixtureUnit()
	approvalChanged.ApprovedBy = "other@example.com"
	approved, err := Render(approvalChanged, ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if approved.Digest == base.Digest {
		t.Fatal("changing the approver must change the bundle digest, otherwise the digest does not bind the approval")
	}

	chartChanged := fixtureUnit()
	chartChanged.Artifacts[0].Digest = "sha256:5555555555555555555555555555555555555555555555555555555555555555"
	repinned, err := Render(chartChanged, ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if repinned.Digest == base.Digest {
		t.Fatal("re-pinning the chart must change the bundle digest")
	}
}

func TestRefusesUnapprovedDeployment(t *testing.T) {
	cases := map[string]func(*Unit){
		"no operation": func(u *Unit) { u.OperationID = "" },
		"no approver":  func(u *Unit) { u.ApprovedBy = "" },
	}
	for name, mutate := range cases {
		u := fixtureUnit()
		mutate(&u)
		_, err := Render(u, ArgoCD)
		if err == nil {
			t.Fatalf("%s: rendering an unapproved deployment must fail", name)
		}
		refusal, ok := err.(*Refusal)
		if !ok {
			t.Fatalf("%s: want *Refusal, got %T: %v", name, err, err)
		}
		if !containsReason(refusal.Reasons, "approved Operation") {
			t.Fatalf("%s: refusal does not mention the approval requirement: %v", name, refusal.Reasons)
		}
	}
}

func TestRefusesUnverifiedOrUnpinnedChart(t *testing.T) {
	cases := map[string]struct {
		mutate func(*Unit)
		reason string
	}{
		"unverified chart": {
			mutate: func(u *Unit) { u.Artifacts[0].Verified = false },
			reason: "not verified",
		},
		"tag instead of digest": {
			mutate: func(u *Unit) { u.Artifacts[0].Digest = "1.4.2" },
			reason: "sha256",
		},
		"no chart": {
			mutate: func(u *Unit) { u.Artifacts[0].ArtifactType = "oci_image" },
			reason: "helm_chart",
		},
		"two charts": {
			mutate: func(u *Unit) {
				second := u.Artifacts[0]
				second.Name = "second-chart"
				second.Digest = "sha256:6666666666666666666666666666666666666666666666666666666666666666"
				u.Artifacts = append(u.Artifacts, second)
			},
			reason: "exactly one chart",
		},
		"no destination": {
			mutate: func(u *Unit) { u.Namespace = "" },
			reason: "destination",
		},
	}
	for name, tc := range cases {
		u := fixtureUnit()
		tc.mutate(&u)
		_, err := Render(u, ArgoCD)
		if err == nil {
			t.Fatalf("%s: rendering must fail", name)
		}
		refusal, ok := err.(*Refusal)
		if !ok {
			t.Fatalf("%s: want *Refusal, got %T: %v", name, err, err)
		}
		if !containsReason(refusal.Reasons, tc.reason) {
			t.Fatalf("%s: reasons %v do not mention %q", name, refusal.Reasons, tc.reason)
		}
	}
}

func TestArgoRevisionIsTheChartDigest(t *testing.T) {
	bundle, err := Render(fixtureUnit(), ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	source := bundle.Objects[0].Body["spec"].(map[string]any)["source"].(map[string]any)
	if got := source["targetRevision"]; got != digestChart {
		t.Fatalf("targetRevision = %v, want the chart digest %s", got, digestChart)
	}
	if got := source["repoURL"]; got != "oci://registry.example.com/hnb/warehouse@"+digestChart {
		t.Fatalf("repoURL = %v", got)
	}
	// A tag anywhere in the revision field would let a re-push change what is
	// deployed after approval, so the digest must be the whole value.
	if strings.Contains(source["targetRevision"].(string), ":") == false {
		t.Fatal("targetRevision is not a digest")
	}
}

func TestFluxBundlePinsDigestAndReferencesIt(t *testing.T) {
	bundle, err := Render(fixtureUnit(), Flux)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(bundle.Objects) != 2 {
		t.Fatalf("flux bundle has %d objects, want OCIRepository + HelmRelease", len(bundle.Objects))
	}
	oci, release := bundle.Objects[0], bundle.Objects[1]
	if oci.Kind != "OCIRepository" || release.Kind != "HelmRelease" {
		t.Fatalf("unexpected kinds: %s, %s", oci.Kind, release.Kind)
	}
	ref := oci.Body["spec"].(map[string]any)["ref"].(map[string]any)
	if ref["digest"] != digestChart {
		t.Fatalf("OCIRepository ref.digest = %v, want %s", ref["digest"], digestChart)
	}
	chartRef := release.Body["spec"].(map[string]any)["chartRef"].(map[string]any)
	if chartRef["kind"] != "OCIRepository" || chartRef["name"] != oci.Name {
		t.Fatalf("HelmRelease chartRef = %v, want OCIRepository/%s", chartRef, oci.Name)
	}
}

func TestRecordOwnershipIsExplicit(t *testing.T) {
	bundle, err := Render(fixtureUnit(), ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if bundle.Record.Ownership.ClusterObjects != DeliverySourceGitOps {
		t.Fatalf("cluster objects must be owned by the delivery controller, got %q", bundle.Record.Ownership.ClusterObjects)
	}
	if bundle.Record.Ownership.PlatformFacts != "hnb" {
		t.Fatalf("platform facts must stay with hnb, got %q", bundle.Record.Ownership.PlatformFacts)
	}
	if bundle.Record.Delivery.SelfHeal {
		t.Fatal("selfHeal must default to false")
	}
}

func TestBuildUnitsRefusesDuplicateObjectNames(t *testing.T) {
	row := facts.Application{
		ID: "id-1", TenantID: "tenant-alpha", Name: "warehouse", Namespace: "ns-a",
		ReleaseVersion: "1.0.0", ReleaseDigest: digestRel, ReleaseStatus: "published",
		OperationID: "op-1", ApprovedBy: "ops@example.com",
		Artifacts: []facts.DeployedArtifact{{
			Name: "chart", Repository: "hnb/warehouse", RegistryURL: "https://registry.example.com",
			Digest: digestChart, ArtifactType: "helm_chart", VerificationStatus: "verified", LifecycleState: "active",
		}},
	}
	second := row
	second.ID = "id-2"

	units, refused := BuildUnits([]facts.Application{row, second})
	if len(units) != 1 {
		t.Fatalf("kept %d units, want 1 (the second collides on tenant+name)", len(units))
	}
	reasons := refused["id-2"]
	if len(reasons) == 0 || !containsReason(reasons, "already used") {
		t.Fatalf("collision was not reported: %v", refused)
	}
}

func containsReason(reasons []string, needle string) bool {
	for _, r := range reasons {
		if strings.Contains(r, needle) {
			return true
		}
	}
	return false
}
