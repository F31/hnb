package core

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Attestation failures are sentinel errors so a caller can map each to its own
// reason code instead of pattern-matching message text.
var (
	ErrManifestUnsigned          = errors.New("manifest is not signed")
	ErrManifestUnsupportedFormat = errors.New("manifest signature format is not supported")
	ErrManifestUntrustedSigner   = errors.New("manifest signer is not trusted")
	ErrManifestSignatureMismatch = errors.New("manifest signature does not bind the current manifest identity")
	ErrManifestSignatureInvalid  = errors.New("manifest signature is invalid")
	ErrManifestExpired           = errors.New("manifest version is retired")
	ErrManifestRolloutInvalid    = errors.New("manifest rollout declaration is invalid")
)

var supportedRolloutStrategies = map[string]bool{
	"immediate": true, "canary": true, "progressive": true,
}

// ManifestIdentity is the canonical, signed projection of a provider manifest.
// Qualification metadata (conformance level, evidence, expiry, resource
// requirements) is excluded so a conformance report can bind to it. The
// signature is excluded because a signature cannot sign itself.
type ManifestIdentity struct {
	ProviderID           string                `json:"provider_id"`
	Name                 string                `json:"name"`
	Version              string                `json:"version"`
	ProtocolVersion      string                `json:"protocol_version"`
	Capabilities         []string              `json:"capabilities"`
	Actions              []string              `json:"actions"`
	Permissions          map[string]any        `json:"permissions"`
	Dependencies         []ProviderDependency  `json:"dependencies"`
	Compatibility        ManifestCompatibility `json:"compatibility"`
	Rollout              ManifestRollout       `json:"rollout"`
	ExpiresAt            *time.Time            `json:"expires_at,omitempty"`
	StorageDriverPackage *StorageDriverPackage `json:"storage_driver_package,omitempty"`
}

// Digest returns the sha256 over the canonical identity encoding. Two
// manifests that differ in any security-relevant field produce different
// digests; formatting differences that JSONB round-trips introduce (nil versus
// empty slices, sub-second precision, local time zones) do not.
func (id ManifestIdentity) Digest() (string, error) {
	data, err := json.Marshal(id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data)), nil
}

// Identity returns the canonical identity of the manifest. Every slice and map
// is normalised so a nil field and an empty field produce the same digest.
func (m *ProviderManifest) Identity() ManifestIdentity {
	id := ManifestIdentity{
		ProviderID:      m.ProviderID,
		Name:            m.Name,
		Version:         m.Version,
		ProtocolVersion: m.ProtocolVersion,
		Capabilities:    normaliseStrings(m.Capabilities),
		Actions:         normaliseStrings(m.Actions),
		Permissions:     normaliseMap(m.Permissions),
		Dependencies:    normaliseDependencies(m.Dependencies),
		Compatibility:   m.Compatibility.canonical(),
		Rollout:         m.Rollout,
	}
	if m.ExpiresAt != nil {
		expires := m.ExpiresAt.UTC().Truncate(time.Second)
		id.ExpiresAt = &expires
	}
	if m.StorageDriverPackage != nil {
		id.StorageDriverPackage = m.StorageDriverPackage.canonical()
	}
	return id
}

// IdentityDigest is the digest a signer must sign and a verifier must compare.
func (m *ProviderManifest) IdentityDigest() (string, error) {
	return m.Identity().Digest()
}

func (c ManifestCompatibility) canonical() ManifestCompatibility {
	out := c
	out.CoreVersions = normaliseRanges(c.CoreVersions)
	out.KubernetesVersions = normaliseRanges(c.KubernetesVersions)
	out.UpgradeFrom = normaliseStrings(c.UpgradeFrom)
	out.RollbackTo = normaliseStrings(c.RollbackTo)
	return out
}

func (p *StorageDriverPackage) canonical() *StorageDriverPackage {
	out := *p
	out.Provisioners = normaliseStrings(p.Provisioners)
	out.Compatibility.KubernetesVersions = normaliseRanges(p.Compatibility.KubernetesVersions)
	out.Compatibility.UpgradeFromVersions = normaliseStrings(p.Compatibility.UpgradeFromVersions)
	out.Compatibility.RollbackToVersions = normaliseStrings(p.Compatibility.RollbackToVersions)
	out.Capabilities.VolumeModes = normaliseStrings(p.Capabilities.VolumeModes)
	out.Capabilities.AccessModes = normaliseStrings(p.Capabilities.AccessModes)
	out.Capabilities.CapacityTracking = normaliseStrings(p.Capabilities.CapacityTracking)
	out.RequiredComponents.CRDs = normaliseComponents(p.RequiredComponents.CRDs)
	out.RequiredComponents.Controllers = normaliseComponents(p.RequiredComponents.Controllers)
	out.ConformanceEvidence = make([]StorageConformanceEvidence, len(p.ConformanceEvidence))
	for i, evidence := range p.ConformanceEvidence {
		evidence.PassedAt = evidence.PassedAt.UTC().Truncate(time.Second)
		evidence.ExpiresAt = evidence.ExpiresAt.UTC().Truncate(time.Second)
		out.ConformanceEvidence[i] = evidence
	}
	return &out
}

func normaliseStrings(values []string) []string {
	out := make([]string, len(values))
	copy(out, values)
	return out
}

