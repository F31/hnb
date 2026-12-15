package supplychain

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
)

const (
	testImageName = "registry.hnb.local/hnb/platform-api"
	testDigestA   = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testDigestB   = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func testImage() ImageRef {
	return ImageRef{Name: testImageName, Digest: testDigestA}
}

func newTestKey(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	return priv, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func signPayload(t *testing.T, priv *ecdsa.PrivateKey, payload []byte) []byte {
	t.Helper()
	digest := sha256.Sum256(payload)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatalf("sign payload: %v", err)
	}
	return sig
}

func validSignature(t *testing.T, image ImageRef, priv *ecdsa.PrivateKey, pubPEM []byte) SignatureEvidence {
	t.Helper()
	payload, err := CanonicalSignaturePayload(image)
	if err != nil {
		t.Fatalf("canonical payload: %v", err)
	}
	return SignatureEvidence{
		Image:        image,
		Algorithm:    SignatureAlgorithmECDSAP256SHA256,
		Payload:      payload,
		Signature:    signPayload(t, priv, payload),
		PublicKeyPEM: pubPEM,
	}
}

func spdxContent(t *testing.T, packages int) []byte {
	t.Helper()
	items := make([]map[string]any, 0, packages)
	for i := 0; i < packages; i++ {
		items = append(items, map[string]any{"SPDXID": "SPDXRef-Package-" + string(rune('A'+i)), "name": "pkg"})
	}
	raw, err := json.Marshal(map[string]any{
		"spdxVersion":       "SPDX-2.3",
		"documentNamespace": "https://hnb.local/spdx/test",
		"packages":          items,
	})
	if err != nil {
		t.Fatalf("marshal spdx: %v", err)
	}
	return raw
}

func cycloneDXContent(t *testing.T, components int) []byte {
	t.Helper()
	items := make([]map[string]any, 0, components)
	for i := 0; i < components; i++ {
		items = append(items, map[string]any{"type": "library", "name": "pkg"})
	}
	raw, err := json.Marshal(map[string]any{
		"bomFormat":   "CycloneDX",
		"specVersion": "1.5",
		"components":  items,
	})
	if err != nil {
		t.Fatalf("marshal cyclonedx: %v", err)
	}
	return raw
}

func validSBOM(t *testing.T, image ImageRef, format string) SBOMEvidence {
	t.Helper()
	var content []byte
	var name string
	var packages int
	switch format {
	case SBOMFormatSPDXJSON:
		packages = 2
		content = spdxContent(t, packages)
		name = strings.ReplaceAll(image.Name, "/", "_") + ".spdx.json"
	default:
		packages = 1
		content = cycloneDXContent(t, packages)
		name = strings.ReplaceAll(image.Name, "/", "_") + ".cdx.json"
	}
	sum := sha256.Sum256(content)
	return SBOMEvidence{
		Image:    image,
		Format:   format,
		FileName: name,
		SHA256:   "sha256:" + hex.EncodeToString(sum[:]),
		Packages: packages,
		Content:  content,
	}
}

func testTrivyReport(t *testing.T, artifact string, severities ...string) []byte {
	t.Helper()
	vulns := make([]map[string]any, 0, len(severities))
	for i, sev := range severities {
		vulns = append(vulns, map[string]any{
			"VulnerabilityID":  "CVE-TEST-" + string(rune('0'+i)),
			"PkgName":          "openssl",
			"InstalledVersion": "1.0.0",
			"FixedVersion":     "1.0.1",
			"Severity":         sev,
		})
	}
	raw, err := json.Marshal(map[string]any{
		"SchemaVersion": 2,
		"ArtifactName":  artifact,
		"ArtifactType":  "container_image",
		"Results": []map[string]any{{
			"Target":          "registry.hnb.local/hnb/platform-api (debian 12)",
			"Class":           "os-pkgs",
			"Type":            "debian",
			"Vulnerabilities": vulns,
		}},
	})
	if err != nil {
		t.Fatalf("marshal trivy report: %v", err)
	}
	return raw
}

func validEvidence(t *testing.T, image ImageRef, priv *ecdsa.PrivateKey, pubPEM []byte) ImageEvidence {
	t.Helper()
	sig := validSignature(t, image, priv, pubPEM)
	sbom := validSBOM(t, image, SBOMFormatSPDXJSON)
	trivy := TrivyEvidence{Image: image, Report: testTrivyReport(t, image.Name, "MEDIUM", "LOW")}
	return ImageEvidence{Image: image, Signature: &sig, SBOM: &sbom, Trivy: &trivy}
}

func hasReason(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

func TestCanonicalSignaturePayloadBindsNameAndDigest(t *testing.T) {
	image := testImage()
	first, err := CanonicalSignaturePayload(image)
	if err != nil {
		t.Fatalf("canonical payload: %v", err)
	}
	second, err := CanonicalSignaturePayload(image)
	if err != nil {
		t.Fatalf("canonical payload second call: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("payload is not deterministic:\n%s\n%s", first, second)
	}
	var payload simpleSigningPayload
	if err := json.Unmarshal(first, &payload); err != nil {
		t.Fatalf("payload JSON invalid: %v", err)
	}
	if payload.Critical.Type != SignaturePayloadType ||
		payload.Critical.Identity.DockerReference != image.Name ||
		payload.Critical.Image.DockerManifestDigest != image.Digest {
		t.Fatalf("payload does not bind image name/digest: %+v", payload)
	}
	if !strings.Contains(string(first), `"optional":null`) {
		t.Fatalf("payload must carry optional:null: %s", first)
	}
	for _, bad := range []ImageRef{
		{Name: "", Digest: testDigestA},
		{Name: "registry/x@sha256:" + strings.Repeat("a", 64), Digest: testDigestA},
		{Name: testImageName, Digest: "sha256:AAAA"},
		{Name: testImageName, Digest: "sha256:" + strings.Repeat("A", 64)},
		{Name: testImageName, Digest: "sha512:" + strings.Repeat("a", 64)},
	} {
		if _, err := CanonicalSignaturePayload(bad); ErrorCode(err) != ReasonLockInvalid {
			t.Fatalf("bad image %+v: code=%q err=%v", bad, ErrorCode(err), err)
		}
	}
}

func TestVerifySignatureAcceptsValidCosignPayload(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	image := testImage()
	ev := validSignature(t, image, priv, pubPEM)
	if err := VerifySignature(image, ev); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
}

func TestVerifySignatureRejectsTamperedPayloadAndSignature(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	image := testImage()
	ev := validSignature(t, image, priv, pubPEM)

	tampered := ev
	tampered.Payload = []byte(strings.Replace(string(ev.Payload), image.Digest, testDigestB, 1))
	if err := VerifySignature(image, tampered); ErrorCode(err) != ReasonSignatureSubjectMismatch {
		t.Fatalf("tampered subject code=%q err=%v", ErrorCode(err), err)
	}

	badSig := ev
	badSig.Signature = append([]byte(nil), ev.Signature...)
	badSig.Signature[len(badSig.Signature)-1] ^= 0xff
	if err := VerifySignature(image, badSig); ErrorCode(err) != ReasonSignatureInvalid {
		t.Fatalf("tampered signature code=%q err=%v", ErrorCode(err), err)
	}

	emptySig := ev
	emptySig.Signature = nil
	if err := VerifySignature(image, emptySig); ErrorCode(err) != ReasonSignatureInvalid {
		t.Fatalf("empty signature code=%q err=%v", ErrorCode(err), err)
	}
}

func TestVerifySignatureRejectsSubjectMismatch(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	imageA := testImage()
	imageB := ImageRef{Name: testImageName, Digest: testDigestB}
	ev := validSignature(t, imageB, priv, pubPEM)
	ev.Image = imageA
	if err := VerifySignature(imageA, ev); ErrorCode(err) != ReasonSignatureSubjectMismatch {
		t.Fatalf("evidence subject mismatch code=%q err=%v", ErrorCode(err), err)
	}
}

func TestVerifySignatureRejectsAlgorithmAndKeyFailures(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	image := testImage()
	ev := validSignature(t, image, priv, pubPEM)

	wrongAlg := ev
	wrongAlg.Algorithm = "rsa-pkcs1v15-sha256"
	if err := VerifySignature(image, wrongAlg); ErrorCode(err) != ReasonSignatureAlgorithmUnsupported {
		t.Fatalf("unsupported algorithm code=%q err=%v", ErrorCode(err), err)
	}

	edPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(edPub)
	if err != nil {
		t.Fatalf("marshal ed25519: %v", err)
	}
	edPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	wrongKey := ev
	wrongKey.PublicKeyPEM = edPEM
	if err := VerifySignature(image, wrongKey); ErrorCode(err) != ReasonSignatureKeyInvalid {
		t.Fatalf("wrong key type code=%q err=%v", ErrorCode(err), err)
	}

	badPEM := ev
	badPEM.PublicKeyPEM = []byte("not a pem")
	if err := VerifySignature(image, badPEM); ErrorCode(err) != ReasonSignatureKeyInvalid {
		t.Fatalf("bad PEM code=%q err=%v", ErrorCode(err), err)
	}
}

func TestVerifySBOMAcceptsSPDXAndCycloneDX(t *testing.T) {
	image := testImage()
	for _, format := range []string{SBOMFormatSPDXJSON, SBOMFormatCycloneDXJSON} {
		ev := validSBOM(t, image, format)
		if err := VerifySBOM(image, ev); err != nil {
			t.Fatalf("%s rejected: %v", format, err)
		}
	}
}

func TestVerifySBOMRejectsDigestCountAndFormatMismatch(t *testing.T) {
	image := testImage()
	ev := validSBOM(t, image, SBOMFormatSPDXJSON)

	tampered := ev
	tampered.Content = append(append([]byte(nil), ev.Content...), ' ')
	if err := VerifySBOM(image, tampered); ErrorCode(err) != ReasonSBOMDigestMismatch {
		t.Fatalf("digest mismatch code=%q err=%v", ErrorCode(err), err)
	}

	wrongCount := ev
	wrongCount.Packages = 99
	if err := VerifySBOM(image, wrongCount); ErrorCode(err) != ReasonSBOMInvalid {
		t.Fatalf("package count mismatch code=%q err=%v", ErrorCode(err), err)
	}

	wrongName := ev
	wrongName.FileName = "other.spdx.json"
	if err := VerifySBOM(image, wrongName); ErrorCode(err) != ReasonSBOMInvalid {
		t.Fatalf("file name mismatch code=%q err=%v", ErrorCode(err), err)
	}

	badFormat := ev
	badFormat.Format = "spdx-tag-value"
	if err := VerifySBOM(image, badFormat); ErrorCode(err) != ReasonSBOMInvalid {
		t.Fatalf("bad format code=%q err=%v", ErrorCode(err), err)
	}

	badJSON := ev
	badJSON.Content = []byte(`{"spdxVersion":`)
	sum := sha256.Sum256(badJSON.Content)
	badJSON.SHA256 = "sha256:" + hex.EncodeToString(sum[:])
	badJSON.Packages = 1
	if err := VerifySBOM(image, badJSON); ErrorCode(err) != ReasonSBOMInvalid {
		t.Fatalf("bad JSON code=%q err=%v", ErrorCode(err), err)
	}

	zeroCount := ev
	zeroCount.Packages = 0
	if err := VerifySBOM(image, zeroCount); ErrorCode(err) != ReasonSBOMInvalid {
		t.Fatalf("zero count code=%q err=%v", ErrorCode(err), err)
	}
}

func TestEvaluateTrivyAcceptsCleanReportAndCountsNonBlocked(t *testing.T) {
	image := testImage()
	counts, err := EvaluateTrivy(image, testTrivyReport(t, image.Name, "MEDIUM", "LOW", "LOW"), DefaultPolicy().BlockedSeverities)
	if err != nil {
		t.Fatalf("clean report rejected: %v", err)
	}
	if counts["MEDIUM"] != 1 || counts["LOW"] != 2 || counts["CRITICAL"] != 0 {
		t.Fatalf("unexpected counts: %v", counts)
	}
	empty, err := EvaluateTrivy(image, testTrivyReport(t, image.Name+"@"+image.Digest), DefaultPolicy().BlockedSeverities)
	if err != nil {
		t.Fatalf("empty vulnerability list rejected: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected empty counts, got %v", empty)
	}
}

func TestEvaluateTrivyBlocksCriticalAndHigh(t *testing.T) {
	image := testImage()
	for _, sev := range []string{"CRITICAL", "HIGH"} {
		counts, err := EvaluateTrivy(image, testTrivyReport(t, image.Name, sev), DefaultPolicy().BlockedSeverities)
		if ErrorCode(err) != ReasonTrivyVulnerabilityBlocked {
			t.Fatalf("%s code=%q err=%v", sev, ErrorCode(err), err)
		}
		if counts[sev] != 1 {
			t.Fatalf("%s counts=%v", sev, counts)
		}
	}
	if _, err := EvaluateTrivy(image, testTrivyReport(t, image.Name, "MEDIUM"), []string{"CRITICAL", "HIGH", "MEDIUM"}); ErrorCode(err) != ReasonTrivyVulnerabilityBlocked {
		t.Fatalf("stricter policy should block MEDIUM: %v", err)
	}
}

func TestEvaluateTrivyRejectsInvalidReports(t *testing.T) {
	image := testImage()
	var noResults map[string]any
	raw := testTrivyReport(t, image.Name)
	if err := json.Unmarshal(raw, &noResults); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	delete(noResults, "Results")
	missingResults, _ := json.Marshal(noResults)
	cases := []struct {
		name   string
		report []byte
		code   string
	}{
		{"empty", nil, ReasonTrivyInvalid},
		{"bad-json", []byte("{"), ReasonTrivyInvalid},
		{"missing-results", missingResults, ReasonTrivyInvalid},
		{"wrong-schema", []byte(`{"SchemaVersion":1,"ArtifactName":"` + image.Name + `","Results":[]}`), ReasonTrivyInvalid},
		{"missing-artifact", []byte(`{"SchemaVersion":2,"Results":[]}`), ReasonTrivyInvalid},
		{"subject-mismatch", testTrivyReport(t, "registry.hnb.local/other/image"), ReasonTrivySubjectMismatch},
		{"unknown-severity", testTrivyReport(t, image.Name, "UNKNOWN"), ReasonTrivyInvalid},
		{"lowercase-severity", testTrivyReport(t, image.Name, "high"), ReasonTrivyInvalid},
		{"missing-target", []byte(`{"SchemaVersion":2,"ArtifactName":"` + image.Name + `","Results":[{"Vulnerabilities":[]}]}`), ReasonTrivyInvalid},
		{"missing-id", []byte(`{"SchemaVersion":2,"ArtifactName":"` + image.Name + `","Results":[{"Target":"x","Vulnerabilities":[{"Severity":"LOW"}]}]}`), ReasonTrivyInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := EvaluateTrivy(image, tc.report, DefaultPolicy().BlockedSeverities); ErrorCode(err) != tc.code {
				t.Fatalf("code=%q err=%v, want %s", ErrorCode(err), err, tc.code)
			}
		})
	}
}

func TestEvaluateGatePassesCompleteEvidence(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	imageA := testImage()
	imageB := ImageRef{Name: "registry.hnb.local/hnb/apiserver", Digest: testDigestB}
	lock := []ImageRef{imageA, imageB}
	evidence := []ImageEvidence{
		validEvidence(t, imageA, priv, pubPEM),
		validEvidence(t, imageB, priv, pubPEM),
	}
	verdict := EvaluateGate(lock, evidence, DefaultPolicy())
	if !verdict.Passed {
		t.Fatalf("gate rejected valid bundle: %v", verdict.ReasonCodes)
	}
	if len(verdict.ReasonCodes) != 1 || verdict.ReasonCodes[0] != ReasonGatePassed {
		t.Fatalf("unexpected verdict reasons: %v", verdict.ReasonCodes)
	}
	if len(verdict.Images) != 2 || !verdict.Images[0].Passed || !verdict.Images[1].Passed {
		t.Fatalf("image verdicts not passed: %+v", verdict.Images)
	}
	if verdict.Images[0].SBOMDigest == "" || verdict.Images[0].VulnerabilityCounts["MEDIUM"] != 1 {
		t.Fatalf("verdict missing evidence echo: %+v", verdict.Images[0])
	}
}

func TestEvaluateGateRejectsMissingExtraAndMismatchedEvidence(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	imageA := testImage()
	imageB := ImageRef{Name: "registry.hnb.local/hnb/apiserver", Digest: testDigestB}
	evA := validEvidence(t, imageA, priv, pubPEM)

	missing := EvaluateGate([]ImageRef{imageA, imageB}, []ImageEvidence{evA}, DefaultPolicy())
	if missing.Passed || !hasReason(missing.ReasonCodes, ReasonEvidenceMismatch) {
		t.Fatalf("missing evidence not rejected: %+v", missing)
	}

	extraImage := ImageRef{Name: "registry.hnb.local/hnb/extra", Digest: "sha256:" + strings.Repeat("c", 64)}
	extra := EvaluateGate([]ImageRef{imageA}, []ImageEvidence{evA, validEvidence(t, extraImage, priv, pubPEM)}, DefaultPolicy())
	if extra.Passed || !hasReason(extra.ReasonCodes, ReasonEvidenceMismatch) {
		t.Fatalf("extra evidence not rejected: %+v", extra)
	}

	duplicate := EvaluateGate([]ImageRef{imageA}, []ImageEvidence{evA, evA}, DefaultPolicy())
	if duplicate.Passed || !hasReason(duplicate.ReasonCodes, ReasonEvidenceMismatch) {
		t.Fatalf("duplicate evidence not rejected: %+v", duplicate)
	}

	mismatched := evA
	mismatched.Image = ImageRef{Name: imageA.Name, Digest: testDigestB}
	mismatch := EvaluateGate([]ImageRef{imageA}, []ImageEvidence{mismatched}, DefaultPolicy())
	if mismatch.Passed || !hasReason(mismatch.ReasonCodes, ReasonEvidenceMismatch) {
		t.Fatalf("image mismatch not rejected: %+v", mismatch)
	}
}

func TestEvaluateGateRejectsEmptyLockAndInvalidPolicy(t *testing.T) {
	if verdict := EvaluateGate(nil, nil, DefaultPolicy()); verdict.Passed || !hasReason(verdict.ReasonCodes, ReasonLockInvalid) {
		t.Fatalf("empty lock not rejected: %+v", verdict)
	}
	dupLock := []ImageRef{testImage(), testImage()}
	if verdict := EvaluateGate(dupLock, nil, DefaultPolicy()); verdict.Passed || !hasReason(verdict.ReasonCodes, ReasonLockInvalid) {
		t.Fatalf("duplicate lock not rejected: %+v", verdict)
	}
	badLock := []ImageRef{{Name: testImageName, Digest: "sha256:short"}}
	if verdict := EvaluateGate(badLock, nil, DefaultPolicy()); verdict.Passed || !hasReason(verdict.ReasonCodes, ReasonLockInvalid) {
		t.Fatalf("bad lock digest not rejected: %+v", verdict)
	}

	badPolicies := []Policy{
		{RequireEveryLockedImage: false, RejectExtraEvidence: true, BlockedSeverities: []string{"CRITICAL", "HIGH"}},
		{RequireEveryLockedImage: true, RejectExtraEvidence: false, BlockedSeverities: []string{"CRITICAL", "HIGH"}},
		{RequireEveryLockedImage: true, RejectExtraEvidence: true, BlockedSeverities: nil},
		{RequireEveryLockedImage: true, RejectExtraEvidence: true, BlockedSeverities: []string{"HIGH"}},
		{RequireEveryLockedImage: true, RejectExtraEvidence: true, BlockedSeverities: []string{"CRITICAL", "HIGH", "HIGH"}},
		{RequireEveryLockedImage: true, RejectExtraEvidence: true, BlockedSeverities: []string{"CRITICAL", "HIGH", "SEVERE"}},
	}
	image := testImage()
	for i, policy := range badPolicies {
		verdict := EvaluateGate([]ImageRef{image}, nil, policy)
		if verdict.Passed || !hasReason(verdict.ReasonCodes, ReasonPolicyInvalid) {
			t.Fatalf("policy %d not rejected: %+v", i, verdict)
		}
	}
}

func TestEvaluateGateAggregatesAllComponentFailures(t *testing.T) {
	priv, pubPEM := newTestKey(t)
	image := testImage()

	empty := EvaluateGate([]ImageRef{image}, []ImageEvidence{{Image: image}}, DefaultPolicy())
	if empty.Passed ||
		!hasReason(empty.ReasonCodes, ReasonSignatureMissing) ||
		!hasReason(empty.ReasonCodes, ReasonSBOMMissing) ||
		!hasReason(empty.ReasonCodes, ReasonTrivyMissing) {
		t.Fatalf("missing components not all reported: %v", empty.ReasonCodes)
	}

	ev := validEvidence(t, image, priv, pubPEM)
	ev.Signature.Signature = append([]byte(nil), ev.Signature.Signature...)
	ev.Signature.Signature[len(ev.Signature.Signature)-1] ^= 0xff
	ev.SBOM.Content = append(append([]byte(nil), ev.SBOM.Content...), ' ')
	ev.Trivy.Report = testTrivyReport(t, image.Name, "CRITICAL")
	verdict := EvaluateGate([]ImageRef{image}, []ImageEvidence{ev}, DefaultPolicy())
	if verdict.Passed ||
		!hasReason(verdict.ReasonCodes, ReasonSignatureInvalid) ||
		!hasReason(verdict.ReasonCodes, ReasonSBOMDigestMismatch) ||
		!hasReason(verdict.ReasonCodes, ReasonTrivyVulnerabilityBlocked) {
		t.Fatalf("component failures not aggregated: %v", verdict.ReasonCodes)
	}
	if verdict.Images[0].VulnerabilityCounts["CRITICAL"] != 1 {
		t.Fatalf("vulnerability count not retained on failure: %+v", verdict.Images[0])
	}
}
