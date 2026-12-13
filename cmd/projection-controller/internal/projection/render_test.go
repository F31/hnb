package projection

import (
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

func timeAt(t *testing.T, value string) *time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse %q: %v", value, err)
	}
	return &parsed
}

func int64p(v int64) *int64 { return &v }

const (
	uuidA = "6f1cf2aa-1111-4c1d-9d5e-000000000001"
	uuidB = "6f1cf2aa-2222-4c1d-9d5e-000000000002"
	uuidC = "6f1cf2aa-3333-4c1d-9d5e-000000000003"
)

func sampleTarget(t *testing.T) facts.RuntimeTarget {
	t.Helper()
	return facts.RuntimeTarget{
		ID:                    uuidA,
		TenantID:              "tenant-acme",
		Name:                  "prod-east",
		DisplayName:           "Prod East",
		TargetType:            "kubernetes",
		ConnectionType:        "agent",
		ConnectionEndpoint:    "wss://agent.example",
		Status:                "online",
		Labels:                map[string]string{"env": "prod"},
		ObservedAt:            timeAt(t, "2026-12-11T10:00:00Z"),
		StaleThresholdSeconds: 300,
		IsActive:              true,
		Distribution:          "standard",
		LifecycleState:        "ACTIVE",
		HealthState:           "HEALTHY",
		ConnectivityState:     "CONNECTED",
		FreshnessState:        "FRESH",
		LastKnownStateAt:      timeAt(t, "2026-12-11T10:00:00Z"),
		ObservationSource:     "agent",
		ObservationGeneration: int64p(7),
		ObservationRevision:   int64p(3),
		CredentialRef:         &facts.CredentialRef{Provider: "vault", Scope: "tenant-acme", Name: "prod-east", Version: "3"},
	}
}

func TestObjectName(t *testing.T) {
	cases := []struct {
		tenant string
		fact   string
		want   string
	}{
		{"tenant-acme", uuidA, "tenant-a-" + uuidA},
		{"Tenant_Acme", uuidA, "tenant-a-" + uuidA},
		{"", uuidA, "t-" + uuidA},
		{"   ", uuidA, "t-" + uuidA},
		{"short", uuidA, "short-" + uuidA},
	}
	for _, tc := range cases {
		got := ObjectName(tc.tenant, tc.fact)
		if got != tc.want {
			t.Errorf("ObjectName(%q) = %q, want %q", tc.tenant, got, tc.want)
		}
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Errorf("ObjectName(%q) = %q has a leading or trailing dash", tc.tenant, got)
		}
	}
}

func TestDigestIsStableAndOrderIndependent(t *testing.T) {
	first := map[string]any{"a": "1", "b": map[string]any{"x": "2", "y": "3"}}
	second := map[string]any{"b": map[string]any{"y": "3", "x": "2"}, "a": "1"}

	d1, err := Digest(first)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	d2, err := Digest(second)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if d1 != d2 {
		t.Fatalf("digest depends on map iteration order: %s != %s", d1, d2)
	}
	if !strings.HasPrefix(d1, "sha256:") || len(d1) != len("sha256:")+64 {
		t.Fatalf("unexpected digest shape %q", d1)
	}

	third, err := Digest(map[string]any{"a": "1", "b": map[string]any{"x": "2", "y": "4"}})
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if third == d1 {
		t.Fatal("a changed payload produced the same digest")
	}
}

func TestRenderRuntimeTarget(t *testing.T) {
	rendered := RenderRuntimeTargets([]facts.RuntimeTarget{sampleTarget(t)})
	if len(rendered) != 1 {
		t.Fatalf("expected 1 projection, got %d", len(rendered))
	}
	p := rendered[0]
	if p.Resource != RuntimeTarget {
		t.Fatalf("unexpected resource %+v", p.Resource)
	}
	if p.Name != "tenant-a-"+uuidA {
		t.Errorf("unexpected name %q", p.Name)
	}
	if got := p.Spec["targetKind"]; got != "KubernetesTarget" {
		t.Errorf("targetKind = %v, want KubernetesTarget", got)
	}
	if got := p.Spec["staleThresholdSeconds"]; got != int64(300) {
		t.Errorf("staleThresholdSeconds = %v", got)
	}
	if _, ok := p.Spec["provenance"]; ok {
		t.Error("render must not set provenance; the controller adds it")
	}

	observed, ok := p.Status["observed"].(map[string]any)
	if !ok {
		t.Fatalf("status.observed missing: %v", p.Status)
	}
	for _, key := range []string{"targetStatus", "lifecycleState", "healthState", "connectivityState", "freshnessState"} {
		if observed[key] == "" {
			t.Errorf("status.observed.%s is empty", key)
		}
	}
	if observed["isActive"] != true {
		t.Errorf("isActive = %v", observed["isActive"])
	}
	if observed["observationGeneration"] != int64(7) || observed["observationRevision"] != int64(3) {
		t.Errorf("observation generation/revision not projected: %v", observed)
	}
	if observed["observedAt"] != "2026-12-11T10:00:00Z" {
		t.Errorf("observedAt = %v", observed["observedAt"])
	}
}

