package supplychain

import (
	"bytes"
	"encoding/json"
	"io"
)

// Evidence bundle decoding for a caller-collected evidence file (task 4.6
// CLI preflight wiring). A bundle is strict JSON: unknown fields, trailing
// content, an unknown schema id, empty image list or empty file are all
// rejected fail-closed. Decoding does not weaken EvaluateGate: the decoded
// evidence still has to cover every locked image with signature, SBOM and
// Trivy report.

const (
	// EvidenceBundleSchemaVersion is the schema id of an evidence bundle file.
	EvidenceBundleSchemaVersion = "hnb.supply-chain-evidence/v1"

	// MaxEvidenceBundleBytes is the maximum accepted bundle size. The loader
	// in the CLI wrapper refuses anything larger instead of trimming it.
	MaxEvidenceBundleBytes = 64 << 20
)

// EvidenceBundle groups the per-image evidence supplied to EvaluateGate.
type EvidenceBundle struct {
	SchemaVersion string          `json:"schemaVersion"`
	Images        []ImageEvidence `json:"images"`
}

// DecodeEvidenceBundle strictly decodes an evidence bundle document.
func DecodeEvidenceBundle(data []byte) ([]ImageEvidence, error) {
	if len(data) == 0 {
		return nil, &GateError{Code: ReasonEvidenceMismatch, Message: "evidence bundle is empty"}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var bundle EvidenceBundle
	if err := dec.Decode(&bundle); err != nil {
		return nil, &GateError{Code: ReasonEvidenceMismatch, Message: "evidence bundle is not strict JSON: " + err.Error()}
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, &GateError{Code: ReasonEvidenceMismatch, Message: "evidence bundle has trailing content"}
	}
	if bundle.SchemaVersion != EvidenceBundleSchemaVersion {
		return nil, &GateError{Code: ReasonEvidenceMismatch, Message: "unsupported evidence bundle schemaVersion"}
	}
	if len(bundle.Images) == 0 {
		return nil, &GateError{Code: ReasonEvidenceMismatch, Message: "evidence bundle contains no images"}
	}
	return bundle.Images, nil
}
