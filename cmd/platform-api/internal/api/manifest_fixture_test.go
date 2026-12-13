package api

import (
	"crypto/ed25519"
	"crypto/sha256"
	"testing"

	"github.com/F31/hnb/cmd/platform-api/internal/store"
	"github.com/F31/hnb/pkg/core"
	"github.com/F31/hnb/pkg/iam"
)

// The fixture key is derived from a constant seed so tests are deterministic
// and a stale signature is reproducible rather than random.
var testManifestSignerSeed = sha256.Sum256([]byte("hnb-test-manifest-signer"))

const testManifestSignerID = "fixture-signer"

func testManifestPrivateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(testManifestSignerSeed[:])
}

func testManifestKeys() map[string]ed25519.PublicKey {
	return map[string]ed25519.PublicKey{testManifestSignerID: testManifestPrivateKey().Public().(ed25519.PublicKey)}
}

// newServerForTest builds a server whose manifest trust is configured. Without
// it every plan is refused, which is the production default and not what a
// handler test is trying to exercise.
func newServerForTest(st store.Store, authenticator iam.AccessAuthenticator, resolvers ...currentPermissionResolver) *Server {
	srv := NewServer(st, authenticator, resolvers...)
	srv.ConfigureConformanceKeys(testManifestKeys())
	return srv
}

// signFixtureManifest is the no-*testing.T form used by store seeding.
func signFixtureManifest(manifest *store.ProviderManifest) {
	if manifest.Rollout.Strategy == "" {
		manifest.Rollout = core.ManifestRollout{Strategy: "immediate"}
	}
	digest, err := manifest.IdentityDigest()
	if err != nil {
		panic(err)
	}
	manifest.Signature = core.SignManifestIdentity(digest, testManifestSignerID, testManifestPrivateKey(), "evidence://manifest-signer")
}

// signTestManifest stamps a signature over the manifest's current identity.
// Every mutation of a fixture after this call invalidates it, which is exactly
// the property the resolver has to detect.
func signTestManifest(t *testing.T, manifest *store.ProviderManifest) {
	t.Helper()
	signFixtureManifest(manifest)
}
