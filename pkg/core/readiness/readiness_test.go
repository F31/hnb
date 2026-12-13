package readiness

import (
	"testing"
	"time"
)

func certifiedGate(id string) GateState {
	return GateState{ID: id, Status: "certified", Evidence: EvidenceProduction}
}

func allCertified() []GateState {
	out := make([]GateState, 0, len(RequirementGates))
	for _, id := range RequirementGates {
		out = append(out, certifiedGate(id))
	}
	return out
}

func hasCode(codes []string, want string) bool {
	for _, c := range codes {
		if c == want {
			return true
		}
	}
	return false
}

func TestAllProductionGatesAuthorize(t *testing.T) {
	// Positive control: proves the gate is not hard-coded to false.
	r := EvaluateAll(allCertified(), time.Now())
	if !r.ProductionAuthorized {
		t.Fatalf("fully certified production gates must authorize; codes=%v", r.ReasonCodes)
	}
	if len(r.ReasonCodes) != 0 {
		t.Fatalf("authorized verdict must have no reason codes: %v", r.ReasonCodes)
	}
	for _, g := range r.Gates {
		if !g.Certified {
			t.Fatalf("gate %s should be certified", g.ID)
		}
	}
}

func TestBlockedGateKeepsUnauthorized(t *testing.T) {
	gates := allCertified()
	gates[1].Status = "blocked"
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized {
		t.Fatal("a blocked P0 gate must keep productionAuthorized=false")
	}
	if !hasCode(r.ReasonCodes, ReasonGateBlocked) {
		t.Fatalf("missing stable code %s: %v", ReasonGateBlocked, r.ReasonCodes)
	}
	if r.Gates[1].Certified {
		t.Fatal("blocked gate must not be certified")
	}
}

func TestPartialGateKeepsUnauthorized(t *testing.T) {
	gates := allCertified()
	gates[2].Status = "partial"
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonGatePartial) {
		t.Fatalf("partial gate must block with %s: %v", ReasonGatePartial, r.ReasonCodes)
	}
}

func TestFixtureOnlyEvidenceRejected(t *testing.T) {
	gates := allCertified()
	gates[0].Evidence = EvidenceFixture
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonFixtureEvidence) {
		t.Fatalf("fixture evidence must block with %s: %v", ReasonFixtureEvidence, r.ReasonCodes)
	}
}

func TestLabAndSyntheticEvidenceRejected(t *testing.T) {
	for _, tc := range []struct {
		level EvidenceLevel
		code  string
	}{
		{EvidenceLab, ReasonLabEvidence},
		{EvidenceSynthetic, ReasonSyntheticEvidence},
		{EvidenceNone, ReasonNoEvidence},
	} {
		gates := allCertified()
		gates[0].Evidence = tc.level
		r := EvaluateAll(gates, time.Now())
		if r.ProductionAuthorized || !hasCode(r.ReasonCodes, tc.code) {
			t.Fatalf("evidence %q must block with %s: %v", tc.level, tc.code, r.ReasonCodes)
		}
	}
}

func TestFunctionalTestEvidenceRejected(t *testing.T) {
	gates := allCertified()
	gates[0].FunctionalTest = true
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonEvidenceFunctional) {
		t.Fatalf("functional-test evidence must block with %s: %v", ReasonEvidenceFunctional, r.ReasonCodes)
	}
	// Also when the tier is set to functional explicitly.
	gates = allCertified()
	gates[0].Evidence = EvidenceFunctional
	r = EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonEvidenceFunctional) {
		t.Fatalf("functional tier must block: %v", r.ReasonCodes)
	}
}

func TestStaleEvidenceRejected(t *testing.T) {
	gates := allCertified()
	gates[3].Stale = true
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonStaleEvidence) {
		t.Fatalf("stale evidence must block with %s: %v", ReasonStaleEvidence, r.ReasonCodes)
	}
}

func TestExpiredEvidenceRejected(t *testing.T) {
	gates := allCertified()
	gates[4].Expired = true
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonExpiredEvidence) {
		t.Fatalf("expired evidence must block with %s: %v", ReasonExpiredEvidence, r.ReasonCodes)
	}
}

