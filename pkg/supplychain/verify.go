package supplychain

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strings"
)

func validateBlockedSeverities(blocked []string) (map[string]bool, error) {
	if len(blocked) == 0 {
		return nil, &GateError{Code: ReasonPolicyInvalid, Message: "blocked severities must not be empty"}
	}
	set := make(map[string]bool, len(blocked))
	for _, sev := range blocked {
		if sev != strings.ToUpper(strings.TrimSpace(sev)) || !knownSeverities[sev] {
			return nil, &GateError{Code: ReasonPolicyInvalid, Message: "unknown or non-canonical severity " + sev}
		}
		if set[sev] {
			return nil, &GateError{Code: ReasonPolicyInvalid, Message: "duplicate severity " + sev}
		}
		set[sev] = true
	}
	if !set["CRITICAL"] || !set["HIGH"] {
		return nil, &GateError{Code: ReasonPolicyInvalid, Message: "CRITICAL and HIGH must always be blocked"}
	}
	return set, nil
}

func parseECDSAP256PublicKey(pemBytes []byte) (*ecdsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, &GateError{Code: ReasonSignatureKeyInvalid, Message: "public key must be a PKIX PUBLIC KEY PEM block"}
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, &GateError{Code: ReasonSignatureKeyInvalid, Message: "parse public key: " + err.Error()}
	}
	pub, ok := key.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, &GateError{Code: ReasonSignatureKeyInvalid, Message: "only ECDSA P-256 public keys are accepted"}
	}
	return pub, nil
}

// VerifySignature verifies a detached key-based cosign-style signature over
// the image's simple-signing payload. The payload's docker-reference and
// docker-manifest-digest must match image exactly; the signature must be a
// valid ECDSA P-256 ASN.1 signature over SHA-256(payload).
//
// This is an offline verification of supplied evidence, not an OCI/registry
// cosign lookup and not keyless Sigstore verification.
func VerifySignature(image ImageRef, ev SignatureEvidence) error {
	if err := validateImageRef(image); err != nil {
		return err
	}
	if ev.Image != image {
		return &GateError{Code: ReasonSignatureSubjectMismatch, Message: "signature evidence image does not match the locked image"}
	}
	if ev.Algorithm != SignatureAlgorithmECDSAP256SHA256 {
		return &GateError{Code: ReasonSignatureAlgorithmUnsupported, Message: "only " + SignatureAlgorithmECDSAP256SHA256 + " is accepted"}
	}
	pub, err := parseECDSAP256PublicKey(ev.PublicKeyPEM)
	if err != nil {
		return err
	}
	if len(ev.Payload) == 0 || len(ev.Signature) == 0 {
		return &GateError{Code: ReasonSignatureInvalid, Message: "payload and signature must be non-empty"}
	}
	var payload simpleSigningPayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return &GateError{Code: ReasonSignatureInvalid, Message: "payload is not valid JSON: " + err.Error()}
	}
	if payload.Critical.Type != SignaturePayloadType ||
		payload.Critical.Identity.DockerReference != image.Name ||
		payload.Critical.Image.DockerManifestDigest != image.Digest {
		return &GateError{Code: ReasonSignatureSubjectMismatch, Message: "signed subject does not match the locked image reference and digest"}
	}
	digest := sha256.Sum256(ev.Payload)
	if !ecdsa.VerifyASN1(pub, digest[:], ev.Signature) {
		return &GateError{Code: ReasonSignatureInvalid, Message: "signature does not verify for the supplied public key and payload"}
	}
	return nil
}

type spdxDocument struct {
	SPDXVersion       string            `json:"spdxVersion"`
	DocumentNamespace string            `json:"documentNamespace"`
	Packages          []json.RawMessage `json:"packages"`
}

type cycloneDXDocument struct {
	BOMFormat   string            `json:"bomFormat"`
	SpecVersion string            `json:"specVersion"`
	Components  []json.RawMessage `json:"components"`
}

func expectedSBOMFileName(image ImageRef, format string) string {
	base := strings.ReplaceAll(image.Name, "/", "_")
	switch format {
	case SBOMFormatSPDXJSON:
		return base + ".spdx.json"
	case SBOMFormatCycloneDXJSON:
		return base + ".cdx.json"
	default:
		return ""
	}
}

