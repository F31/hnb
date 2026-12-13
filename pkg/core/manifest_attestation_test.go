package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"
)

func signedManifest(t *testing.T, expiresAt *time.Time) (*ProviderManifest, map[string]ed25519.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := &ProviderManifest{
		ProviderID:      "runtime-target.lifecycle.kubernetes",
		Name:            "kubernetes lifecycle",
		Version:         "1.0.0",
		ProtocolVersion: "2.0.0",
		Capabilities:    []string{"runtime-target-lifecycle"},
		Actions:         []string{"import", "upgrade"},
		Dependencies:    []ProviderDependency{},
		Compatibility: ManifestCompatibility{
			KubernetesVersions: []VersionRange{{MinInclusive: "1.30.0", MaxExclusive: "1.34.0"}},
		},
		Rollout:   ManifestRollout{Strategy: "canary", BatchSize: 1, DwellSeconds: 60},
		ExpiresAt: expiresAt,
	}
	digest, err := manifest.IdentityDigest()
	if err != nil {
		t.Fatal(err)
	}
	manifest.Signature = SignManifestIdentity(digest, "conformance-signer", private, "evidence://manifest-signature")
	return manifest, map[string]ed25519.PublicKey{"conformance-signer": public}
}

func TestManifestSignatureVerifiesOnlyTheExactIdentity(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	retires := now.Add(24 * time.Hour)
	manifest, keys := signedManifest(t, &retires)

	digest, err := manifest.VerifyForPlanning(keys, now)
	if err != nil {
		t.Fatalf("signed manifest was refused: %v", err)
	}
	if digest == "" {
		t.Fatal("verification returned no identity digest")
	}

	// Each mutation is a distinct way to change what the manifest claims
	// without changing what was signed.
	for _, mutate := range []struct {
		name   string
		change func(*ProviderManifest)
	}{
		{"added action", func(m *ProviderManifest) { m.Actions = append(m.Actions, "unmanage") }},
		{"widened capability", func(m *ProviderManifest) { m.Capabilities = append(m.Capabilities, "storage-driver") }},
		{"changed version", func(m *ProviderManifest) { m.Version = "1.0.1" }},
		{"changed rollout", func(m *ProviderManifest) { m.Rollout.Strategy = "immediate" }},
		{"widened compatibility", func(m *ProviderManifest) { m.Compatibility.KubernetesVersions = nil }},
		{"extended lifetime", func(m *ProviderManifest) {
			later := retires.Add(365 * 24 * time.Hour)
			m.ExpiresAt = &later
		}},
		{"added permission", func(m *ProviderManifest) { m.Permissions = map[string]any{"cluster-admin": true} }},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			tampered, _ := signedManifest(t, &retires)
			tampered.Signature = manifest.Signature
			mutate.change(tampered)
			if _, err := tampered.VerifyForPlanning(keys, now); !errors.Is(err, ErrManifestSignatureMismatch) {
				t.Fatalf("tampering %q was accepted: err=%v", mutate.name, err)
			}
		})
	}
}

func TestManifestSignatureRefusesUnsignedAndUntrusted(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	retires := now.Add(24 * time.Hour)

	t.Run("unsigned", func(t *testing.T) {
		manifest, keys := signedManifest(t, &retires)
		manifest.Signature = ManifestSignature{}
		if _, err := manifest.VerifyForPlanning(keys, now); !errors.Is(err, ErrManifestUnsigned) {
			t.Fatalf("unsigned manifest accepted: %v", err)
		}
	})

	t.Run("no trusted keys", func(t *testing.T) {
		manifest, _ := signedManifest(t, &retires)
		if _, err := manifest.VerifyForPlanning(nil, now); !errors.Is(err, ErrManifestUntrustedSigner) {
			t.Fatalf("empty keyring accepted: %v", err)
		}
	})

	t.Run("unknown signer", func(t *testing.T) {
		manifest, _ := signedManifest(t, &retires)
		otherPublic, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := manifest.VerifyForPlanning(map[string]ed25519.PublicKey{"someone-else": otherPublic}, now); !errors.Is(err, ErrManifestUntrustedSigner) {
			t.Fatalf("untrusted signer accepted: %v", err)
		}
	})

	t.Run("wrong key material", func(t *testing.T) {
		manifest, _ := signedManifest(t, &retires)
		_, otherPrivate, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		wrong := map[string]ed25519.PublicKey{"conformance-signer": otherPrivate.Public().(ed25519.PublicKey)}
		if _, err := manifest.VerifyForPlanning(wrong, now); !errors.Is(err, ErrManifestSignatureInvalid) {
			t.Fatalf("signature from the wrong key was accepted: %v", err)
		}
	})

	t.Run("unsupported format", func(t *testing.T) {
		manifest, keys := signedManifest(t, &retires)
		manifest.Signature.Format = "pgp"
		if _, err := manifest.VerifyForPlanning(keys, now); !errors.Is(err, ErrManifestUnsupportedFormat) {
			t.Fatalf("unknown signature format accepted: %v", err)
		}
	})
}

