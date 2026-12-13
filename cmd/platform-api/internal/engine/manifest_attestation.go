package engine

import (
	"time"

	"github.com/F31/hnb/pkg/core"
)

// ManifestAttestation is what a provider resolver proved about the manifest it
// pinned. The planner does not take the resolver's word for eligibility: it
// re-checks that the attestation is present, self-consistent, unexpired and
// compatible with the intent before it may emit steps.
type ManifestAttestation struct {
	ProviderID        string                     `json:"providerId"`
	ProviderVersion   string                     `json:"providerVersion"`
	ManifestDigest    string                     `json:"manifestDigest"`
	SignerKeyID       string                     `json:"signerKeyId"`
	SignedDigest      string                     `json:"signedDigest"`
	SignatureVerified bool                       `json:"signatureVerified"`
	ManifestExpiresAt *time.Time                 `json:"manifestExpiresAt,omitempty"`
	Compatibility     core.ManifestCompatibility `json:"compatibility,omitempty"`
	Rollout           core.ManifestRollout       `json:"rollout"`
}

// attestVersionDependentActions are the lifecycle actions whose correctness
// depends on the target Kubernetes version. Removal actions are excluded on
// purpose: refusing to unmanage a target because its manifest declares no
// version range would make an unverified manifest impossible to retreat from.
var attestVersionDependentActions = map[string]bool{
	"create": true, "import": true, "upgrade": true, "node-add": true,
}

// attestRolloutRequiredActions are the actions that change something already
// running. Everything else either creates or removes a resource, so there is
// nothing to roll: an undeclared strategy is refused only where it matters.
var attestRolloutRequiredActions = map[string]bool{
	"upgrade": true, "node-add": true,
}

// verifyManifestAttestation fails closed on every ambiguity. A nil attestation
// is not "trusted by default"; it means the resolver did not prove anything.
func verifyManifestAttestation(now time.Time, provider ProviderResolution, intent *RuntimeIntent, action string) (*ManifestAttestation, error) {
	attestation := provider.Attestation
	if attestation == nil {
		return nil, &CompatibilityError{Code: CodeProviderManifestUnverified,
			Reason: "provider resolution carries no manifest attestation"}
	}
	if attestation.ProviderID != provider.ProviderID || attestation.ProviderVersion != provider.ProviderVersion ||
		attestation.ManifestDigest == "" {
		return nil, &CompatibilityError{Code: CodeProviderManifestUnverified,
			Reason: "manifest attestation does not describe the resolved provider"}
	}
	if !attestation.SignatureVerified || attestation.SignerKeyID == "" {
		return nil, &CompatibilityError{Code: CodeProviderManifestUnsigned,
			Reason: "provider manifest is not signed by a trusted key"}
	}
	if attestation.SignedDigest != attestation.ManifestDigest {
		return nil, &CompatibilityError{Code: CodeProviderManifestSignatureMismatch,
			Reason: "manifest signature does not bind the current manifest identity"}
	}
	if attestation.ManifestExpiresAt != nil && !now.Before(attestation.ManifestExpiresAt.UTC()) {
		return nil, &CompatibilityError{Code: CodeProviderManifestExpired,
			Reason: "provider manifest version is retired"}
	}
	if attestation.Rollout.Strategy == "" {
		if attestRolloutRequiredActions[action] {
			return nil, &CompatibilityError{Code: CodeProviderManifestRolloutInvalid,
				Reason: "provider manifest declares no rollout strategy for a change to a running workload"}
		}
	} else if err := attestation.Rollout.Validate(); err != nil {
		return nil, &CompatibilityError{Code: CodeProviderManifestRolloutInvalid,
			Reason: "provider manifest does not declare a usable rollout strategy"}
	}
	if len(attestation.Compatibility.KubernetesVersions) > 0 {
		version := intent.Spec.KubernetesVersion
		if version == "" {
			version = intent.Spec.DesiredVersion
		}
		if version == "" {
			if attestVersionDependentActions[action] {
				return nil, &CompatibilityError{Code: CodeProviderManifestIncompatible,
					Reason: "manifest declares Kubernetes ranges but the intent names no target version"}
			}
		} else if !attestation.Compatibility.SupportsKubernetes(version) {
			return nil, &CompatibilityError{Code: CodeProviderManifestIncompatible,
				Reason: "provider manifest does not support the target Kubernetes version"}
		}
	}
	return attestation, nil
}
