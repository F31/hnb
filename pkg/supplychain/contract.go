package supplychain

import (
	"encoding/json"
	"errors"
	"strings"
)

// Offline supply-chain gate contract for HARD-004 / task 4.6.
//
// This package verifies an evidence bundle that a caller already collected:
// a cosign-style key-based signature over the image digest, an SPDX or
// CycloneDX SBOM plus its manifest hash, and a Trivy JSON vulnerability
// report. It performs NO registry/OCI fetch, NO Sigstore/Rekor transparency
// log lookup, NO keyless OIDC verification and NO Trivy/cosign process
// execution. Passing this gate means "the supplied evidence is internally
// consistent and matches the lock", NOT "the release is production approved"
// and NOT "cosign/Trivy were executed here".

const (
	ContractVersion = "1.0.0"

	// SignaturePayloadType is the cosign simple-signing payload type. The
	// payload is the JSON document a key-based cosign signature covers.
	SignaturePayloadType = "cosign container image signature"

	// SignatureAlgorithmECDSAP256SHA256 is the only accepted signature
	// algorithm: cosign's default key-based ECDSA P-256 + SHA-256. RSA,
	// keyless certificates and unknown algorithms are rejected.
	SignatureAlgorithmECDSAP256SHA256 = "ecdsa-p256-sha256"

	SBOMFormatSPDXJSON      = "spdx-json"
	SBOMFormatCycloneDXJSON = "cyclonedx-json"

	TrivySchemaVersion = 2
)

// Stable reason codes. They are the audit vocabulary of the gate.
const (
	ReasonGatePassed = "GATE_PASSED"

	ReasonLockInvalid                   = "LOCK_INVALID"
	ReasonPolicyInvalid                 = "POLICY_INVALID"
	ReasonEvidenceMismatch              = "EVIDENCE_MISMATCH"
	ReasonSignatureMissing              = "SIGNATURE_MISSING"
	ReasonSignatureKeyInvalid           = "SIGNATURE_KEY_INVALID"
	ReasonSignatureAlgorithmUnsupported = "SIGNATURE_ALGORITHM_UNSUPPORTED"
	ReasonSignatureInvalid              = "SIGNATURE_INVALID"
	ReasonSignatureSubjectMismatch      = "SIGNATURE_SUBJECT_MISMATCH"

	ReasonSBOMDigestMismatch = "SBOM_DIGEST_MISMATCH"
	ReasonSBOMInvalid        = "SBOM_INVALID"
	ReasonSBOMMissing        = "SBOM_MISSING"

	ReasonTrivyInvalid              = "TRIVY_INVALID"
	ReasonTrivyMissing              = "TRIVY_MISSING"
	ReasonTrivySubjectMismatch      = "TRIVY_SUBJECT_MISMATCH"
	ReasonTrivyVulnerabilityBlocked = "TRIVY_VULNERABILITY_BLOCKED"
)

var knownSeverities = map[string]bool{
	"CRITICAL": true,
	"HIGH":     true,
	"MEDIUM":   true,
	"LOW":      true,
}

// GateError carries a stable machine-readable reason code.
type GateError struct {
	Code    string
	Message string
}

func (e *GateError) Error() string {
	return e.Code + ": " + e.Message
}

// ErrorCode extracts the stable reason code from a gate error.
func ErrorCode(err error) string {
	var ge *GateError
	if errors.As(err, &ge) {
		return ge.Code
	}
	return ""
}

// ImageRef is one locked image. Name is the repository reference without an
// @digest suffix; Digest must be a canonical sha256 digest.
type ImageRef struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

// SignatureEvidence is a detached cosign-style key-based signature over a
// simple-signing payload. PublicKeyPEM is a PKIX "PUBLIC KEY" PEM block.
type SignatureEvidence struct {
	Image        ImageRef `json:"image"`
	Algorithm    string   `json:"algorithm"`
	Payload      []byte   `json:"payload"`
	Signature    []byte   `json:"signature"`
	PublicKeyPEM []byte   `json:"publicKeyPem"`
}

// SBOMEvidence is one SBOM file plus its manifest entry. SHA256 is the
// canonical "sha256:<64 hex>" digest of Content. Packages must equal the
// number of packages/components parsed from Content.
type SBOMEvidence struct {
	Image    ImageRef `json:"image"`
	Format   string   `json:"format"`
	FileName string   `json:"fileName"`
	SHA256   string   `json:"sha256"`
	Packages int      `json:"packages"`
	Content  []byte   `json:"content"`
}

// TrivyEvidence is the raw Trivy JSON report for one image.
type TrivyEvidence struct {
	Image  ImageRef `json:"image"`
	Report []byte   `json:"report"`
}

// ImageEvidence groups all evidence for one locked image.
type ImageEvidence struct {
	Image     ImageRef           `json:"image"`
	Signature *SignatureEvidence `json:"signature,omitempty"`
	SBOM      *SBOMEvidence      `json:"sbom,omitempty"`
	Trivy     *TrivyEvidence     `json:"trivy,omitempty"`
}

