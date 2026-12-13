package engine

import (
	"context"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core"
)

func attestationFixture() *ManifestAttestation {
	digest := "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	return &ManifestAttestation{
		ProviderID:        "runtime-target.lifecycle.kubernetes",
		ProviderVersion:   "1.0.0",
		ManifestDigest:    digest,
		SignerKeyID:       "conformance-signer",
		SignedDigest:      digest,
		SignatureVerified: true,
		Compatibility:     core.ManifestCompatibility{KubernetesVersions: []core.VersionRange{{MinInclusive: "1.30.0", MaxExclusive: "1.34.0"}}},
		Rollout:           core.ManifestRollout{Strategy: "canary", BatchSize: 1, DwellSeconds: 30},
	}
}

func providerWith(attestation *ManifestAttestation) ProviderResolution {
	return ProviderResolution{
		ProviderID:      "runtime-target.lifecycle.kubernetes",
		ProviderVersion: "1.0.0",
		ProviderDigest:  "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		EvidenceRef:     "evidence://matrix",
		Attestation:     attestation,
	}
}

func runtimeIntentFor(t *testing.T, kind, kubernetesVersion string) *RuntimeIntent {
	t.Helper()
	version := ""
	if kubernetesVersion != "" {
		version = `,"kubernetesVersion":"` + kubernetesVersion + `"`
	}
	targetID := ""
	if kind == "DeleteRuntimeTarget" {
		targetID = `,"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c3","expectedVersion":1`
	}
	intent, err := ParseRuntimeIntent([]byte(`{"apiVersion":"hnb.io/v1","kind":"` + kind + `","metadata":{"idempotencyKey":"attestation","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetKind":"KubernetesTarget","displayName":"cluster-a","credentialSecretRef":{"provider":"vault","scope":"tenant","name":"cluster-credential","version":"1"}` + version + targetID + `}}`))
	if err != nil {
		t.Fatalf("parse intent: %v", err)
	}
	return intent
}

func TestPlannerRefusesUnsoundManifestAttestations(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	retired := now.Add(-time.Hour)

	for _, test := range []struct {
		name        string
		action      string
		version     string
		attestation *ManifestAttestation
		wantCode    string
	}{
		{name: "no attestation", action: "create", version: "1.32.0", attestation: nil, wantCode: CodeProviderManifestUnverified},
		{name: "attestation for another provider", action: "create", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.ProviderID = "someone-else"
			return a
		}(), wantCode: CodeProviderManifestUnverified},
		{name: "unsigned", action: "create", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.SignatureVerified = false
			return a
		}(), wantCode: CodeProviderManifestUnsigned},
		{name: "no signer identity", action: "create", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.SignerKeyID = ""
			return a
		}(), wantCode: CodeProviderManifestUnsigned},
		{name: "signature covers another identity", action: "create", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.SignedDigest = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
			return a
		}(), wantCode: CodeProviderManifestSignatureMismatch},
		{name: "retired manifest", action: "create", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.ManifestExpiresAt = &retired
			return a
		}(), wantCode: CodeProviderManifestExpired},
		{name: "upgrade without rollout", action: "upgrade", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.Rollout = core.ManifestRollout{}
			return a
		}(), wantCode: CodeProviderManifestRolloutInvalid},
		{name: "progressive without dwell", action: "upgrade", version: "1.32.0", attestation: func() *ManifestAttestation {
			a := attestationFixture()
			a.Rollout = core.ManifestRollout{Strategy: "progressive", BatchSize: 2}
			return a
		}(), wantCode: CodeProviderManifestRolloutInvalid},
		{name: "unsupported kubernetes version", action: "create", version: "1.34.0", attestation: attestationFixture(), wantCode: CodeProviderManifestIncompatible},
		{name: "create without a target version", action: "create", version: "", attestation: attestationFixture(), wantCode: CodeProviderManifestIncompatible},
	} {
		t.Run(test.name, func(t *testing.T) {
			intent := runtimeIntentFor(t, "CreateKubernetesTarget", test.version)
			_, err := verifyManifestAttestation(now, providerWith(test.attestation), intent, test.action)
			if code, ok := CompatibilityErrorCode(err); !ok || code != test.wantCode {
				t.Fatalf("code=%q err=%v want %q", code, err, test.wantCode)
			}
		})
	}
}

func TestPlannerAcceptsASoundAttestation(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	intent := runtimeIntentFor(t, "CreateKubernetesTarget", "1.32.0")
	attestation, err := verifyManifestAttestation(now, providerWith(attestationFixture()), intent, "create")
	if err != nil {
		t.Fatalf("sound attestation refused: %v", err)
	}
	if attestation.Rollout.Strategy != "canary" || attestation.SignerKeyID == "" {
		t.Fatalf("attestation was not carried through: %+v", attestation)
	}
}

// A removal action must not be blocked by a compatibility claim the operator
// cannot satisfy: an unmanaged target still has to be removable.
func TestPlannerDoesNotRequireAVersionForRemoval(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	intent := runtimeIntentFor(t, "DeleteRuntimeTarget", "")
	if _, err := verifyManifestAttestation(now, providerWith(attestationFixture()), intent, "unmanage"); err != nil {
		t.Fatalf("removal action was blocked: %v", err)
	}
}

// The planner must refuse a resolver that returns a resolution without an
// attestation, so a resolver cannot open the gate by omission.
func TestPlannerRefusesAResolverThatSkipsAttestation(t *testing.T) {
	planner := NewPlanner(unattestedLifecycleResolver{})
	intent := runtimeIntentFor(t, "CreateKubernetesTarget", "1.32.0")
	_, err := planner.PlanContext(context.Background(), intent, "tenant-a", "", "", "", "actor-1")
	if code, ok := CompatibilityErrorCode(err); !ok || code != CodeProviderManifestUnverified {
		t.Fatalf("unattested resolution produced code=%q err=%v", code, err)
	}
}

type unattestedLifecycleResolver struct{}

func (unattestedLifecycleResolver) ResolveLifecycleProvider(_ context.Context, decision CompatibilityDecision) (ProviderResolution, error) {
	return ProviderResolution{
		ProviderID:      decision.ProviderID,
		ProviderVersion: "1.0.0",
		ProviderDigest:  "sha256:4444444444444444444444444444444444444444444444444444444444444444",
		EvidenceRef:     "evidence://matrix",
	}, nil
}
