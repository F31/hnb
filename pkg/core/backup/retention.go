package backup

import (
	"errors"
	"fmt"
	"time"
)

// ErrRetainUntilUnknown means a backup carries no retention deadline. It is an
// error rather than "expired": an ungoverned backup may not be deleted by
// accident, and it may not be reported as an expiry candidate either.
var ErrRetainUntilUnknown = errors.New("backup retention deadline is unset")

// RetentionReason is the closed set of retention decisions. It mirrors the
// CHECK constraint on backup_retention_evaluations.reason (migration 120).
type RetentionReason string

const (
	RetentionWithinRetention      RetentionReason = "within_retention"
	RetentionExpired              RetentionReason = "expired"
	RetentionProtectedLastRestore RetentionReason = "protected_last_restore_point"
)

// AllRetentionReasons is the retention closed set.
var AllRetentionReasons = []RetentionReason{
	RetentionWithinRetention,
	RetentionExpired,
	RetentionProtectedLastRestore,
}

// RetentionPoint is the minimum a retention pass needs to know about a backup.
type RetentionPoint struct {
	BackupID         string
	RetainUntil      time.Time
	LastRestorePoint bool
}

// RetentionPolicy is the operator's declared retention policy.
type RetentionPolicy struct {
	Key string
	// AllowDeleteLastRestorePoint is the "explicit policy" the spec requires
	// before the last verified restore point may be pruned. Default false.
	AllowDeleteLastRestorePoint bool
}

// RetentionDecision is a *report*, never a deletion. Candidate true means the
// backup may be expired by a separate, audited pass.
type RetentionDecision struct {
	BackupID  string
	Candidate bool
	Reason    RetentionReason
}

// EvaluateRetention decides one backup. It refuses to grade a backup with no
// deadline, keeps everything still inside retention, and protects the last
// restore point unless the policy explicitly allows removing it.
func EvaluateRetention(point RetentionPoint, policy RetentionPolicy, now time.Time) (RetentionDecision, error) {
	if point.RetainUntil.IsZero() {
		return RetentionDecision{}, fmt.Errorf("%w: backup %q", ErrRetainUntilUnknown, point.BackupID)
	}
	if point.RetainUntil.After(now) {
		return RetentionDecision{BackupID: point.BackupID, Candidate: false, Reason: RetentionWithinRetention}, nil
	}
	if point.LastRestorePoint && !policy.AllowDeleteLastRestorePoint {
		return RetentionDecision{BackupID: point.BackupID, Candidate: false, Reason: RetentionProtectedLastRestore}, nil
	}
	return RetentionDecision{BackupID: point.BackupID, Candidate: true, Reason: RetentionExpired}, nil
}

// ReportRetention grades a whole backup set, preserving input order.
func ReportRetention(points []RetentionPoint, policy RetentionPolicy, now time.Time) ([]RetentionDecision, error) {
	decisions := make([]RetentionDecision, 0, len(points))
	for _, point := range points {
		decision, err := EvaluateRetention(point, policy, now)
		if err != nil {
			return nil, err
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}
