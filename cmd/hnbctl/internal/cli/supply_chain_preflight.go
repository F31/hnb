package cli

import (
	"strings"

	"github.com/F31/hnb/cmd/hnbctl/internal/toolkit"
	"github.com/F31/hnb/pkg/supplychain"
)

// evaluateSupplyChainPreflight is the single opt-in entry point for the
// offline supply-chain gate. Without an evidence path the gate is NOT
// evaluated and the caller proceeds exactly as before. When a path is
// supplied, input, signature, SBOM or Trivy failures fail closed. Callers must
// invoke it before rendering, applying, creating a run directory or touching a
// cluster/platform; it never runs cosign/Trivy/Syft and never authorizes a
// production release.
func evaluateSupplyChainPreflight(lock *toolkit.ReleaseLock, evidencePath string) (string, *supplychain.GateVerdict, Result) {
	evidencePath = strings.TrimSpace(evidencePath)
	if evidencePath == "" {
		return "not-evaluated", nil, success("")
	}
	verdict, err := toolkit.EvaluateReleaseSupplyChain(lock, evidencePath)
	if err != nil {
		return "", nil, fail(ReasonInvalidConfig, "supply-chain gate input rejected: "+err.Error())
	}
	if !verdict.Passed {
		return "", nil, fail(ReasonInvalidConfig, "supply-chain gate failed: "+strings.Join(verdict.ReasonCodes, ","))
	}
	return "passed", &verdict, success("")
}
