-- Rollback: 118_operation_policy_decisions
BEGIN;

DROP INDEX IF EXISTS idx_operations_policy_version;

ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_stale_policy_outcome_check;
ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_decision_check;
ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_version_positive;
ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_key_not_blank;
ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_ref_all_or_none;

ALTER TABLE operations DROP COLUMN IF EXISTS stale_policy_outcome;
ALTER TABLE operations DROP COLUMN IF EXISTS policy_decision;
ALTER TABLE operations DROP COLUMN IF EXISTS policy_version;
ALTER TABLE operations DROP COLUMN IF EXISTS policy_key;

COMMIT;
