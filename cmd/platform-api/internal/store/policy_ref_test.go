package store

import (
	"errors"
	"testing"
)

// TestSplitPolicyVersion pins the parse rule used for the policy reference
// columns added by migration 118. The label comes from the IAM permission
// snapshot, so a mis-parse would attach an Operation to the wrong policy.
func TestSplitPolicyVersion(t *testing.T) {
	cases := []struct {
		label   string
		key     string
		version int64
		ok      bool
	}{
		{"default:1", "default", 1, true},
		{"tenant-guardrails:42", "tenant-guardrails", 42, true},
		// The key may contain colons; the split happens at the last one so the
		// numeric version suffix is always the version.
		{"team:prod:policies:7", "team:prod:policies", 7, true},
		{"default:0", "", 0, false},
		{"default:-3", "", 0, false},
		{"default:", "", 0, false},
		{"default", "", 0, false},
		{":1", "", 0, false},
		{" :1", "", 0, false},
		{"default:1x", "", 0, false},
	}
	for _, c := range cases {
		key, version, ok := splitPolicyVersion(c.label)
		if ok != c.ok || key != c.key || version != c.version {
			t.Errorf("splitPolicyVersion(%q) = (%q, %d, %v), want (%q, %d, %v)",
				c.label, key, version, ok, c.key, c.version, c.ok)
		}
	}
}

// TestPolicyRefColumnsAreNullWhenAbsent guards the all-or-none CHECK in
// migration 118: every column must be SQL NULL, never "", when there is no
// reference.
func TestPolicyRefColumnsAreNullWhenAbsent(t *testing.T) {
	for name, value := range map[string]any{
		"policyKey":      policyKeyArg(nil),
		"policyVersion":  policyVersionArg(nil),
		"policyDecision": policyDecisionArg(nil),
		"staleOutcome":   nullIfEmpty(""),
		"staleOutcomeWs": nullIfEmpty("   "),
	} {
		if value != nil {
			t.Errorf("%s = %v, want NULL", name, value)
		}
	}

	ref := &operationPolicyRef{Key: "default", Version: 3, Decision: "allow"}
	if policyKeyArg(ref) != "default" || policyVersionArg(ref) != int64(3) || policyDecisionArg(ref) != "allow" {
		t.Fatal("a present reference must be written verbatim")
	}
	if nullIfEmpty("require_approval") != "require_approval" {
		t.Fatal("a non-empty stale outcome must not be dropped")
	}
}

// TestErrPolicyVersionMalformedIsDistinguishable keeps the submission layer able
// to tell a bad label from a database failure.
func TestErrPolicyVersionMalformedIsDistinguishable(t *testing.T) {
	wrapped := errors.Join(ErrPolicyVersionMalformed, errors.New("detail"))
	if !errors.Is(wrapped, ErrPolicyVersionMalformed) {
		t.Fatal("ErrPolicyVersionMalformed must survive wrapping")
	}
}