// VerifySBOM verifies an SBOM evidence entry: the manifest hash must match
// Content, the file name must follow the lock name convention, the document
// must parse as SPDX or CycloneDX JSON and its package count must match the
// manifest entry and be greater than zero.
func VerifySBOM(image ImageRef, ev SBOMEvidence) error {
	if err := validateImageRef(image); err != nil {
		return err
	}
	if ev.Image != image {
		return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM evidence image does not match the locked image"}
	}
	if ev.Format != SBOMFormatSPDXJSON && ev.Format != SBOMFormatCycloneDXJSON {
		return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM format must be spdx-json or cyclonedx-json"}
	}
	if expected := expectedSBOMFileName(image, ev.Format); ev.FileName != expected {
		return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM file name must be " + expected}
	}
	if len(ev.Content) == 0 {
		return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM content must be non-empty"}
	}
	sum := sha256.Sum256(ev.Content)
	actual := "sha256:" + hex.EncodeToString(sum[:])
	if ev.SHA256 != actual {
		return &GateError{Code: ReasonSBOMDigestMismatch, Message: "SBOM manifest sha256 does not match content"}
	}
	if ev.Packages <= 0 {
		return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM package count must be positive"}
	}
	switch ev.Format {
	case SBOMFormatSPDXJSON:
		var doc spdxDocument
		if err := json.Unmarshal(ev.Content, &doc); err != nil {
			return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM is not valid SPDX JSON: " + err.Error()}
		}
		if !strings.HasPrefix(doc.SPDXVersion, "SPDX-") || doc.DocumentNamespace == "" ||
			len(doc.Packages) == 0 || len(doc.Packages) != ev.Packages {
			return &GateError{Code: ReasonSBOMInvalid, Message: "SPDX document lacks version/namespace/packages or package count differs from manifest"}
		}
	default:
		var doc cycloneDXDocument
		if err := json.Unmarshal(ev.Content, &doc); err != nil {
			return &GateError{Code: ReasonSBOMInvalid, Message: "SBOM is not valid CycloneDX JSON: " + err.Error()}
		}
		if doc.BOMFormat != "CycloneDX" || doc.SpecVersion == "" ||
			len(doc.Components) == 0 || len(doc.Components) != ev.Packages {
			return &GateError{Code: ReasonSBOMInvalid, Message: "CycloneDX document lacks format/specVersion/components or component count differs from manifest"}
		}
	}
	return nil
}

type trivyReport struct {
	SchemaVersion int           `json:"SchemaVersion"`
	ArtifactName  string        `json:"ArtifactName"`
	ArtifactType  string        `json:"ArtifactType"`
	Results       []trivyResult `json:"Results"`
}

type trivyResult struct {
	Target          string               `json:"Target"`
	Class           string               `json:"Class"`
	Type            string               `json:"Type"`
	Vulnerabilities []trivyVulnerability `json:"Vulnerabilities"`
}

type trivyVulnerability struct {
	VulnerabilityID  string `json:"VulnerabilityID"`
	PkgName          string `json:"PkgName"`
	InstalledVersion string `json:"InstalledVersion"`
	FixedVersion     string `json:"FixedVersion"`
	Severity         string `json:"Severity"`
}

func trivyArtifactMatches(image ImageRef, artifact string) bool {
	return artifact == image.Name || artifact == image.Name+"@"+image.Digest
}

// EvaluateTrivy parses a Trivy JSON report and returns vulnerability counts
// per severity. The report must be schema version 2, describe the locked
// image, contain an explicit Results array (null/missing is rejected) and use
// only the closed severity set CRITICAL/HIGH/MEDIUM/LOW; UNKNOWN or any other
// value fails closed. Any blocked severity fails the image.
func EvaluateTrivy(image ImageRef, report []byte, blocked []string) (map[string]int, error) {
	if err := validateImageRef(image); err != nil {
		return nil, err
	}
	blockedSet, err := validateBlockedSeverities(blocked)
	if err != nil {
		return nil, err
	}
	if len(report) == 0 {
		return nil, &GateError{Code: ReasonTrivyInvalid, Message: "Trivy report must be non-empty"}
	}
	var parsed trivyReport
	if err := json.Unmarshal(report, &parsed); err != nil {
		return nil, &GateError{Code: ReasonTrivyInvalid, Message: "Trivy report is not valid JSON: " + err.Error()}
	}
	if parsed.SchemaVersion != TrivySchemaVersion || strings.TrimSpace(parsed.ArtifactName) == "" || parsed.Results == nil {
		return nil, &GateError{Code: ReasonTrivyInvalid, Message: "Trivy report requires SchemaVersion 2, ArtifactName and an explicit Results array"}
	}
	if !trivyArtifactMatches(image, parsed.ArtifactName) {
		return nil, &GateError{Code: ReasonTrivySubjectMismatch, Message: "Trivy ArtifactName does not match the locked image"}
	}
	counts := make(map[string]int)
	blockedCount := 0
	for _, result := range parsed.Results {
		if strings.TrimSpace(result.Target) == "" {
			return nil, &GateError{Code: ReasonTrivyInvalid, Message: "Trivy result is missing Target"}
		}
		for _, vuln := range result.Vulnerabilities {
			if strings.TrimSpace(vuln.VulnerabilityID) == "" {
				return nil, &GateError{Code: ReasonTrivyInvalid, Message: "vulnerability entry is missing VulnerabilityID"}
			}
			sev := vuln.Severity
			if sev != strings.ToUpper(strings.TrimSpace(sev)) || !knownSeverities[sev] {
				return counts, &GateError{Code: ReasonTrivyInvalid, Message: "unknown or non-canonical severity " + sev}
			}
			counts[sev]++
			if blockedSet[sev] {
				blockedCount++
			}
		}
	}
	if blockedCount > 0 {
		return counts, &GateError{Code: ReasonTrivyVulnerabilityBlocked, Message: "Trivy report contains blocked vulnerabilities"}
	}
	return counts, nil
}

