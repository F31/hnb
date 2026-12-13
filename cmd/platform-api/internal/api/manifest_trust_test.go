package api

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/F31/hnb/cmd/platform-api/internal/engine"
	"github.com/F31/hnb/pkg/core"
)

const lifecycleProviderID = "runtime-target.lifecycle.kubernetes"

func resolverWithKeys(keys func() map[string]ed25519.PublicKey, now time.Time) lifecycleProviderResolver {
	return lifecycleProviderResolver{store: newFakeStore(), keys: keys, now: func() time.Time { return now }}
}

func TestLifecycleProviderResolverRequiresManifestAttestation(t *testing.T) {
	now := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)

	for _, test := range []struct {
		name     string
		keys     func() map[string]ed25519.PublicKey
		mutate   func(*testing.T, *fakeStore)
		wantCode string
	}{
		{
			name: "unsigned manifest",
			keys: testManifestKeys,
			mutate: func(_ *testing.T, st *fakeStore) {
				st.manifests[lifecycleProviderID].Signature = core.ManifestSignature{}
			},
			wantCode: engine.CodeProviderManifestUnsigned,
		},
		{
			name: "action added after signing",
			keys: testManifestKeys,
			mutate: func(_ *testing.T, st *fakeStore) {
				manifest := st.manifests[lifecycleProviderID]
				manifest.Actions = append(manifest.Actions, "node-add")
			},
			wantCode: engine.CodeProviderManifestSignatureMismatch,
		},
		{
			name: "capability widened after signing",
			keys: testManifestKeys,
			mutate: func(_ *testing.T, st *fakeStore) {
				manifest := st.manifests[lifecycleProviderID]
				manifest.Capabilities = append(manifest.Capabilities, "storage-driver")
			},
			wantCode: engine.CodeProviderManifestSignatureMismatch,
		},
		{
			name: "retired manifest",
			keys: testManifestKeys,
			mutate: func(t *testing.T, st *fakeStore) {
				manifest := st.manifests[lifecycleProviderID]
				manifest.ExpiresAt = &past
				// Re-sign so the refusal is about the lifetime, not a stale
				// signature: extending a lifetime must require a new signature.
				signTestManifest(t, manifest)
			},
			wantCode: engine.CodeProviderManifestExpired,
		},
		{
			name: "signer not in the keyring",
			keys: func() map[string]ed25519.PublicKey {
				public, _, err := ed25519.GenerateKey(rand.Reader)
				if err != nil {
					t.Fatal(err)
				}
				return map[string]ed25519.PublicKey{"another-signer": public}
			},
			wantCode: engine.CodeProviderManifestUnverified,
		},
		{
			name:     "trust not configured",
			keys:     nil,
			wantCode: engine.CodeProviderManifestUnverified,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			st := newFakeStore()
			if test.mutate != nil {
				test.mutate(t, st)
			}
			resolver := lifecycleProviderResolver{store: st, keys: test.keys, now: func() time.Time { return now }}
			_, err := resolver.ResolveLifecycleProvider(context.Background(), kubernetesImportDecision())
			if code, ok := engine.CompatibilityErrorCode(err); !ok || code != test.wantCode {
				t.Fatalf("code=%q err=%v want %q", code, err, test.wantCode)
			}
		})
	}
}

func TestLifecycleProviderResolverCarriesTheAttestationIntoTheResolution(t *testing.T) {
	now := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
	resolver := lifecycleProviderResolver{store: newFakeStore(), keys: testManifestKeys, now: func() time.Time { return now }}
	resolved, err := resolver.ResolveLifecycleProvider(context.Background(), kubernetesImportDecision())
	if err != nil {
		t.Fatal(err)
	}
	attestation := resolved.Attestation
	if attestation == nil {
		t.Fatal("resolution carries no attestation")
	}
	manifest := newFakeStore().manifests[lifecycleProviderID]
	digest, err := manifest.IdentityDigest()
	if err != nil {
		t.Fatal(err)
	}
	if !attestation.SignatureVerified || attestation.SignerKeyID != testManifestSignerID ||
		attestation.ManifestDigest != digest || attestation.SignedDigest != digest {
		t.Fatalf("attestation does not describe the signed manifest: %+v", attestation)
	}
}

// The conformance report binds the manifest identity. Rewriting the manifest
// afterwards used to keep `production_ready` and its evidence; the new gate
// refuses the row because the signature no longer covers it.
func TestSignedManifestCannotBeRewrittenUnderItsConformanceEvidence(t *testing.T) {
	now := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
	st := newFakeStore()
	manifest := st.manifests[lifecycleProviderID]
	if manifest.ConformanceLevel != "production_ready" || len(manifest.ConformanceEvidence) == 0 {
		t.Fatalf("fixture is not eligible to begin with: %+v", manifest)
	}
	manifest.Version = "1.0.1"
	resolver := lifecycleProviderResolver{store: st, keys: testManifestKeys, now: func() time.Time { return now }}
	if _, err := resolver.ResolveLifecycleProvider(context.Background(), kubernetesImportDecision()); err == nil {
		t.Fatal("a manifest rewritten after signing was still accepted")
	}
}
