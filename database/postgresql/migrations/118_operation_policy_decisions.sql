-- Migration: 118_operation_policy_decisions
-- Description: Bind each Operation to the policy decision that admitted it (HARD-006 6.6).
--
-- The Operation state machine previously recorded who initiated an operation but
-- never which policy version allowed it. The only policy trace lived in
-- `security_audit_events.detail`, so an Operation row could not be audited on its
-- own and a future write path that skipped the policy gate would leave no gap to
-- detect.
--
-- `policy_key` + `policy_version` reference the IAM snapshot the caller was
-- admitted under (`authorization_policy_versions` is UNIQUE on
-- (tenant_id, policy_key, version), so the pair is resolvable when the version is
-- materialised as a row; the built-in default policy is not, which is why no
-- digest column is added here -- a column that is always NULL is not evidence).
--
-- No composite foreign key to (tenant_id, policy_key, version) on purpose: the
-- rows are only created when a tenant publishes a policy document, so `default:1`
-- -- the label every ordinary request carries -- has no parent row. A FK would
-- reject the normal write path and force tenants to materialise the built-in
-- policy before they could submit anything. The reference stays a pair of
-- columns; resolving it to a UUID happens where a row can exist
-- (`security_audit_events.policy_version_id`).
-- `policy_decision` copies the `security_audit_events.decision` enum verbatim.
-- `stale_policy_outcome` copies the `stale.Outcome` enum from
-- cmd/platform-api/internal/stale/policy.go; it is the gate that decides
-- pending_approval vs queued, so it belongs on the row whose status it explains.
--
-- Historical rows stay NULL: this migration records a new obligation for new
-- writes rather than inventing policy history for operations that predate it.
-- Tiers: All
-- Dependencies: 008_operation_engine_core, 024_scoped_identity
BEGIN;

ALTER TABLE operations ADD COLUMN IF NOT EXISTS policy_key TEXT;
ALTER TABLE operations ADD COLUMN IF NOT EXISTS policy_version BIGINT;
ALTER TABLE operations ADD COLUMN IF NOT EXISTS policy_decision TEXT;
ALTER TABLE operations ADD COLUMN IF NOT EXISTS stale_policy_outcome TEXT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'operations_policy_ref_all_or_none') THEN
        ALTER TABLE operations ADD CONSTRAINT operations_policy_ref_all_or_none CHECK (
            (policy_key IS NULL AND policy_version IS NULL AND policy_decision IS NULL)
            OR (policy_key IS NOT NULL AND policy_version IS NOT NULL AND policy_decision IS NOT NULL)
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'operations_policy_key_not_blank') THEN
        ALTER TABLE operations ADD CONSTRAINT operations_policy_key_not_blank CHECK (
            policy_key IS NULL OR btrim(policy_key) <> ''
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'operations_policy_version_positive') THEN
        ALTER TABLE operations ADD CONSTRAINT operations_policy_version_positive CHECK (
            policy_version IS NULL OR policy_version > 0
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'operations_policy_decision_check') THEN
        ALTER TABLE operations ADD CONSTRAINT operations_policy_decision_check CHECK (
            policy_decision IS NULL OR policy_decision IN ('allow', 'deny', 'not_applicable')
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'operations_stale_policy_outcome_check') THEN
        ALTER TABLE operations ADD CONSTRAINT operations_stale_policy_outcome_check CHECK (
            stale_policy_outcome IS NULL
            OR stale_policy_outcome IN ('allow', 'require_approval', 'queued_offline', 'deny')
        );
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS idx_operations_policy_version
    ON operations(tenant_id, policy_key, policy_version) WHERE policy_key IS NOT NULL;

COMMIT;