// EvaluateGate verifies signature, SBOM and Trivy evidence for every locked
// image. It is fail-closed: an empty lock, invalid policy, missing or extra
// evidence, any component failure or a blocked vulnerability makes the whole
// gate fail.
func EvaluateGate(lock []ImageRef, evidence []ImageEvidence, policy Policy) GateVerdict {
	if err := policy.validate(); err != nil {
		return GateVerdict{Passed: false, ReasonCodes: []string{ErrorCode(err)}}
	}
	if len(lock) == 0 {
		return GateVerdict{Passed: false, ReasonCodes: []string{ReasonLockInvalid}}
	}
	lockByName := make(map[string]ImageRef, len(lock))
	for _, image := range lock {
		if err := validateImageRef(image); err != nil {
			return GateVerdict{Passed: false, ReasonCodes: []string{ReasonLockInvalid}}
		}
		if _, exists := lockByName[image.Name]; exists {
			return GateVerdict{Passed: false, ReasonCodes: []string{ReasonLockInvalid}}
		}
		lockByName[image.Name] = image
	}

	evidenceByName := make(map[string]ImageEvidence, len(evidence))
	topReasons := make([]string, 0)
	for _, item := range evidence {
		if _, exists := evidenceByName[item.Image.Name]; exists {
			topReasons = appendUnique(topReasons, ReasonEvidenceMismatch)
			continue
		}
		if _, locked := lockByName[item.Image.Name]; !locked {
			topReasons = appendUnique(topReasons, ReasonEvidenceMismatch)
			continue
		}
		evidenceByName[item.Image.Name] = item
	}

	verdicts := make([]ImageVerdict, 0, len(lock))
	for _, image := range lock {
		verdict := ImageVerdict{Name: image.Name, Digest: image.Digest}
		ev, ok := evidenceByName[image.Name]
		if !ok {
			verdict.ReasonCodes = []string{ReasonEvidenceMismatch}
			topReasons = appendUnique(topReasons, ReasonEvidenceMismatch)
			verdicts = append(verdicts, verdict)
			continue
		}
		if ev.Image != image {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ReasonEvidenceMismatch)
		}
		if ev.Signature == nil {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ReasonSignatureMissing)
		} else if err := VerifySignature(image, *ev.Signature); err != nil {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ErrorCode(err))
		}
		if ev.SBOM == nil {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ReasonSBOMMissing)
		} else if err := VerifySBOM(image, *ev.SBOM); err != nil {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ErrorCode(err))
		} else {
			verdict.SBOMDigest = ev.SBOM.SHA256
		}
		if ev.Trivy == nil {
			verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ReasonTrivyMissing)
		} else {
			counts, err := EvaluateTrivy(image, ev.Trivy.Report, policy.BlockedSeverities)
			verdict.VulnerabilityCounts = counts
			if err != nil {
				verdict.ReasonCodes = appendUnique(verdict.ReasonCodes, ErrorCode(err))
			}
		}
		verdict.Passed = len(verdict.ReasonCodes) == 0
		for _, code := range verdict.ReasonCodes {
			topReasons = appendUnique(topReasons, code)
		}
		verdicts = append(verdicts, verdict)
	}

	if len(topReasons) > 0 {
		return GateVerdict{Passed: false, ReasonCodes: topReasons, Images: verdicts}
	}
	return GateVerdict{Passed: true, ReasonCodes: []string{ReasonGatePassed}, Images: verdicts}
}
