-- Migration: 120_backup_execution_schema
-- Description: Additive execution schema for HARD-003 (backup/restore execution).
--
-- 115 shipped the backup *read* model and explicitly left execution outside the
-- console ("Execution remains outside the console until a backup engine is
-- registered"). This migration adds the execution fields that a registered
-- engine needs, without changing any existing column, default or row:
--
--   * backup_tasks   -- engine/plane (what was captured), artifact digest+size
--                       (integrity), an encryption *reference* (never key
--                       material), retain_until (retention), actor+trace.
--   * restore_tasks  -- source backup link (ON DELETE RESTRICT so a restored
--                       backup cannot be pruned), verification verdict, RTO/RPO
--                       budget+actual. A row may only reach status='success'
--                       when verification passed and a completion time exists:
--                       "unsuccessful verification MUST keep the restore task
--                       failed" is enforced by the database, not by a caller.
--   * backup_verifications           -- one row per restore check, append-only.
--   * backup_retention_evaluations   -- one row per retention evaluation, so
--                       "report the expiry candidate" and "never delete the last
--                       verified restore point" are both auditable facts.
--
-- Additive only: every new column is NULLable, so 115's read model keeps
-- serving while no executor is registered. 115 and 120 ship together in the
-- same unshipped change, so there is no historical success row that could
-- violate restore_tasks_verification_required.
BEGIN;

ALTER TABLE backup_tasks
    ADD COLUMN IF NOT EXISTS engine TEXT,
    ADD COLUMN IF NOT EXISTS plane TEXT,
    ADD COLUMN IF NOT EXISTS backup_scope TEXT,
    ADD COLUMN IF NOT EXISTS artifact_digest TEXT,
    ADD COLUMN IF NOT EXISTS artifact_size_bytes BIGINT,
    ADD COLUMN IF NOT EXISTS encryption_key_ref TEXT,
    ADD COLUMN IF NOT EXISTS retain_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS started_by TEXT,
    ADD COLUMN IF NOT EXISTS trace_id TEXT;

ALTER TABLE backup_tasks
    ADD CONSTRAINT backup_tasks_engine_check
        CHECK (engine IS NULL OR engine IN ('etcd', 'postgres', 'nats', 'harbor', 'secrets', 'pvc')),
    ADD CONSTRAINT backup_tasks_plane_check
        CHECK (plane IS NULL OR plane IN ('platform', 'market', 'artifact')),
    -- A plane only exists for the postgres engine: policy must not be able to
    -- claim "artifact plane of an etcd snapshot".
    ADD CONSTRAINT backup_tasks_plane_scope
        CHECK ((engine = 'postgres') = (plane IS NOT NULL)),
    ADD CONSTRAINT backup_tasks_digest_format
        CHECK (artifact_digest IS NULL OR artifact_digest ~ '^sha256:[0-9a-f]{64}$'),
    ADD CONSTRAINT backup_tasks_size_nonnegative
        CHECK (artifact_size_bytes IS NULL OR artifact_size_bytes >= 0),
    -- Encryption is referenced by URI scheme (kms://, secret://, ...). Key
    -- material itself must never reach this table.
    ADD CONSTRAINT backup_tasks_key_ref_scheme
        CHECK (encryption_key_ref IS NULL OR encryption_key_ref ~ '^[a-z][a-z0-9+.-]*://[^[:space:]]+$'),
    ADD CONSTRAINT backup_tasks_retain_after_created
        CHECK (retain_until IS NULL OR retain_until >= created_at);

CREATE INDEX IF NOT EXISTS idx_backup_tasks_retain_until
    ON backup_tasks (retain_until) WHERE retain_until IS NOT NULL;

-- ON DELETE RESTRICT (not CASCADE) is the data-layer half of "MUST NOT delete
-- the last verified restore point": the row that proves a restore happened
-- pins its source backup.
ALTER TABLE restore_tasks
    ADD COLUMN IF NOT EXISTS source_backup_task_id UUID REFERENCES backup_tasks(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS verification_status TEXT,
    ADD COLUMN IF NOT EXISTS rto_target_seconds INTEGER,
    ADD COLUMN IF NOT EXISTS rto_actual_seconds INTEGER,
    ADD COLUMN IF NOT EXISTS rpo_target_seconds INTEGER,
    ADD COLUMN IF NOT EXISTS restored_at TIMESTAMPTZ;

ALTER TABLE restore_tasks
    ADD CONSTRAINT restore_tasks_verification_status_check
        CHECK (verification_status IS NULL OR verification_status IN ('pending', 'passed', 'failed')),
    ADD CONSTRAINT restore_tasks_verification_required
        CHECK (status <> 'success' OR (verification_status = 'passed' AND restored_at IS NOT NULL)),
    ADD CONSTRAINT restore_tasks_rto_target_positive
        CHECK (rto_target_seconds IS NULL OR rto_target_seconds > 0),
    ADD CONSTRAINT restore_tasks_rto_actual_nonnegative
        CHECK (rto_actual_seconds IS NULL OR rto_actual_seconds >= 0),
    ADD CONSTRAINT restore_tasks_rpo_target_positive
        CHECK (rpo_target_seconds IS NULL OR rpo_target_seconds > 0);

CREATE INDEX IF NOT EXISTS idx_restore_tasks_source_backup
    ON restore_tasks (source_backup_task_id) WHERE source_backup_task_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS backup_verifications (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restore_task_id  UUID NOT NULL REFERENCES restore_tasks(id) ON DELETE CASCADE,
    check_key        TEXT NOT NULL
        CHECK (check_key IN ('data_integrity', 'tenant_identity', 'secrets', 'audit_continuity', 'rto', 'rpo')),
    outcome          TEXT NOT NULL CHECK (outcome IN ('passed', 'failed')),
    observed_seconds INTEGER CHECK (observed_seconds IS NULL OR observed_seconds >= 0),
    detail           TEXT NOT NULL DEFAULT '',
    recorded_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- One verdict per check per restore: re-running overwrites nothing, it
    -- fails, so a failed check cannot be diluted by a later row.
    UNIQUE (restore_task_id, check_key)
);
CREATE INDEX IF NOT EXISTS idx_backup_verifications_task
    ON backup_verifications (restore_task_id);

CREATE TABLE IF NOT EXISTS backup_retention_evaluations (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    backup_task_id UUID NOT NULL REFERENCES backup_tasks(id) ON DELETE CASCADE,
    candidate      BOOLEAN NOT NULL,
    reason         TEXT NOT NULL
        CHECK (reason IN ('within_retention', 'expired', 'protected_last_restore_point')),
    policy_key     TEXT NOT NULL DEFAULT '',
    evaluated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_backup_retention_evaluations_task
    ON backup_retention_evaluations (backup_task_id, evaluated_at DESC);

COMMIT;
