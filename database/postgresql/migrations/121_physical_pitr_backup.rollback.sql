-- Rollback: 121_physical_pitr_backup
--
-- Reverses 121 exactly: constraints and index first, then the six additive
-- columns, then 120's six-value engine closed set is restored.
--
-- This rollback deletes no row. A 'postgres-physical' row written between the
-- forward and the rollback would violate the restored six-value CHECK, so the
-- rollback fails loudly on such a row instead of silently rewriting history --
-- that is the intended behaviour: roll back before physical backups exist.
BEGIN;

DROP INDEX IF EXISTS idx_backup_tasks_physical_anchor;

ALTER TABLE restore_tasks
    DROP CONSTRAINT IF EXISTS restore_tasks_pitr_single_target;

ALTER TABLE restore_tasks DROP COLUMN IF EXISTS pitr_target_time;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS pitr_target_lsn;

ALTER TABLE backup_tasks
    DROP CONSTRAINT IF EXISTS backup_tasks_wal_archive_ref_scheme,
    DROP CONSTRAINT IF EXISTS backup_tasks_timeline_positive,
    DROP CONSTRAINT IF EXISTS backup_tasks_physical_range,
    DROP CONSTRAINT IF EXISTS backup_tasks_physical_anchor,
    DROP CONSTRAINT IF EXISTS backup_tasks_engine_check;

ALTER TABLE backup_tasks DROP COLUMN IF EXISTS wal_archive_ref;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS base_backup_timeline;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS base_backup_stop_lsn;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS base_backup_start_lsn;

ALTER TABLE backup_tasks
    ADD CONSTRAINT backup_tasks_engine_check
        CHECK (engine IS NULL OR engine IN ('etcd', 'postgres', 'nats', 'harbor', 'secrets', 'pvc'));

COMMIT;