func normaliseMap(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func normaliseDependencies(values []ProviderDependency) []ProviderDependency {
	out := make([]ProviderDependency, len(values))
	copy(out, values)
	return out
}

func normaliseRanges(values []VersionRange) []VersionRange {
	out := make([]VersionRange, len(values))
	copy(out, values)
	return out
}

func normaliseComponents(values []ComponentRequirement) []ComponentRequirement {
	out := make([]ComponentRequirement, len(values))
	for i, component := range values {
		component.Versions = normaliseStrings(component.Versions)
		out[i] = component
	}
	return out
}

// SignManifestIdentity produces the signature a publisher attaches to a
// manifest. It exists so the signing and verifying paths are exercised by the
// same tests; production publishers use the same keyring as conformance.
func SignManifestIdentity(identityDigest string, keyID string, key ed25519.PrivateKey, evidenceRef string) ManifestSignature {
	return ManifestSignature{
		Format:       ManifestSignatureEd25519,
		KeyID:        keyID,
		SignedDigest: identityDigest,
		Value:        base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(identityDigest))),
		EvidenceRef:  evidenceRef,
	}
}

// Verify checks that the signature binds the given identity digest and was
// produced by a trusted key. Expiry is checked separately because it is a
// property of the manifest, not of the signature.
func (s ManifestSignature) Verify(identityDigest string, keys map[string]ed25519.PublicKey) error {
	if s.Format == "" && s.KeyID == "" && s.Value == "" && s.SignedDigest == "" {
		return ErrManifestUnsigned
	}
	if s.Format != ManifestSignatureEd25519 {
		return ErrManifestUnsupportedFormat
	}
	if s.KeyID == "" || s.SignedDigest == "" || s.Value == "" {
		return ErrManifestUnsigned
	}
	if s.SignedDigest != identityDigest {
		return ErrManifestSignatureMismatch
	}
	key := keys[s.KeyID]
	if len(key) != ed25519.PublicKeySize {
		return ErrManifestUntrustedSigner
	}
	signature, err := base64.StdEncoding.DecodeString(s.Value)
	if err != nil || !ed25519.Verify(key, []byte(s.SignedDigest), signature) {
		return ErrManifestSignatureInvalid
	}
	return nil
}

// VerifyForPlanning is the single gate a planner applies before it may pin a
// manifest: signed by a trusted key, binding the current identity, and still
// inside its declared lifetime.
func (m *ProviderManifest) VerifyForPlanning(keys map[string]ed25519.PublicKey, now time.Time) (string, error) {
	if len(keys) == 0 {
		return "", ErrManifestUntrustedSigner
	}
	digest, err := m.IdentityDigest()
	if err != nil {
		return "", ErrManifestSignatureInvalid
	}
	if err := m.Signature.Verify(digest, keys); err != nil {
		return "", err
	}
	if m.ExpiresAt != nil && !now.Before(m.ExpiresAt.UTC()) {
		return "", ErrManifestExpired
	}
	return digest, nil
}

// Validate declares whether the rollout block is usable. An undeclared
// strategy is rejected rather than treated as "immediate".
func (r ManifestRollout) Validate() error {
	if !supportedRolloutStrategies[r.Strategy] {
		return ErrManifestRolloutInvalid
	}
	if r.BatchSize < 0 || r.DwellSeconds < 0 || r.MaxUnavailable < 0 {
		return ErrManifestRolloutInvalid
	}
	if r.Strategy == "immediate" && (r.BatchSize > 0 || r.DwellSeconds > 0) {
		return ErrManifestRolloutInvalid
	}
	if r.Strategy == "progressive" && (r.BatchSize <= 0 || r.DwellSeconds <= 0) {
		return ErrManifestRolloutInvalid
	}
	return nil
}

// SupportsCore and SupportsKubernetes return true only when the manifest
// declares at least one range and the version falls inside one of them. An
// empty declaration is "no claim", which the planner must treat as a refusal
// whenever it needs the claim.
func (c ManifestCompatibility) SupportsCore(version string) bool {
	return supportsAny(c.CoreVersions, version)
}

func (c ManifestCompatibility) SupportsKubernetes(version string) bool {
	return supportsAny(c.KubernetesVersions, version)
}

func supportsAny(ranges []VersionRange, version string) bool {
	if len(ranges) == 0 || version == "" {
		return false
	}
	for _, candidate := range ranges {
		if compareLooseVersion(version, candidate.MinInclusive) >= 0 && compareLooseVersion(version, candidate.MaxExclusive) < 0 {
			return true
		}
	}
	return false
}

// compareLooseVersion compares dotted numeric versions, padding the shorter
// operand with zeros, so "1.36" is accepted where "1.36.0" is declared.
func compareLooseVersion(left, right string) int {
	leftParts := strings.Split(strings.TrimPrefix(left, "v"), ".")
	rightParts := strings.Split(strings.TrimPrefix(right, "v"), ".")
	length := len(leftParts)
	if len(rightParts) > length {
		length = len(rightParts)
	}
	for i := 0; i < length; i++ {
		leftValue := numericPart(leftParts, i)
		rightValue := numericPart(rightParts, i)
		if leftValue < rightValue {
			return -1
		}
		if leftValue > rightValue {
			return 1
		}
	}
	return 0
}

func numericPart(parts []string, index int) int {
	if index >= len(parts) {
		return 0
	}
	value, err := strconv.Atoi(parts[index])
	if err != nil || value < 0 {
		return -1
	}
	return value
}
