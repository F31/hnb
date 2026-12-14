-- Rollback: 120_backup_execution_schema
--
-- Reverses 120 exactly: the two evidence tables, the four indexes and the twelve
-- CHECK constraints go first, then the fifteen additive columns. No row is
-- deleted by this rollback -- backup_tasks/restore_tasks history survives
-- additive-column removal, which is what the docker rehearsal asserts.
BEGIN;

DROP INDEX IF EXISTS idx_backup_retention_evaluations_task;
DROP INDEX IF EXISTS idx_backup_verifications_task;
DROP TABLE IF EXISTS backup_retention_evaluations;
DROP TABLE IF EXISTS backup_verifications;
DROP INDEX IF EXISTS idx_restore_tasks_source_backup;
DROP INDEX IF EXISTS idx_backup_tasks_retain_until;

ALTER TABLE restore_tasks
    DROP CONSTRAINT IF EXISTS restore_tasks_verification_required,
    DROP CONSTRAINT IF EXISTS restore_tasks_verification_status_check,
    DROP CONSTRAINT IF EXISTS restore_tasks_rto_target_positive,
    DROP CONSTRAINT IF EXISTS restore_tasks_rto_actual_nonnegative,
    DROP CONSTRAINT IF EXISTS restore_tasks_rpo_target_positive;

ALTER TABLE restore_tasks DROP COLUMN IF EXISTS restored_at;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS rpo_target_seconds;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS rto_actual_seconds;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS rto_target_seconds;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS verification_status;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS source_backup_task_id;

ALTER TABLE backup_tasks
    DROP CONSTRAINT IF EXISTS backup_tasks_retain_after_created,
    DROP CONSTRAINT IF EXISTS backup_tasks_key_ref_scheme,
    DROP CONSTRAINT IF EXISTS backup_tasks_size_nonnegative,
    DROP CONSTRAINT IF EXISTS backup_tasks_digest_format,
    DROP CONSTRAINT IF EXISTS backup_tasks_plane_scope,
    DROP CONSTRAINT IF EXISTS backup_tasks_plane_check,
    DROP CONSTRAINT IF EXISTS backup_tasks_engine_check;

ALTER TABLE backup_tasks DROP COLUMN IF EXISTS trace_id;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS started_by;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS retain_until;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS encryption_key_ref;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS artifact_size_bytes;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS artifact_digest;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS backup_scope;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS plane;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS engine;

COMMIT;
