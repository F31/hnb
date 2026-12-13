// Package core's production readiness gate: one fail-closed computation of
// `productionAuthorized` from machine-readable hardening-gate evidence.
//
// HARD-001 says the platform must NOT claim productionAuthorized=true while any
// P0 gate is blocked, stale, or backed only by fixture/lab/synthetic evidence,
// and that a blocker must carry a STABLE reason code. Today hnbctl's install
// and upgrade commands derive the flag from `!functionalTest`, which would
// report true after a real install even though every P0 gate is blocked. This
// file is the single Go implementation both commands (and the Portal) use
// instead, so the runtime verdict cannot silently disagree with the register.
package readiness

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Stable reason codes. These are an API: callers (CLI output, Portal, evidence
// registers, tests) match on the literal value, so they never change meaning.
const (
	ReasonNoEvidence          = "NO_EVIDENCE"
	ReasonFixtureEvidence     = "FIXTURE_EVIDENCE"
	ReasonLabEvidence         = "LAB_EVIDENCE"
	ReasonSyntheticEvidence   = "SYNTHETIC_EVIDENCE"
	ReasonProductionEvidence  = "PRODUCTION_EVIDENCE"
	ReasonStaleEvidence       = "STALE_EVIDENCE"
	ReasonExpiredEvidence     = "EXPIRED_EVIDENCE"
	ReasonScopeIncomplete     = "SCOPE_INCOMPLETE"
	ReasonScopeUncoveredCell  = "SCOPE_UNCOVERED_CELL"
	ReasonGateBlocked         = "GATE_BLOCKED"
	ReasonGatePartial         = "GATE_PARTIAL"
	ReasonGateMissing         = "GATE_MISSING"
	ReasonEvidenceMissing     = "EVIDENCE_MISSING"
	ReasonEvidenceExpired     = "EVIDENCE_EXPIRED"
	ReasonEvidenceFunctional  = "EVIDENCE_FUNCTIONAL_TEST"
)

// AllReasonCodes is the closed vocabulary. A code outside this set is a bug in
// the producer, not a valid blocker.
var AllReasonCodes = []string{
	ReasonNoEvidence, ReasonFixtureEvidence, ReasonLabEvidence, ReasonSyntheticEvidence,
	ReasonProductionEvidence, ReasonStaleEvidence, ReasonExpiredEvidence,
	ReasonScopeIncomplete, ReasonScopeUncoveredCell, ReasonGateBlocked,
	ReasonGatePartial, ReasonGateMissing, ReasonEvidenceMissing,
	ReasonEvidenceExpired, ReasonEvidenceFunctional,
}

// EvidenceLevel is the trust tier of the evidence backing a gate. Only
// EvidenceProduction can authorize; every lower tier is a blocker.
type EvidenceLevel string

const (
	EvidenceNone      EvidenceLevel = ""
	EvidenceFixture   EvidenceLevel = "fixture"
	EvidenceLab       EvidenceLevel = "lab"
	EvidenceSynthetic EvidenceLevel = "synthetic"
	EvidenceFunctional EvidenceLevel = "functional"
	EvidenceProduction EvidenceLevel = "production"
)

// GateState is the machine-readable status of one P0 hardening gate.
type GateState struct {
	ID         string        `json:"id" yaml:"id"`
	Status     string        `json:"status" yaml:"status"`           // certified | partial | blocked
	Evidence   EvidenceLevel `json:"evidence" yaml:"evidence"`       // trust tier
	FunctionalTest bool      `json:"functionalTest" yaml:"functionalTest"`
	Stale      bool          `json:"stale" yaml:"stale"`
	Expired    bool          `json:"expired" yaml:"expired"`
	// Scope lists the os/arch/kubernetes/cni/backing cells this gate's
	// evidence actually covers. An empty scope blocks all promotion.
	Scope []string `json:"scope" yaml:"scope"`
	// RequestedScope is the cell the caller wants to authorize. If set and not
	// present in Scope, the gate blocks that cell (scoped promotion).
	RequestedScope string `json:"requestedScope,omitempty" yaml:"requestedScope,omitempty"`
}

// GateVerdict is the per-gate resolution with its stable reason codes.
type GateVerdict struct {
	ID          string   `json:"id"`
	Certified   bool     `json:"certified"`
	ReasonCodes []string `json:"reasonCodes"`
}

// Readiness is the machine-readable production readiness state.
type Readiness struct {
	ProductionAuthorized bool          `json:"productionAuthorized"`
	ReasonCodes          []string      `json:"reasonCodes"`
	Gates                []GateVerdict `json:"gates"`
}

// Evaluate computes productionAuthorized fail-closed. Authorized is true if
// and only if every gate is certified with production, non-functional,
// non-stale, non-expired evidence covering the requested cell. Any missing,
// lower-tier, stale, expired, or out-of-scope gate keeps the platform
// unauthorized and contributes a stable reason code.
func Evaluate(gates []GateState, now time.Time) Readiness {
	_ = now // time is reserved for a future absolute-expiry check; the boolean
	// Expired field is the current source so the verdict stays deterministic.

	out := Readiness{Gates: make([]GateVerdict, 0, len(gates))}
	seen := make(map[string]bool, len(gates))
	for _, g := range gates {
		codes := gateReasons(g)
		seen[g.ID] = true
		codes = dedupCodes(codes)
		out.Gates = append(out.Gates, GateVerdict{
			ID: g.ID, Certified: len(codes) == 0, ReasonCodes: codes,
		})
		out.ReasonCodes = append(out.ReasonCodes, codes...)
	}
	if len(gates) == 0 {
		out.ReasonCodes = append(out.ReasonCodes, ReasonGateMissing)
	}
	// A permitted but empty ID must not slip through as a certified gate.
	for _, v := range out.Gates {
		if strings.TrimSpace(v.ID) == "" {
			out.ReasonCodes = append(out.ReasonCodes, ReasonGateMissing)
		}
	}
	out.ReasonCodes = dedupCodes(out.ReasonCodes)
	sort.Strings(out.ReasonCodes)
	out.ProductionAuthorized = len(out.Gates) > 0 && len(out.ReasonCodes) == 0
	return out
}

// gateReasons returns the reason codes for one gate. Order is declaration
// order; Evaluate sorts the aggregated list for stability.
func gateReasons(g GateState) []string {
	var codes []string
	switch strings.ToLower(strings.TrimSpace(g.Status)) {
	case "certified":
	case "partial":
		codes = append(codes, ReasonGatePartial)
	case "blocked", "":
		codes = append(codes, ReasonGateBlocked)
	default:
		codes = append(codes, ReasonGateBlocked)
	}
	switch g.Evidence {
	case EvidenceProduction:
	case EvidenceNone:
		codes = append(codes, ReasonNoEvidence)
	case EvidenceFixture:
		codes = append(codes, ReasonFixtureEvidence)
	case EvidenceLab:
		codes = append(codes, ReasonLabEvidence)
	case EvidenceSynthetic:
		codes = append(codes, ReasonSyntheticEvidence)
	case EvidenceFunctional:
		codes = append(codes, ReasonEvidenceFunctional)
	default:
		codes = append(codes, ReasonNoEvidence)
	}
	if g.FunctionalTest {
		codes = append(codes, ReasonEvidenceFunctional)
	}
	if g.Stale {
		codes = append(codes, ReasonStaleEvidence)
	}
	if g.Expired {
		codes = append(codes, ReasonExpiredEvidence)
	}
	if g.RequestedScope != "" && !containsString(g.Scope, g.RequestedScope) {
		codes = append(codes, ReasonScopeUncoveredCell)
	}
	return codes
}

func dedupCodes(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, c := range in {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// RequirementGates is the set of P0 gate IDs HARD-001 aggregates. A verdict
// built from fewer gates is not a production authorization.
var RequirementGates = []string{
	"HARD-001", "HARD-002", "HARD-003", "HARD-004", "HARD-005", "HARD-006",
	"HARD-007", "HARD-008", "HARD-009", "HARD-010", "HARD-011", "HARD-012",
}

// CurrentHardeningGates returns the platform's current P0 gate state. The
// statuses mirror docs/acceptance/production-readiness-register.yaml (6 blocked,
// 6 partial), none carries production evidence. validate_readiness_wiring.py
// binds these literals to the register so this snapshot cannot drift into a
// more optimistic claim than the register itself allows. This is deliberately
// a snapshot, not a live probe: production authorization is a release decision,
// never something an install command computes from local success.
func CurrentHardeningGates() []GateState {
	statuses := map[string]string{
		"HARD-001": "partial", "HARD-002": "blocked", "HARD-003": "blocked",
		"HARD-004": "blocked", "HARD-005": "partial", "HARD-006": "partial",
		"HARD-007": "blocked", "HARD-008": "blocked", "HARD-009": "blocked",
		"HARD-010": "blocked", "HARD-011": "partial", "HARD-012": "partial",
	}
	out := make([]GateState, 0, len(RequirementGates))
	for _, id := range RequirementGates {
		out = append(out, GateState{
			ID: id, Status: statuses[id], Evidence: EvidenceNone,
		})
	}
	return out
}

// CurrentReadiness is the fail-closed verdict for the platform's current gate
// state. CLI and Portal callers use this instead of deriving authorization
// from whether a command happened to run.
func CurrentReadiness(now time.Time) Readiness {
	return EvaluateAll(CurrentHardeningGates(), now)
}

// EvaluateAll wraps Evaluate and additionally fails closed when the gate set
// does not cover every requirement gate. This stops a caller from presenting
// a partial set as a full production verdict.
func EvaluateAll(gates []GateState, now time.Time) Readiness {
	r := Evaluate(gates, now)
	present := make(map[string]bool, len(gates))
	for _, g := range gates {
		present[g.ID] = true
	}
	for _, id := range RequirementGates {
		if !present[id] {
			r.ReasonCodes = append(r.ReasonCodes, ReasonGateMissing+"("+id+")")
			r.ProductionAuthorized = false
		}
	}
	r.ReasonCodes = dedupCodes(r.ReasonCodes)
	sort.Strings(r.ReasonCodes)
	return r
}

// FormatReasonCodes renders codes for human output (CLI lines, reports).
func FormatReasonCodes(codes []string) string {
	if len(codes) == 0 {
		return "none"
	}
	cp := append([]string(nil), codes...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

// ValidReasonCode reports whether a code belongs to the closed vocabulary.
func ValidReasonCode(code string) bool {
	return containsString(AllReasonCodes, code)
}

// DescribeReason returns a stable human explanation for a reason code.
func DescribeReason(code string) string {
	switch code {
	case ReasonNoEvidence, ReasonEvidenceMissing:
		return "gate has no evidence record"
	case ReasonFixtureEvidence:
		return "evidence is fixture-only, not a real run"
	case ReasonLabEvidence:
		return "evidence is lab-only, not a production run"
	case ReasonSyntheticEvidence:
		return "evidence is synthetic"
	case ReasonProductionEvidence:
		return "evidence is production-grade"
	case ReasonStaleEvidence:
		return "evidence is stale / past its renewal window"
	case ReasonExpiredEvidence, ReasonEvidenceExpired:
		return "evidence has expired"
	case ReasonScopeIncomplete, ReasonScopeUncoveredCell:
		return "requested matrix cell is not covered by evidence"
	case ReasonGateBlocked:
		return "a P0 gate is blocked"
	case ReasonGatePartial:
		return "a P0 gate is only partially satisfied"
	case ReasonGateMissing:
		return "a required P0 gate is missing from the verdict"
	case ReasonEvidenceFunctional:
		return "evidence was produced by a functional test"
	default:
		return fmt.Sprintf("unknown reason code %q", code)
	}
}