func TestManifestExpiryIsCheckedAgainstTheManifestNotTheSignature(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

	expired := now.Add(-time.Second)
	manifest, keys := signedManifest(t, &expired)
	if _, err := manifest.VerifyForPlanning(keys, now); !errors.Is(err, ErrManifestExpired) {
		t.Fatalf("expired manifest accepted: %v", err)
	}

	// A manifest with no declared lifetime does not expire; that is a separate
	// decision from "is it signed", and the planner still requires the signature.
	manifest, keys = signedManifest(t, nil)
	if _, err := manifest.VerifyForPlanning(keys, now); err != nil {
		t.Fatalf("manifest without a lifetime was refused: %v", err)
	}
}

func TestManifestIdentityIsStableAcrossStorageRoundTrips(t *testing.T) {
	sparse := &ProviderManifest{ProviderID: "p", Name: "n", Version: "1.0.0", ProtocolVersion: "2.0.0"}
	// This is what a manifest looks like after a JSONB round trip: empty
	// slices instead of nil, times in UTC.
	filled := &ProviderManifest{
		ProviderID: "p", Name: "n", Version: "1.0.0", ProtocolVersion: "2.0.0",
		Capabilities: []string{}, Actions: []string{},
		Permissions: map[string]any{}, Dependencies: []ProviderDependency{},
		Compatibility: ManifestCompatibility{KubernetesVersions: []VersionRange{}, UpgradeFrom: []string{}},
	}
	sparseDigest, err := sparse.IdentityDigest()
	if err != nil {
		t.Fatal(err)
	}
	filledDigest, err := filled.IdentityDigest()
	if err != nil {
		t.Fatal(err)
	}
	if sparseDigest != filledDigest {
		t.Fatalf("nil and empty fields produced different digests:\n%s\n%s", sparseDigest, filledDigest)
	}

	// Sub-second precision must not change the digest either: Postgres keeps it,
	// a signed document usually does not.
	precise := time.Date(2026, 12, 13, 1, 2, 3, 456789000, time.UTC)
	rounded := precise.Truncate(time.Second)
	withPrecise := &ProviderManifest{ProviderID: "p", ExpiresAt: &precise}
	withRounded := &ProviderManifest{ProviderID: "p", ExpiresAt: &rounded}
	preciseDigest, _ := withPrecise.IdentityDigest()
	roundedDigest, _ := withRounded.IdentityDigest()
	if preciseDigest != roundedDigest {
		t.Fatalf("sub-second precision changed the digest:\n%s\n%s", preciseDigest, roundedDigest)
	}
}

func TestManifestRolloutDeclaration(t *testing.T) {
	for _, test := range []struct {
		name    string
		rollout ManifestRollout
		wantErr bool
	}{
		{name: "immediate", rollout: ManifestRollout{Strategy: "immediate"}},
		{name: "canary with batching", rollout: ManifestRollout{Strategy: "canary", BatchSize: 1, DwellSeconds: 30}},
		{name: "progressive", rollout: ManifestRollout{Strategy: "progressive", BatchSize: 2, DwellSeconds: 60, MaxUnavailable: 1}},
		{name: "undeclared", rollout: ManifestRollout{}, wantErr: true},
		{name: "unknown strategy", rollout: ManifestRollout{Strategy: "whenever"}, wantErr: true},
		{name: "immediate with batching", rollout: ManifestRollout{Strategy: "immediate", BatchSize: 2}, wantErr: true},
		{name: "progressive without dwell", rollout: ManifestRollout{Strategy: "progressive", BatchSize: 2}, wantErr: true},
		{name: "negative batch", rollout: ManifestRollout{Strategy: "canary", BatchSize: -1}, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.rollout.Validate()
			if test.wantErr && !errors.Is(err, ErrManifestRolloutInvalid) {
				t.Fatalf("want invalid, got %v", err)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("want valid, got %v", err)
			}
		})
	}
}

func TestManifestCompatibilityRanges(t *testing.T) {
	compatibility := ManifestCompatibility{
		KubernetesVersions: []VersionRange{{MinInclusive: "1.30.0", MaxExclusive: "1.34.0"}},
	}
	for _, test := range []struct {
		version string
		want    bool
	}{
		{"1.30.0", true},
		{"1.32.1", true},
		{"1.33.9", true},
		{"1.34.0", false},
		{"1.29.9", false},
		{"1.32", true}, // a two-part version is padded, not rejected
		{"", false},
		{"v1.31.0", true},
	} {
		if got := compatibility.SupportsKubernetes(test.version); got != test.want {
			t.Fatalf("%q: got %v want %v", test.version, got, test.want)
		}
	}
	if (ManifestCompatibility{}).SupportsKubernetes("1.31.0") {
		t.Fatal("an undeclared compatibility block must not claim support")
	}
}
