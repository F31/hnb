package engine

import (
	"strings"

	"github.com/F31/hnb/pkg/core"
)

// attested marks a fake resolution as manifest-attested so planner tests
// exercise the success path. Negative controls build the attestation by hand,
// which is the point: the planner must fail closed when any field is wrong.
func attested(resolution ProviderResolution) ProviderResolution {
	digest := "sha256:" + strings.Repeat("d", 64)
	resolution.Attestation = &ManifestAttestation{
		ProviderID:        resolution.ProviderID,
		ProviderVersion:   resolution.ProviderVersion,
		ManifestDigest:    digest,
		SignerKeyID:       "fixture-signer",
		SignedDigest:      digest,
		SignatureVerified: true,
		Rollout:           core.ManifestRollout{Strategy: "immediate"},
	}
	return resolution
}
