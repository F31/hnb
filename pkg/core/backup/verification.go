package backup

import "sort"

// CheckKey is the closed set of restore-verification checks. It mirrors the
// CHECK constraint on backup_verifications.check_key (migration 120).
type CheckKey string

const (
	CheckDataIntegrity   CheckKey = "data_integrity"
	CheckTenantIdentity  CheckKey = "tenant_identity"
	CheckSecrets         CheckKey = "secrets"
	CheckAuditContinuity CheckKey = "audit_continuity"
	CheckRTO             CheckKey = "rto"
	CheckRPO             CheckKey = "rpo"
)

// AllCheckKeys is the full closed set, in documentation order.
var AllCheckKeys = []CheckKey{
	CheckDataIntegrity,
	CheckTenantIdentity,
	CheckSecrets,
	CheckAuditContinuity,
	CheckRTO,
	CheckRPO,
}

// RequiredChecks must all be present and passing before a restore may be
// reported successful. This is the code half of the spec sentence
// "an unsuccessful verification MUST keep the restore task failed".
var RequiredChecks = []CheckKey{
	CheckDataIntegrity,
	CheckTenantIdentity,
	CheckSecrets,
	CheckAuditContinuity,
}

// BudgetChecks are measured against the declared budget instead of being
// unconditionally required to pass.
var BudgetChecks = []CheckKey{CheckRTO, CheckRPO}

// Outcome is the closed set of verdicts for a single check.
type Outcome string

const (
	OutcomePassed Outcome = "passed"
	OutcomeFailed Outcome = "failed"
)

// AllOutcomes is the outcome closed set. There is deliberately no "skipped":
// an unrun check is a missing check, and missing checks fail the restore.
var AllOutcomes = []Outcome{OutcomePassed, OutcomeFailed}

// CheckResult is one observed check.
type CheckResult struct {
	Key             CheckKey
	Outcome         Outcome
	ObservedSeconds int
	Detail          string
}

// Budget is the declared RTO/RPO for the restore, in seconds. Both are
// mandatory: a restore with no declared budget cannot be graded.
type Budget struct {
	RTOSeconds int
	RPOSeconds int
}

// VerdictReason is the closed set of grading outcomes.
type VerdictReason string

const (
	VerdictPassed           VerdictReason = "all_checks_passed"
	VerdictIncomplete       VerdictReason = "incomplete_verification"
	VerdictCheckFailed      VerdictReason = "check_failed"
	VerdictUnknownCheck     VerdictReason = "unknown_check"
	VerdictDuplicateCheck   VerdictReason = "duplicate_check"
	VerdictUnknownOutcome   VerdictReason = "unknown_outcome"
	VerdictBudgetUndeclared VerdictReason = "budget_undeclared"
	VerdictBudgetExceeded   VerdictReason = "budget_exceeded"
)

// AllVerdictReasons is the grading closed set.
var AllVerdictReasons = []VerdictReason{
	VerdictPassed,
	VerdictIncomplete,
	VerdictCheckFailed,
	VerdictUnknownCheck,
	VerdictDuplicateCheck,
	VerdictUnknownOutcome,
	VerdictBudgetUndeclared,
	VerdictBudgetExceeded,
}

// Verdict is the fail-closed grading of one restore.
type Verdict struct {
	Passed  bool
	Reason  VerdictReason
	Missing []CheckKey
	Failed  []CheckKey
}

// EvaluateRestore grades observations against a budget. It never trusts the
// caller's intention: unknown keys, duplicate keys, unknown outcomes, missing
// required checks, failed checks and undeclared or exceeded budgets all fail.
func EvaluateRestore(checks []CheckResult, budget Budget) Verdict {
	if budget.RTOSeconds <= 0 || budget.RPOSeconds <= 0 {
		return Verdict{Passed: false, Reason: VerdictBudgetUndeclared}
	}

	seen := make(map[CheckKey]CheckResult, len(checks))
	var unknown, duplicate, failed, unknownOutcome []CheckKey
	for _, check := range checks {
		if !isCheckKey(check.Key) {
			unknown = append(unknown, check.Key)
			continue
		}
		if _, exists := seen[check.Key]; exists {
			duplicate = append(duplicate, check.Key)
			continue
		}
		seen[check.Key] = check
		if !isOutcome(check.Outcome) {
			unknownOutcome = append(unknownOutcome, check.Key)
			continue
		}
		if check.Outcome != OutcomePassed {
			failed = append(failed, check.Key)
		}
	}

	if len(unknown) > 0 {
		return Verdict{Passed: false, Reason: VerdictUnknownCheck, Missing: sortedKeys(unknown)}
	}
	if len(duplicate) > 0 {
		return Verdict{Passed: false, Reason: VerdictDuplicateCheck, Missing: sortedKeys(duplicate)}
	}
	if len(unknownOutcome) > 0 {
		return Verdict{Passed: false, Reason: VerdictUnknownOutcome, Missing: sortedKeys(unknownOutcome)}
	}

	var missing []CheckKey
	for _, key := range append(append([]CheckKey{}, RequiredChecks...), BudgetChecks...) {
		if _, ok := seen[key]; !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return Verdict{Passed: false, Reason: VerdictIncomplete, Missing: sortedKeys(missing)}
	}
	if len(failed) > 0 {
		return Verdict{Passed: false, Reason: VerdictCheckFailed, Failed: sortedKeys(failed)}
	}

	var exceeded []CheckKey
	if seen[CheckRTO].ObservedSeconds > budget.RTOSeconds {
		exceeded = append(exceeded, CheckRTO)
	}
	if seen[CheckRPO].ObservedSeconds > budget.RPOSeconds {
		exceeded = append(exceeded, CheckRPO)
	}
	if len(exceeded) > 0 {
		return Verdict{Passed: false, Reason: VerdictBudgetExceeded, Failed: sortedKeys(exceeded)}
	}

	return Verdict{Passed: true, Reason: VerdictPassed}
}

func sortedKeys(keys []CheckKey) []CheckKey {
	out := append([]CheckKey(nil), keys...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func isCheckKey(key CheckKey) bool {
	for _, candidate := range AllCheckKeys {
		if candidate == key {
			return true
		}
	}
	return false
}

func isOutcome(outcome Outcome) bool {
	for _, candidate := range AllOutcomes {
		if candidate == outcome {
			return true
		}
	}
	return false
}
