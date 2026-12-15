package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/F31/hnb/cmd/hnbctl/internal/toolkit"
	"github.com/F31/hnb/pkg/supplychain"
)

// testSPDX returns a minimal valid SPDX JSON document with one package.
func testSPDX(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"spdxVersion":       "SPDX-2.3",
		"documentNamespace": "https://hnb.local/spdx/release-test",
		"packages":          []map[string]any{{"SPDXID": "SPDXRef-PkgA", "name": "pkg"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// testTrivyReport returns a Trivy schema v2 report for artifact with the given
// vulnerabilities (severity + id); an empty slice is a clean report.
func testTrivyReport(t *testing.T, artifact string, severities ...string) []byte {
	t.Helper()
	vulns := make([]map[string]any, 0, len(severities))
	for i, sev := range severities {
		vulns = append(vulns, map[string]any{
			"VulnerabilityID": "CVE-TEST-" + string(rune('0'+i)),
			"PkgName":         "openssl",
			"Severity":        sev,
		})
	}
	raw, err := json.Marshal(map[string]any{
		"SchemaVersion": 2,
		"ArtifactName":  artifact,
		"ArtifactType":  "container_image",
		"Results": []map[string]any{{
			"Target":          artifact + " (debian 12)",
			"Class":           "os-pkgs",
			"Type":            "debian",
			"Vulnerabilities": vulns,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// buildSupplyChainEvidence builds a complete evidence bundle matching the
// first locked image of lockPath, optionally mutated before serialization.
func buildSupplyChainEvidence(t *testing.T, lockPath string, mutate func(*supplychain.EvidenceBundle)) string {
	t.Helper()
	lockData, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := toolkit.DecodeReleaseLock(lockData)
	if err != nil {
		t.Fatal(err)
	}
	if len(lock.Images) == 0 {
		t.Fatal("lock fixture has no images")
	}
	image := supplychain.ImageRef{Name: lock.Images[0].Ref, Digest: lock.Images[0].Digest}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	payload, err := supplychain.CanonicalSignaturePayload(image)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	spdx := testSPDX(t)
	spdxSum := sha256.Sum256(spdx)
	signatureEvidence := supplychain.SignatureEvidence{
		Image: image, Algorithm: supplychain.SignatureAlgorithmECDSAP256SHA256,
		Payload: payload, Signature: signature, PublicKeyPEM: pubPEM,
	}
	sbom := supplychain.SBOMEvidence{
		Image: image, Format: supplychain.SBOMFormatSPDXJSON,
		FileName: strings.ReplaceAll(image.Name, "/", "_") + ".spdx.json",
		SHA256:   "sha256:" + hex.EncodeToString(spdxSum[:]),
		Packages: 1, Content: spdx,
	}
	trivy := supplychain.TrivyEvidence{Image: image, Report: testTrivyReport(t, image.Name)}
	bundle := supplychain.EvidenceBundle{
		SchemaVersion: supplychain.EvidenceBundleSchemaVersion,
		Images: []supplychain.ImageEvidence{{
			Image: image, Signature: &signatureEvidence, SBOM: &sbom, Trivy: &trivy,
		}},
	}
	if mutate != nil {
		mutate(&bundle)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "supply-chain-evidence.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReleaseVerifySupplyChainNotEvaluatedByDefault(t *testing.T) {
	lockPath, bundlePath, cacheDir := buildReleaseCLIFixture(t)
	code, out, errOut := runCLI(t, "release", "verify",
		"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
		"--role", "worker", "--format", "json")
	if code != ExitSuccess {
		t.Fatalf("offline verify failed: %d %s %s", code, out, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("invalid verify JSON: %v (%s)", err, out)
	}
	if payload["supplyChainGate"] != "not-evaluated" {
		t.Fatalf("supplyChainGate=%v, want not-evaluated", payload["supplyChainGate"])
	}
	if _, present := payload["supplyChain"]; present {
		t.Fatalf("unevaluated gate must not emit a supplyChain verdict: %v", payload["supplyChain"])
	}

	humanCode, humanOut, humanErr := runCLI(t, "release", "verify",
		"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir, "--role", "worker")
	if humanCode != ExitSuccess {
		t.Fatalf("human verify failed: %d %s %s", humanCode, humanOut, humanErr)
	}
	if !strings.Contains(humanOut, "closure=ready") || !strings.Contains(humanOut, "supply-chain=not-evaluated") {
		t.Fatalf("human output missing closure/supply-chain state: %s", humanOut)
	}
}

func TestReleaseVerifySupplyChainPassesWithValidEvidence(t *testing.T) {
	lockPath, bundlePath, cacheDir := buildReleaseCLIFixture(t)
	evidence := buildSupplyChainEvidence(t, lockPath, nil)
	code, out, errOut := runCLI(t, "release", "verify",
		"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
		"--role", "worker", "--supply-chain-evidence", evidence, "--format", "json")
	if code != ExitSuccess {
		t.Fatalf("verify with valid evidence failed: %d %s %s", code, out, errOut)
	}
	var payload struct {
		Closure         string                   `json:"closure"`
		SupplyChainGate string                   `json:"supplyChainGate"`
		SupplyChain     *supplychain.GateVerdict `json:"supplyChain"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("invalid verify JSON: %v (%s)", err, out)
	}
	if payload.SupplyChainGate != "passed" || payload.SupplyChain == nil || !payload.SupplyChain.Passed {
		t.Fatalf("supply-chain gate not reported as passed: %+v", payload)
	}
	if len(payload.SupplyChain.Images) != 1 || len(payload.SupplyChain.ReasonCodes) != 1 ||
		payload.SupplyChain.ReasonCodes[0] != supplychain.ReasonGatePassed {
		t.Fatalf("unexpected verdict: %+v", payload.SupplyChain)
	}

	humanCode, humanOut, humanErr := runCLI(t, "release", "verify",
		"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
		"--role", "worker", "--supply-chain-evidence", evidence)
	if humanCode != ExitSuccess {
		t.Fatalf("human verify failed: %d %s %s", humanCode, humanOut, humanErr)
	}
	if !strings.Contains(humanOut, "supply-chain=passed") {
		t.Fatalf("human output missing passed state: %s", humanOut)
	}
}

func TestReleaseVerifySupplyChainFailsClosed(t *testing.T) {
	lockPath, bundlePath, cacheDir := buildReleaseCLIFixture(t)
	cases := []struct {
		name   string
		mutate func(*supplychain.EvidenceBundle)
		want   string
	}{
		{
			name: "tampered signature",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.Images[0].Signature.Signature[0] ^= 0xff
			},
			want: supplychain.ReasonSignatureInvalid,
		},
		{
			name: "critical vulnerability",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.Images[0].Trivy.Report = testTrivyReport(t, b.Images[0].Image.Name, "CRITICAL")
			},
			want: supplychain.ReasonTrivyVulnerabilityBlocked,
		},
		{
			name: "extra image evidence",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.Images = append(b.Images, supplychain.ImageEvidence{
					Image: supplychain.ImageRef{
						Name:   "registry.invalid/extra:v1",
						Digest: "sha256:" + strings.Repeat("b", 64),
					},
				})
			},
			want: supplychain.ReasonEvidenceMismatch,
		},
		{
			name: "missing trivy report",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.Images[0].Trivy = nil
			},
			want: supplychain.ReasonTrivyMissing,
		},
		{
			name: "invalid schema version",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.SchemaVersion = "hnb.unknown/v9"
			},
			want: "supply-chain gate input rejected",
		},
		{
			name: "empty images",
			mutate: func(b *supplychain.EvidenceBundle) {
				b.Images = nil
			},
			want: "supply-chain gate input rejected",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evidence := buildSupplyChainEvidence(t, lockPath, tc.mutate)
			code, out, errOut := runCLI(t, "release", "verify",
				"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
				"--role", "worker", "--supply-chain-evidence", evidence)
			if code == ExitSuccess {
				t.Fatalf("gate accepted invalid evidence: %s", out)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Fatalf("stderr missing %q: %s", tc.want, errOut)
			}
		})
	}

	t.Run("missing evidence file", func(t *testing.T) {
		code, _, errOut := runCLI(t, "release", "verify",
			"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
			"--role", "worker", "--supply-chain-evidence",
			filepath.Join(t.TempDir(), "absent.json"))
		if code == ExitSuccess || !strings.Contains(errOut, "supply-chain gate input rejected") {
			t.Fatalf("missing evidence accepted: %d %s", code, errOut)
		}
	})

	t.Run("unknown field in bundle rejected", func(t *testing.T) {
		evidence := buildSupplyChainEvidence(t, lockPath, nil)
		raw, err := os.ReadFile(evidence)
		if err != nil {
			t.Fatal(err)
		}
		var generic map[string]any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatal(err)
		}
		generic["unexpected"] = true
		mutated, err := json.Marshal(generic)
		if err != nil {
			t.Fatal(err)
		}
		bad := filepath.Join(t.TempDir(), "unknown-field.json")
		if err := os.WriteFile(bad, mutated, 0o600); err != nil {
			t.Fatal(err)
		}
		code, _, errOut := runCLI(t, "release", "verify",
			"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir,
			"--role", "worker", "--supply-chain-evidence", bad)
		if code == ExitSuccess || !strings.Contains(errOut, "supply-chain gate input rejected") {
			t.Fatalf("unknown field accepted: %d %s", code, errOut)
		}
	})
}

func TestReleaseRegisterRefusesFailedSupplyChainEvidence(t *testing.T) {
	lockPath, bundlePath, cacheDir := buildReleaseCLIFixture(t)
	evidence := buildSupplyChainEvidence(t, lockPath, func(b *supplychain.EvidenceBundle) {
		b.Images[0].Signature.Signature[0] ^= 0xff
	})
	server, captured := releasePlatformFixture(t, 201, "")
	platformClientOverride = server.Client()
	t.Cleanup(func() { platformClientOverride = nil })
	token := writeTokenFile(t)
	code, out, errOut := runCLI(t, "release", "register",
		"--bundle", bundlePath, "--lock", lockPath, "--cache-dir", cacheDir, "--role", "worker",
		"--supply-chain-evidence", evidence,
		"--platform-url", server.URL, "--token-file", token)
	if code == ExitSuccess {
		t.Fatalf("register accepted failed supply-chain gate: %s", out)
	}
	if !strings.Contains(errOut, supplychain.ReasonSignatureInvalid) {
		t.Fatalf("stderr missing %s: %s", supplychain.ReasonSignatureInvalid, errOut)
	}
	if len(captured) != 0 {
		t.Fatalf("register contacted the platform despite failed gate: %v", captured)
	}
}