// Policy is the fail-closed gate policy. RequireEveryLockedImage and
// RejectExtraEvidence are fixed to true by validatePolicy; BlockedSeverities
// must at least block CRITICAL and HIGH.
type Policy struct {
	RequireEveryLockedImage bool     `json:"requireEveryLockedImage"`
	RejectExtraEvidence     bool     `json:"rejectExtraEvidence"`
	BlockedSeverities       []string `json:"blockedSeverities"`
}

// DefaultPolicy returns the baseline gate policy.
func DefaultPolicy() Policy {
	return Policy{
		RequireEveryLockedImage: true,
		RejectExtraEvidence:     true,
		BlockedSeverities:       []string{"CRITICAL", "HIGH"},
	}
}

func (p Policy) validate() error {
	if !p.RequireEveryLockedImage || !p.RejectExtraEvidence {
		return &GateError{Code: ReasonPolicyInvalid, Message: "locked-image coverage and extra-evidence rejection cannot be disabled"}
	}
	if len(p.BlockedSeverities) == 0 {
		return &GateError{Code: ReasonPolicyInvalid, Message: "blocked severities must not be empty"}
	}
	seen := make(map[string]bool, len(p.BlockedSeverities))
	for _, sev := range p.BlockedSeverities {
		if sev != strings.ToUpper(strings.TrimSpace(sev)) || !knownSeverities[sev] {
			return &GateError{Code: ReasonPolicyInvalid, Message: "unknown or non-canonical severity " + sev}
		}
		if seen[sev] {
			return &GateError{Code: ReasonPolicyInvalid, Message: "duplicate severity " + sev}
		}
		seen[sev] = true
	}
	if !seen["CRITICAL"] || !seen["HIGH"] {
		return &GateError{Code: ReasonPolicyInvalid, Message: "CRITICAL and HIGH must always be blocked"}
	}
	return nil
}

// ImageVerdict is the per-image result. SBOMDigest is echoed only when the
// SBOM manifest hash matched; VulnerabilityCounts is populated when the
// Trivy report parsed successfully.
type ImageVerdict struct {
	Name                string         `json:"name"`
	Digest              string         `json:"digest"`
	Passed              bool           `json:"passed"`
	ReasonCodes         []string       `json:"reasonCodes"`
	SBOMDigest          string         `json:"sbomDigest,omitempty"`
	VulnerabilityCounts map[string]int `json:"vulnerabilityCounts,omitempty"`
}

// GateVerdict is the aggregate result. Passed is true only when there is at
// least one locked image and every image passes signature, SBOM and Trivy
// checks with no extra or missing evidence.
type GateVerdict struct {
	Passed      bool           `json:"passed"`
	ReasonCodes []string       `json:"reasonCodes"`
	Images      []ImageVerdict `json:"images"`
}

type simpleSigningPayload struct {
	Critical simpleSigningCritical `json:"critical"`
	Optional any                   `json:"optional"`
}

type simpleSigningCritical struct {
	Identity simpleSigningIdentity `json:"identity"`
	Image    simpleSigningImage    `json:"image"`
	Type     string                `json:"type"`
}

type simpleSigningIdentity struct {
	DockerReference string `json:"docker-reference"`
}

type simpleSigningImage struct {
	DockerManifestDigest string `json:"docker-manifest-digest"`
}

// CanonicalSignaturePayload builds the cosign simple-signing payload for an
// image. The output is deterministic, so callers and tests sign exactly the
// bytes the verifier expects.
func CanonicalSignaturePayload(image ImageRef) ([]byte, error) {
	if err := validateImageRef(image); err != nil {
		return nil, err
	}
	return json.Marshal(simpleSigningPayload{
		Critical: simpleSigningCritical{
			Identity: simpleSigningIdentity{DockerReference: image.Name},
			Image:    simpleSigningImage{DockerManifestDigest: image.Digest},
			Type:     SignaturePayloadType,
		},
		Optional: nil,
	})
}

func validateImageRef(image ImageRef) error {
	if image.Name == "" || image.Name != strings.TrimSpace(image.Name) ||
		len(image.Name) > 512 || strings.ContainsAny(image.Name, "@ \t\r\n") {
		return &GateError{Code: ReasonLockInvalid, Message: "image name must be a non-empty reference without whitespace or @digest"}
	}
	if !validSHA256Digest(image.Digest) {
		return &GateError{Code: ReasonLockInvalid, Message: "image digest must be sha256:<64 lowercase hex>"}
	}
	return nil
}

func validSHA256Digest(value string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return false
	}
	for _, r := range value[len(prefix):] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func appendUnique(codes []string, code string) []string {
	for _, existing := range codes {
		if existing == code {
			return codes
		}
	}
	if code == "" {
		return codes
	}
	return append(codes, code)
}
