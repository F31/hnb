package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// AppendSecurityAudit writes one append-only security audit event.
//
// The policy version label (`<policy_key>:<version>`) is resolved to
// `authorization_policy_versions.id` so the event references the decision by
// identity. When the version is not materialised as a row -- the built-in
// default policy is served from the IAM snapshot -- `policy_version_id` stays
// NULL and the label survives in `detail`; the reference is never invented.
//
// `ResourceKind` is written as NULL when the caller does not declare one. It is
// deliberately not defaulted: a guessed resource kind is worse than an absent
// one, and this function used to hardcode `runtimeTarget` for every event
// including secret registration.
func (s *PGStore) AppendSecurityAudit(ctx context.Context, record SecurityAuditRecord) error {
	detail, err := json.Marshal(record.Detail)
	if err != nil {
		return err
	}
	var policyVersionID any
	if label := strings.TrimSpace(record.PolicyVersion); label != "" {
		key, version, ok := splitPolicyVersion(label)
		if ok {
			var id string
			err := s.db.QueryRowContext(ctx, `
				SELECT id FROM authorization_policy_versions
				WHERE tenant_id = $1 AND policy_key = $2 AND version = $3`,
				record.TenantID, key, version).Scan(&id)
			switch {
			case err == nil:
				policyVersionID = id
			case errors.Is(err, sql.ErrNoRows):
			default:
				return err
			}
		}
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO security_audit_events (
			tenant_id, subject_id, event_type, decision, reason_code, action,
			resource_kind, resource_id, scope, correlation_id, trace_id, outcome, detail,
			policy_version_id
		) VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),NULLIF($8,''),'{}',$9,$10,$11,$12,$13)`,
		record.TenantID, record.SubjectID, record.EventType, record.Decision, record.ReasonCode,
		record.Action, record.ResourceKind, record.ResourceID, record.CorrelationID, record.TraceID,
		record.Outcome, string(detail), policyVersionID)
	return err
}