func TestUncoveredScopeCellRejected(t *testing.T) {
	gates := allCertified()
	gates[5].Scope = []string{"ubuntu-24.04/amd64"}
	gates[5].RequestedScope = "ubuntu-26.04/arm64"
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonScopeUncoveredCell) {
		t.Fatalf("uncovered cell must block with %s: %v", ReasonScopeUncoveredCell, r.ReasonCodes)
	}
	// Covered cell on all gates authorizes.
	for i := range gates {
		gates[i].Scope = []string{"ubuntu-24.04/amd64"}
		gates[i].RequestedScope = "ubuntu-24.04/amd64"
	}
	r = EvaluateAll(gates, time.Now())
	if !r.ProductionAuthorized {
		t.Fatalf("covered cell must authorize: %v", r.ReasonCodes)
	}
}

func TestIncompleteScopeBlocked(t *testing.T) {
	gates := allCertified()
	gates[6].Scope = []string{}
	gates[6].RequestedScope = "any"
	r := EvaluateAll(gates, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonScopeUncoveredCell) {
		t.Fatalf("empty scope with a requested cell must block: %v", r.ReasonCodes)
	}
}

func TestEmptyAndPartialGateSetFailsClosed(t *testing.T) {
	r := Evaluate(nil, time.Now())
	if r.ProductionAuthorized || !hasCode(r.ReasonCodes, ReasonGateMissing) {
		t.Fatalf("empty gate set must fail closed: %v", r.ReasonCodes)
	}
	// Evaluating only a subset must not authorize via EvaluateAll.
	r = EvaluateAll(allCertified()[:3], time.Now())
	if r.ProductionAuthorized {
		t.Fatal("a 3-gate subset must not be a production verdict")
	}
	foundMissing := false
	for _, c := range r.ReasonCodes {
		if len(c) > len(ReasonGateMissing) && c[:len(ReasonGateMissing)] == ReasonGateMissing {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("subset verdict must name the missing gates: %v", r.ReasonCodes)
	}
}

func TestBlankGateIDFailsClosed(t *testing.T) {
	gates := allCertified()
	gates[7].ID = "   "
	r := EvaluateAll(gates, time.Now())
	// A blank ID cannot satisfy EvaluateAll's requirement set, so it must block.
	if r.ProductionAuthorized {
		t.Fatal("blank gate ID must not authorize")
	}
}

func TestReasonCodesAreClosedAndDescribed(t *testing.T) {
	seen := map[string]bool{}
	for _, code := range AllReasonCodes {
		if seen[code] {
			t.Fatalf("duplicate reason code %q", code)
		}
		seen[code] = true
		if !ValidReasonCode(code) {
			t.Fatalf("%q not in closed vocabulary", code)
		}
		if DescribeReason(code) == "" {
			t.Fatalf("%q has no description", code)
		}
	}
	if ValidReasonCode("NOT_A_REAL_CODE") {
		t.Fatal("unknown reason code must be rejected")
	}
	// Every code the evaluator emits must be a member of the vocabulary.
	gates := allCertified()
	gates[0].Evidence = EvidenceFixture
	gates[1].Status = "blocked"
	gates[2].Stale = true
	gates[3].Expired = true
	gates[4].FunctionalTest = true
	r := EvaluateAll(gates, time.Now())
	for _, code := range r.ReasonCodes {
		base := code
		// EvaluateAll annotates missing gates as GATE_MISSING(HARD-00x).
		for i, ch := range code {
			if ch == '(' {
				base = code[:i]
				break
			}
		}
		if !ValidReasonCode(base) {
			t.Fatalf("emitted code %q not in vocabulary", code)
		}
	}
}

func TestReasonCodesDeterministic(t *testing.T) {
	gates := allCertified()
	gates[0].Evidence = EvidenceFixture
	gates[1].Status = "blocked"
	a := EvaluateAll(gates, time.Now())
	b := EvaluateAll(gates, time.Now())
	if FormatReasonCodes(a.ReasonCodes) != FormatReasonCodes(b.ReasonCodes) {
		t.Fatal("reason codes must be deterministic")
	}
	if FormatReasonCodes(nil) != "none" {
		t.Fatal("empty reason codes must render as 'none'")
	}
}
