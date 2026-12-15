package toolkit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/F31/hnb/pkg/supplychain"
)

// Supply-chain preflight wiring for HARD-004 / task 4.6.
//
// hnbctl release verify/register may evaluate a caller-supplied evidence
// bundle (cosign-style signature, SPDX/CycloneDX SBOM and Trivy JSON report)
// against the locked images using the offline pkg/supplychain verifier. The
// check is opt-in: without --supply-chain-evidence the release closure is
// verified exactly as before and the gate is reported as not evaluated. No
// cosign/Trivy process is run, no registry or transparency log is queried and
// nothing here authorizes a production release.

// LockImageRefs maps every locked image to the verifier's exact subject
// identity (docker reference + digest). Empty/duplicate references fail closed
// rather than producing a partial lock subset.
func LockImageRefs(lock *ReleaseLock) ([]supplychain.ImageRef, error) {
	if lock == nil {
		return nil, fmt.Errorf("release lock is nil")
	}
	if len(lock.Images) == 0 {
		return nil, fmt.Errorf("lock contains no images")
	}
	refs := make([]supplychain.ImageRef, 0, len(lock.Images))
	seen := make(map[string]bool, len(lock.Images))
	for i, image := range lock.Images {
		ref := strings.TrimSpace(image.Ref)
		digest := strings.TrimSpace(image.Digest)
		if ref == "" || digest == "" {
			return nil, fmt.Errorf("images[%d] has no locked reference or digest", i)
		}
		if seen[ref] {
			return nil, fmt.Errorf("duplicate locked image reference %q", ref)
		}
		seen[ref] = true
		refs = append(refs, supplychain.ImageRef{Name: ref, Digest: digest})
	}
	return refs, nil
}

// LoadSupplyChainEvidence reads one regular, non-symlink evidence bundle file
// with a hard size bound and strict JSON decoding.
func LoadSupplyChainEvidence(path string) ([]supplychain.ImageEvidence, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("supply-chain evidence path is required")
	}
	before, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect supply-chain evidence: %w", err)
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("supply-chain evidence path must not be a symlink")
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("supply-chain evidence path must be a regular file")
	}
	if before.Size() > supplychain.MaxEvidenceBundleBytes {
		return nil, fmt.Errorf("supply-chain evidence exceeds %d bytes", supplychain.MaxEvidenceBundleBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open supply-chain evidence: %w", err)
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat supply-chain evidence: %w", err)
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, fmt.Errorf("supply-chain evidence changed while opening")
	}
	if after.Size() > supplychain.MaxEvidenceBundleBytes {
		return nil, fmt.Errorf("supply-chain evidence exceeds %d bytes", supplychain.MaxEvidenceBundleBytes)
	}
	raw, err := io.ReadAll(io.LimitReader(file, supplychain.MaxEvidenceBundleBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read supply-chain evidence: %w", err)
	}
	if int64(len(raw)) > supplychain.MaxEvidenceBundleBytes {
		return nil, fmt.Errorf("supply-chain evidence exceeds %d bytes", supplychain.MaxEvidenceBundleBytes)
	}
	evidence, err := supplychain.DecodeEvidenceBundle(raw)
	if err != nil {
		var gateErr *supplychain.GateError
		if errors.As(err, &gateErr) {
			return nil, err
		}
		return nil, fmt.Errorf("decode supply-chain evidence: %w", err)
	}
	return evidence, nil
}

// EvaluateReleaseSupplyChain runs the offline supply-chain gate over every
// locked image with the supplied evidence bundle. A non-nil error means the
// input itself was rejected; the caller must also treat verdict.Passed==false
// as a failure carrying verdict.ReasonCodes.
func EvaluateReleaseSupplyChain(lock *ReleaseLock, evidencePath string) (supplychain.GateVerdict, error) {
	refs, err := LockImageRefs(lock)
	if err != nil {
		return supplychain.GateVerdict{}, err
	}
	evidence, err := LoadSupplyChainEvidence(evidencePath)
	if err != nil {
		return supplychain.GateVerdict{}, err
	}
	return supplychain.EvaluateGate(refs, evidence, supplychain.DefaultPolicy()), nil
}
