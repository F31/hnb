package store

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core"
)

func TestConformanceMatchesManifestAllowsMultipleActions(t *testing.T) {
	digest := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	manifest := &ProviderManifest{ProviderID: "provider-a", Version: "1.0.0", ProtocolVersion: "2.0.0",
		Actions:       []string{"import", "upgrade", "node-add"},
		Compatibility: core.ManifestCompatibility{ArtifactDigest: digest},
	}
	for _, action := range manifest.Actions {
		report := core.ConformanceReport{ProviderID: "provider-a", ProviderVersion: "1.0.0", ArtifactDigest: digest,
			ManifestDigest: ManifestIdentityDigest(manifest), Action: action}
		if !ConformanceMatchesManifest(manifest, report) {
			t.Fatalf("allowed action %q rejected", action)
		}
	}
	report := core.ConformanceReport{ProviderID: "provider-a", ProviderVersion: "1.0.0", ArtifactDigest: digest,
		ManifestDigest: ManifestIdentityDigest(manifest), Action: "delete"}
	if ConformanceMatchesManifest(manifest, report) {
		t.Fatal("undeclared action accepted")
	}
}

func qualifiedManifest(t *testing.T) *ProviderManifest {
	t.Helper()
	manifest := &ProviderManifest{ProviderID: "provider-a", Version: "1.0.0", ProtocolVersion: "2.0.0",
		Actions: []string{"import"}, ConformanceLevel: "production_ready",
		ResourceRequirements: map[string]any{}}
	expires := time.Now().UTC().Add(time.Hour)
	manifest.ConformanceExpiresAt = &expires
	signed := core.SignedConformanceReport{SignerID: "fixture", Report: core.ConformanceReport{
		ManifestDigest: ManifestIdentityDigest(manifest), ExpiresAt: expires,
	}}
	raw, _ := json.Marshal(signed)
	var asMap map[string]any
	_ = json.Unmarshal(raw, &asMap)
	manifest.ResourceRequirements["conformanceReport"] = asMap
	return manifest
}

func TestConformanceReportMatchesFailsClosed(t *testing.T) {
	base := qualifiedManifest(t)
	if !ConformanceReportMatches(base) {
		t.Fatal("freshly qualified manifest must match its own report")
	}
	rewritten := *base
	rewritten.Version = "2.0.0"
	if ConformanceReportMatches(&rewritten) {
		t.Fatal("a rewritten manifest still carrying the old report must be drift")
	}
	missing := *base
	missing.ResourceRequirements = map[string]any{}
	if ConformanceReportMatches(&missing) {
		t.Fatal("missing report must fail closed")
	}
	broken := *base
	broken.ResourceRequirements = map[string]any{"conformanceReport": "garbage"}
	if ConformanceReportMatches(&broken) {
		t.Fatal("unreadable report must fail closed")
	}
	emptyDigest := qualifiedManifest(t)
	emptyDigest.ResourceRequirements["conformanceReport"] = map[string]any{
		"report": map[string]any{"manifestDigest": ""},
	}
	if ConformanceReportMatches(emptyDigest) {
		t.Fatal("an empty bound digest must never match")
	}
}
