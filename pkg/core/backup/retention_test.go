package backup

import (
	"errors"
	"testing"
	"time"
)

func TestEvaluateRetention(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	policy := RetentionPolicy{Key: "default-7d"}
	permissive := RetentionPolicy{Key: "prune-all", AllowDeleteLastRestorePoint: true}

	cases := []struct {
		name      string
		point     RetentionPoint
		policy    RetentionPolicy
		candidate bool
		reason    RetentionReason
	}{
		{
			name:   "inside retention",
			point:  RetentionPoint{BackupID: "b-1", RetainUntil: now.Add(time.Hour)},
			policy: policy,
			reason: RetentionWithinRetention,
		},
		{
			name:      "expired backup becomes a candidate",
			point:     RetentionPoint{BackupID: "b-2", RetainUntil: now.Add(-time.Hour)},
			policy:    policy,
			candidate: true,
			reason:    RetentionExpired,
		},
		{
			name:   "explicit retention boundary is already expired",
			point:  RetentionPoint{BackupID: "b-3", RetainUntil: now},
			policy: policy,
			// RetainUntil.After(now) is false at the boundary, so this expires.
			candidate: true,
			reason:    RetentionExpired,
		},
		{
			name:      "last restore point is protected by default",
			point:     RetentionPoint{BackupID: "b-4", RetainUntil: now.Add(-24 * time.Hour), LastRestorePoint: true},
			policy:    policy,
			candidate: false,
			reason:    RetentionProtectedLastRestore,
		},
		{
			name:      "explicit policy may release the last restore point",
			point:     RetentionPoint{BackupID: "b-5", RetainUntil: now.Add(-24 * time.Hour), LastRestorePoint: true},
			policy:    permissive,
			candidate: true,
			reason:    RetentionExpired,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := EvaluateRetention(tc.point, tc.policy, now)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if decision.Candidate != tc.candidate || decision.Reason != tc.reason {
				t.Fatalf("decision = %+v, want candidate=%t reason=%s", decision, tc.candidate, tc.reason)
			}
			if decision.BackupID != tc.point.BackupID {
				t.Fatalf("backup id = %q, want %q", decision.BackupID, tc.point.BackupID)
			}
		})
	}
}

func TestEvaluateRetentionRefusesUngovernedBackup(t *testing.T) {
	_, err := EvaluateRetention(RetentionPoint{BackupID: "no-deadline"}, RetentionPolicy{}, time.Now())
	if !errors.Is(err, ErrRetainUntilUnknown) {
		t.Fatalf("a backup without retainUntil must be an error, got %v", err)
	}
}

func TestReportRetentionPreservesOrderAndFailsClosed(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	points := []RetentionPoint{
		{BackupID: "b-1", RetainUntil: now.Add(-time.Hour)},
		{BackupID: "b-2", RetainUntil: now.Add(time.Hour)},
		{BackupID: "b-3", RetainUntil: now.Add(-time.Hour), LastRestorePoint: true},
	}
	decisions, err := ReportRetention(points, RetentionPolicy{Key: "default-7d"}, now)
	if err != nil {
		t.Fatalf("ReportRetention: %v", err)
	}
	if len(decisions) != 3 {
		t.Fatalf("got %d decisions, want 3", len(decisions))
	}
	wantIDs := []string{"b-1", "b-2", "b-3"}
	wantCandidates := []bool{true, false, false}
	for i, decision := range decisions {
		if decision.BackupID != wantIDs[i] || decision.Candidate != wantCandidates[i] {
			t.Fatalf("decision %d = %+v, want id=%s candidate=%t", i, decision, wantIDs[i], wantCandidates[i])
		}
	}

	_, err = ReportRetention(append(points, RetentionPoint{BackupID: "b-4"}), RetentionPolicy{}, now)
	if !errors.Is(err, ErrRetainUntilUnknown) {
		t.Fatalf("one ungoverned backup must fail the whole report, got %v", err)
	}
}
