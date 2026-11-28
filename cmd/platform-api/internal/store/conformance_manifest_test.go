package store

import (
	"testing"

	"github.com/F31/hnb/pkg/core"
)

func TestConformanceMatchesManifestAllowsMultipleActions(t *testing.T) {
	digest := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	manifest := &ProviderManifest{ProviderID: "provider-a", Version: "1.0.0", ProtocolVersion: "2.0.0",
		Actions:       []string{"import", "upgrade", "node-add"},
		Compatibility: map[string]any{"artifactDigest": digest},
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
