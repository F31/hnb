-- Migration: 121_physical_pitr_backup
-- Description: Additive physical base backup + PITR fields for HARD-003 3.4b.
--
-- 120 modelled logical, per-plane dumps. A logical dump cannot be replayed: it
-- carries no WAL and no timeline, so point-in-time recovery needs a different
-- artifact -- a cluster-wide physical base backup taken with pg_basebackup plus
-- the WAL archive produced by archive_mode=on.
--
-- This migration adds exactly that, additively:
--
--   * backup_tasks gains a seventh engine ('postgres-physical'), the recovery
--     anchor a base backup must record (start/stop LSN, timeline) and the WAL
--     archive *reference* (never a credential-bearing URL).
--   * restore_tasks gains the PITR target: at most one of an LSN or a
--     timestamp, because two targets cannot both be honoured.
--
-- The anchor is bound to the engine, not to the caller: 'postgres-physical'
-- without an LSN range is not a base backup, and an LSN range on a logical
-- dump or an etcd snapshot is a claim nothing can replay.
--
-- Additive only: every new column is NULLable, and 120's six engines keep
-- working unchanged.
BEGIN;

-- Widen the engine closed set to admit the physical base backup. 120's CHECK is
-- replaced rather than dropped-and-forgotten: the seven values stay pinned.
ALTER TABLE backup_tasks DROP CONSTRAINT IF EXISTS backup_tasks_engine_check;
ALTER TABLE backup_tasks
    ADD CONSTRAINT backup_tasks_engine_check
        CHECK (engine IS NULL OR engine IN (
            'etcd', 'postgres', 'postgres-physical', 'nats', 'harbor', 'secrets', 'pvc'
        ));

ALTER TABLE backup_tasks
    ADD COLUMN IF NOT EXISTS base_backup_start_lsn PG_LSN,
    ADD COLUMN IF NOT EXISTS base_backup_stop_lsn PG_LSN,
    ADD COLUMN IF NOT EXISTS base_backup_timeline INTEGER,
    ADD COLUMN IF NOT EXISTS wal_archive_ref TEXT;

ALTER TABLE backup_tasks
    -- All-or-none, and only for a physical base backup. PG_LSN is a real type,
    -- so ordering below is a value comparison, not a string comparison.
    ADD CONSTRAINT backup_tasks_physical_anchor
        CHECK ((engine = 'postgres-physical') = (
            base_backup_start_lsn IS NOT NULL
            AND base_backup_stop_lsn IS NOT NULL
            AND base_backup_timeline IS NOT NULL
        )),
    ADD CONSTRAINT backup_tasks_physical_range
        CHECK (
            base_backup_start_lsn IS NULL
            OR base_backup_stop_lsn IS NULL
            OR base_backup_stop_lsn >= base_backup_start_lsn
        ),
    ADD CONSTRAINT backup_tasks_timeline_positive
        CHECK (base_backup_timeline IS NULL OR base_backup_timeline > 0),
    -- The WAL archive is referenced by URI scheme like the key reference, and
    -- inline credentials are refused: 's3://user:pass@bucket' or
    -- 'nfs://host/export?password=...' must never reach this column.
    ADD CONSTRAINT backup_tasks_wal_archive_ref_scheme
        CHECK (wal_archive_ref IS NULL OR (
            wal_archive_ref ~ '^[a-z][a-z0-9+.-]*://[^[:space:]]+$'
            AND wal_archive_ref !~ '@'
            AND wal_archive_ref !~* '(password|secret|token)='
        ));

ALTER TABLE restore_tasks
    ADD COLUMN IF NOT EXISTS pitr_target_lsn PG_LSN,
    ADD COLUMN IF NOT EXISTS pitr_target_time TIMESTAMPTZ;

ALTER TABLE restore_tasks
    ADD CONSTRAINT restore_tasks_pitr_single_target
        CHECK (NOT (pitr_target_lsn IS NOT NULL AND pitr_target_time IS NOT NULL));

CREATE INDEX IF NOT EXISTS idx_backup_tasks_physical_anchor
    ON backup_tasks (base_backup_start_lsn, base_backup_stop_lsn)
    WHERE base_backup_start_lsn IS NOT NULL;

COMMIT;
