package backup

import (
	"reflect"
	"testing"
)

func passingChecks() []CheckResult {
	return []CheckResult{
		{Key: CheckDataIntegrity, Outcome: OutcomePassed},
		{Key: CheckTenantIdentity, Outcome: OutcomePassed},
		{Key: CheckSecrets, Outcome: OutcomePassed},
		{Key: CheckAuditContinuity, Outcome: OutcomePassed},
		{Key: CheckRTO, Outcome: OutcomePassed, ObservedSeconds: 640},
		{Key: CheckRPO, Outcome: OutcomePassed, ObservedSeconds: 60},
	}
}

func replace(checks []CheckResult, key CheckKey, mutate func(*CheckResult)) []CheckResult {
	out := append([]CheckResult(nil), checks...)
	for i := range out {
		if out[i].Key == key {
			mutate(&out[i])
		}
	}
	return out
}

func without(checks []CheckResult, key CheckKey) []CheckResult {
	out := make([]CheckResult, 0, len(checks))
	for _, check := range checks {
		if check.Key != key {
			out = append(out, check)
		}
	}
	return out
}

func TestEvaluateRestorePassesOnlyWhenEverythingIsSatisfied(t *testing.T) {
	budget := Budget{RTOSeconds: 900, RPOSeconds: 300}
	verdict := EvaluateRestore(passingChecks(), budget)
	if !verdict.Passed || verdict.Reason != VerdictPassed {
		t.Fatalf("complete passing set must pass, got %+v", verdict)
	}

	// Observing exactly the budget is inside the budget.
	boundary := replace(passingChecks(), CheckRTO, func(c *CheckResult) { c.ObservedSeconds = 900 })
	if verdict := EvaluateRestore(boundary, budget); !verdict.Passed {
		t.Fatalf("RTO at the declared budget must pass, got %+v", verdict)
	}
}

func TestEvaluateRestoreFailsClosed(t *testing.T) {
	budget := Budget{RTOSeconds: 900, RPOSeconds: 300}

	cases := []struct {
		name    string
		checks  []CheckResult
		budget  Budget
		reason  VerdictReason
		missing []CheckKey
		failed  []CheckKey
	}{
		{
			name:   "undeclared budget cannot be graded",
			checks: passingChecks(),
			budget: Budget{},
			reason: VerdictBudgetUndeclared,
		},
		{
			name:   "empty observations are incomplete",
			checks: nil,
			budget: budget,
			reason: VerdictIncomplete,
		},
		{
			name:    "missing required check",
			checks:  without(passingChecks(), CheckSecrets),
			budget:  budget,
			reason:  VerdictIncomplete,
			missing: []CheckKey{CheckSecrets},
		},
		{
			name:   "failed required check",
			checks: replace(passingChecks(), CheckAuditContinuity, func(c *CheckResult) { c.Outcome = OutcomeFailed }),
			budget: budget,
			reason: VerdictCheckFailed,
			failed: []CheckKey{CheckAuditContinuity},
		},
		{
			name:   "rto exceeded",
			checks: replace(passingChecks(), CheckRTO, func(c *CheckResult) { c.ObservedSeconds = 901 }),
			budget: budget,
			reason: VerdictBudgetExceeded,
			failed: []CheckKey{CheckRTO},
		},
		{
			name:   "rpo exceeded",
			checks: replace(passingChecks(), CheckRPO, func(c *CheckResult) { c.ObservedSeconds = 301 }),
			budget: budget,
			reason: VerdictBudgetExceeded,
			failed: []CheckKey{CheckRPO},
		},
		{
			name: "unknown check key",
			checks: append(passingChecks(), CheckResult{
				Key: "row_count", Outcome: OutcomePassed,
			}),
			budget:  budget,
			reason:  VerdictUnknownCheck,
			missing: []CheckKey{"row_count"},
		},
		{
			name: "duplicate check key",
			checks: append(passingChecks(), CheckResult{
				Key: CheckSecrets, Outcome: OutcomeFailed,
			}),
			budget:  budget,
			reason:  VerdictDuplicateCheck,
			missing: []CheckKey{CheckSecrets},
		},
		{
			name:    "skipped is not an outcome",
			checks:  replace(passingChecks(), CheckRPO, func(c *CheckResult) { c.Outcome = "skipped" }),
			budget:  budget,
			reason:  VerdictUnknownOutcome,
			missing: []CheckKey{CheckRPO},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verdict := EvaluateRestore(tc.checks, tc.budget)
			if verdict.Passed {
				t.Fatalf("expected a failing verdict, got %+v", verdict)
			}
			if verdict.Reason != tc.reason {
				t.Fatalf("reason = %q, want %q (%+v)", verdict.Reason, tc.reason, verdict)
			}
			if tc.missing != nil && !reflect.DeepEqual(verdict.Missing, tc.missing) {
				t.Fatalf("missing = %v, want %v", verdict.Missing, tc.missing)
			}
			if tc.failed != nil && !reflect.DeepEqual(verdict.Failed, tc.failed) {
				t.Fatalf("failed = %v, want %v", verdict.Failed, tc.failed)
			}
		})
	}
}

func TestAllCheckKeysCoverRequiredAndBudget(t *testing.T) {
	for _, key := range append(append([]CheckKey{}, RequiredChecks...), BudgetChecks...) {
		found := false
		for _, candidate := range AllCheckKeys {
			if candidate == key {
				found = true
			}
		}
		if !found {
			t.Fatalf("check %q is required but absent from AllCheckKeys", key)
		}
	}
	if len(AllCheckKeys) != len(RequiredChecks)+len(BudgetChecks) {
		t.Fatalf("AllCheckKeys has %d entries, expected %d", len(AllCheckKeys), len(RequiredChecks)+len(BudgetChecks))
	}
}