func TestRenderRuntimeTargetOmitsEmptyOptionalFields(t *testing.T) {
	target := sampleTarget(t)
	target.EdgeType = ""
	target.CredentialRef = nil
	target.DisplayName = ""
	target.ProjectID = ""

	p := RenderRuntimeTargets([]facts.RuntimeTarget{target})[0]
	for _, key := range []string{"edgeType", "credentialRef", "displayName", "projectId"} {
		if _, ok := p.Spec[key]; ok {
			t.Errorf("empty field %q must be omitted, got %v", key, p.Spec[key])
		}
	}
}

func TestTargetKindOnlyForKnownTypes(t *testing.T) {
	if got := targetKind("edge_runtime"); got != "EdgeRuntimeTarget" {
		t.Errorf("edge_runtime -> %q", got)
	}
	for _, other := range []string{"container_engine", "external_service", ""} {
		if got := targetKind(other); got != "" {
			t.Errorf("%q must not derive a targetKind, got %q", other, got)
		}
	}
}

func TestRenderOperation(t *testing.T) {
	op := facts.Operation{
		ID:               uuidA,
		TenantID:         "tenant-acme",
		OperationType:    "deploy",
		Status:           "in_progress",
		StatusReason:     "step 2 running",
		InitiatedBy:      "user:alice",
		ApprovedBy:       "user:bob",
		CorrelationID:    "corr-1",
		IdempotencyKey:   "idem-1",
		PlanDigest:       "sha256:abc",
		TotalSteps:       3,
		CompletedSteps:   2,
		FailedSteps:      0,
		Version:          5,
		TargetClusterIDs: []string{"c1", "c2"},
		CreatedAt:        *timeAt(t, "2026-12-11T09:00:00Z"),
		UpdatedAt:        *timeAt(t, "2026-12-11T09:30:00Z"),
		StartedAt:        timeAt(t, "2026-12-11T09:01:00Z"),
		Intent: &facts.Intent{
			ID:             "intent-1",
			SemanticDigest: "sha256:def",
			Kind:           "DeployApplication",
			Action:         "create",
			AcceptedStatus: "accepted",
			CorrelationID:  "corr-1",
		},
		Steps: []facts.Step{
			{ID: "s1", Name: "prepare", Status: "succeeded", MaxRetries: 3},
			{ID: "s2", Name: "apply", Status: "running", DependsOn: []string{"s1"}, MaxRetries: 2},
		},
	}

	p := RenderOperations([]facts.Operation{op})[0]

	if p.Spec["approvedBy"] != "user:bob" {
		t.Errorf("approvedBy = %v", p.Spec["approvedBy"])
	}
	intent, ok := p.Spec["intentRef"].(map[string]any)
	if !ok {
		t.Fatalf("intentRef missing: %v", p.Spec)
	}
	if intent["acceptedStatus"] != "accepted" || intent["action"] != "create" {
		t.Errorf("intentRef = %v", intent)
	}
	if _, ok := p.Spec["steps"]; ok {
		t.Error("steps belong in status, not spec")
	}

	progress := p.Status["progress"].(map[string]any)
	if progress["summary"] != "2/3" {
		t.Errorf("progress summary = %v", progress["summary"])
	}
	steps, ok := p.Status["steps"].([]any)
	if !ok || len(steps) != 2 {
		t.Fatalf("status.steps = %v", p.Status["steps"])
	}
	second := steps[1].(map[string]any)
	if deps, ok := second["dependsOn"].([]any); !ok || len(deps) != 1 || deps[0] != "s1" {
		t.Errorf("dependsOn = %v", second["dependsOn"])
	}
	timestamps := p.Status["timestamps"].(map[string]any)
	if timestamps["createdAt"] != "2026-12-11T09:00:00Z" {
		t.Errorf("createdAt = %v", timestamps["createdAt"])
	}
}

// An operation that never passed approval must still project approvedBy, as an
// empty string. Omitting it would make "never approved" indistinguishable from
// "field not projected".
func TestRenderOperationKeepsEmptyApprovedBy(t *testing.T) {
	p := RenderOperations([]facts.Operation{{
		ID: uuidA, TenantID: "t", OperationType: "gc", Status: "succeeded",
		IdempotencyKey: "k", CreatedAt: *timeAt(t, "2026-12-11T09:00:00Z"),
		UpdatedAt: *timeAt(t, "2026-12-11T09:00:00Z"),
	}})[0]
	value, ok := p.Spec["approvedBy"]
	if !ok {
		t.Fatal("approvedBy must always be present")
	}
	if value != "" {
		t.Errorf("approvedBy = %v, want empty string", value)
	}
}

func TestRenderOperationPolicyRef(t *testing.T) {
	base := facts.Operation{
		ID: uuidA, TenantID: "t", OperationType: "upgrade", Status: "pending_approval",
		IdempotencyKey: "k", CreatedAt: *timeAt(t, "2026-12-12T09:00:00Z"),
		UpdatedAt: *timeAt(t, "2026-12-12T09:00:00Z"),
	}

	// Without a policy reference the field is omitted, not synthesized as an
	// empty object: an empty `policy: {}` would read as "recorded, no values".
	bare := RenderOperations([]facts.Operation{base})[0]
	if _, ok := bare.Spec["policy"]; ok {
		t.Fatalf("policy must be absent when the fact row has no reference: %v", bare.Spec["policy"])
	}

	withPolicy := base
	withPolicy.Policy = &facts.PolicyRef{
		Key: "tenant-guardrails", Version: 7, Decision: "allow", StaleOutcome: "require_approval",
	}
	p := RenderOperations([]facts.Operation{withPolicy})[0]
	policy, ok := p.Spec["policy"].(map[string]any)
	if !ok {
		t.Fatalf("policy missing: %v", p.Spec)
	}
	if policy["key"] != "tenant-guardrails" || policy["version"] != int64(7) ||
		policy["decision"] != "allow" || policy["staleOutcome"] != "require_approval" {
		t.Errorf("policy = %v", policy)
	}

	// staleOutcome is omitted when the intent kind has no staleness gate, so the
	// projection does not claim a gate ran when none did.
	noStale := base
	noStale.Policy = &facts.PolicyRef{Key: "default", Version: 1, Decision: "allow"}
	p = RenderOperations([]facts.Operation{noStale})[0]
	policy = p.Spec["policy"].(map[string]any)
	if _, ok := policy["staleOutcome"]; ok {
		t.Errorf("staleOutcome must be omitted when empty: %v", policy)
	}
}

func TestRenderReleaseArtifactVerification(t *testing.T) {
	release := facts.Release{
		ID:             uuidA,
		ProductID:      uuidC,
		TenantID:       "tenant-acme",
		Version:        "1.2.3",
		ManifestDigest: "sha256:" + strings.Repeat("a", 64),
		Status:         "published",
		CreatedBy:      "user:alice",
		Artifacts: []facts.ReleaseArtifact{
			{Digest: "sha256:" + strings.Repeat("b", 64), Purpose: "runtime", Position: 0},
			{Digest: "sha256:" + strings.Repeat("c", 64), Purpose: "chart", Position: 1},
		},
	}

	verified := map[string]bool{"sha256:" + strings.Repeat("b", 64): true}
	p := RenderReleases([]facts.Release{release}, verified)[0]

	arts, ok := p.Spec["artifacts"].([]any)
	if !ok || len(arts) != 2 {
		t.Fatalf("artifacts = %v", p.Spec["artifacts"])
	}
	check := p.Status["artifactVerification"].(map[string]any)
	if check["verified"] != false {
		t.Errorf("verified = %v, want false when one digest is missing", check["verified"])
	}
	if check["verifiedCount"] != int64(1) || check["missingCount"] != int64(1) {
		t.Errorf("counts = %v", check)
	}
}

func TestRenderMaintenancePolicy(t *testing.T) {
	p := RenderMaintenancePolicies([]facts.MaintenancePolicy{{
		ClusterID: uuidA, TenantID: "tenant-acme",
		MaxUnavailable: 1, DrainTimeoutSeconds: 600, RequirePdbAck: true,
	}})[0]

	if p.Spec["maxUnavailable"] != int64(1) {
		t.Errorf("maxUnavailable = %v", p.Spec["maxUnavailable"])
	}
	if p.Spec["drainTimeoutSeconds"] != int64(600) {
		t.Errorf("drainTimeoutSeconds = %v", p.Spec["drainTimeoutSeconds"])
	}
	if p.Spec["requirePdbAck"] != true {
		t.Errorf("requirePdbAck = %v", p.Spec["requirePdbAck"])
	}
	if p.FactID != uuidA {
		t.Errorf("fact id must be the cluster id, got %q", p.FactID)
	}
}
