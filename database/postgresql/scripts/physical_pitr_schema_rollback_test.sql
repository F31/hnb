-- Migration/rollback pair test: 121_physical_pitr_backup (HARD-003 3.4b).
--
-- Runs after the full forward chain (001..999) has applied 120 and 121.
-- Fail-closed with RAISE EXCEPTION so ON_ERROR_STOP=1 surfaces any drift.
--
-- Forward assertions:
--   * the four backup_tasks anchor columns, the two restore_tasks PITR target
--     columns, the four CHECK constraints and the anchor index exist;
--   * 'postgres-physical' is accepted with a full anchor and no plane;
--   * 120's logical engine still works with no anchor (nothing regressed);
--   * a PITR restore records an LSN target;
--   * one negative control per invariant: physical without an anchor, a logical
--     dump carrying an anchor, a stop LSN before the start, timeline 0, an
--     archive reference that is a local path, one with inline userinfo, one
--     with a credential parameter, a physical backup claiming a plane, an
--     unknown engine (120's set is still pinned after the replacement) and a
--     restore with two recovery targets.
--
-- The rollback rehearsal lives in test-migrations.sh: it applies 121's rollback
-- and asserts the columns/index are gone while 120's columns and the historical
-- rows survive, then rolls 120 back on top.
BEGIN;

-- Fixtures. runtime_targets is the FK parent of backup_tasks.cluster_id.
INSERT INTO tenants (id, name, display_name)
VALUES ('pt-backup-tenant', 'pt-backup-tenant', 'Physical PITR Test Tenant')
ON CONFLICT DO NOTHING;

INSERT INTO runtime_targets (id, tenant_id, name, target_type)
VALUES ('12100000-0000-0000-0000-00000000aaaa', 'pt-backup-tenant', 'pt-backup-target', 'kubernetes')
ON CONFLICT DO NOTHING;

-- [forward] structural presence.
DO $$
BEGIN
    IF (
        SELECT count(*) FROM information_schema.columns
        WHERE table_name = 'backup_tasks'
          AND column_name IN (
              'base_backup_start_lsn', 'base_backup_stop_lsn',
              'base_backup_timeline', 'wal_archive_ref'
          )
    ) <> 4 THEN
        RAISE EXCEPTION '121 forward did not add all four physical anchor columns';
    END IF;
    IF (
        SELECT count(*) FROM information_schema.columns
        WHERE table_name = 'restore_tasks'
          AND column_name IN ('pitr_target_lsn', 'pitr_target_time')
    ) <> 2 THEN
        RAISE EXCEPTION '121 forward did not add both PITR target columns';
    END IF;
    IF (
        SELECT count(*) FROM pg_constraint
        WHERE conrelid IN ('backup_tasks'::regclass, 'restore_tasks'::regclass)
          AND conname IN (
              'backup_tasks_physical_anchor',
              'backup_tasks_physical_range',
              'backup_tasks_timeline_positive',
              'backup_tasks_wal_archive_ref_scheme',
              'restore_tasks_pitr_single_target'
          )
    ) <> 5 THEN
        RAISE EXCEPTION '121 forward did not add all five PITR constraints';
    END IF;
    IF (
        SELECT count(*) FROM pg_indexes WHERE indexname = 'idx_backup_tasks_physical_anchor'
    ) <> 1 THEN
        RAISE EXCEPTION '121 forward did not add the physical anchor index';
    END IF;
END
$$;

-- [forward] a cluster-wide physical base backup with a full anchor is accepted.
INSERT INTO backup_tasks (
    id, cluster_id, backup_file_name, status,
    engine, artifact_digest, artifact_size_bytes, encryption_key_ref, retain_until,
    base_backup_start_lsn, base_backup_stop_lsn, base_backup_timeline, wal_archive_ref
) VALUES (
    '12100000-0000-0000-0000-000000000001',
    '12100000-0000-0000-0000-00000000aaaa',
    'base.backup', 'success',
    'postgres-physical', 'sha256:' || repeat('c', 64), 73400320,
    'kms://backup/physical', now() + interval '7 days',
    '0/16B3748', '0/2000028', 1, 's3://hnb-wal/postgres'
);

-- [forward] 120's logical engine is unchanged: a plane dump carries no anchor.
INSERT INTO backup_tasks (
    id, cluster_id, backup_file_name, status,
    engine, plane, artifact_digest, artifact_size_bytes, encryption_key_ref, retain_until
) VALUES (
    '12100000-0000-0000-0000-000000000002',
    '12100000-0000-0000-0000-00000000aaaa',
    'platform.dump', 'success',
    'postgres', 'platform', 'sha256:' || repeat('d', 64), 4096,
    'kms://backup/platform', now() + interval '7 days'
);

-- [forward] a PITR restore records its LSN target.
INSERT INTO restore_tasks (
    id, cluster_id, name, status,
    source_backup_task_id, verification_status, restored_at,
    rto_target_seconds, rpo_target_seconds, pitr_target_lsn
) VALUES (
    '12100000-0000-0000-0000-000000000010',
    '12100000-0000-0000-0000-00000000aaaa',
    'pitr-restore-121', 'success',
    '12100000-0000-0000-0000-000000000001', 'passed', now(),
    900, 300, '0/16B4000'
);

-- [forward] negative controls, one invariant per block.
DO $neg$
BEGIN
    -- A base backup without a recovery anchor cannot be replayed, so the engine
    -- value alone must not be enough.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, wal_archive_ref)
        VALUES ('12100000-0000-0000-0000-000000000021',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical', 's3://hnb-wal/postgres');
        RAISE EXCEPTION 'physical_anchor CHECK missing: base backup accepted without an LSN range';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- ... and a logical dump claiming one is the mirror image of that lie.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, plane,
                                  base_backup_start_lsn, base_backup_stop_lsn, base_backup_timeline)
        VALUES ('12100000-0000-0000-0000-000000000022',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres', 'platform',
                '0/16B3748', '0/2000028', 1);
        RAISE EXCEPTION 'physical_anchor CHECK missing: logical dump accepted with a physical anchor';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- PG_LSN ordering is a value comparison, not a string comparison.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine,
                                  base_backup_start_lsn, base_backup_stop_lsn, base_backup_timeline)
        VALUES ('12100000-0000-0000-0000-000000000023',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical',
                '0/2000028', '0/16B3748', 1);
        RAISE EXCEPTION 'physical_range CHECK missing: stop LSN before start LSN accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine,
                                  base_backup_start_lsn, base_backup_stop_lsn, base_backup_timeline)
        VALUES ('12100000-0000-0000-0000-000000000024',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical',
                '0/16B3748', '0/2000028', 0);
        RAISE EXCEPTION 'timeline_positive CHECK missing: timeline 0 accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- A local path cannot survive the node that hosts it.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, base_backup_start_lsn,
                                  base_backup_stop_lsn, base_backup_timeline, wal_archive_ref)
        VALUES ('12100000-0000-0000-0000-000000000025',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical',
                '0/16B3748', '0/2000028', 1, '/var/lib/hnb/wal');
        RAISE EXCEPTION 'wal_archive_ref_scheme CHECK missing: local path accepted as an archive reference';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, base_backup_start_lsn,
                                  base_backup_stop_lsn, base_backup_timeline, wal_archive_ref)
        VALUES ('12100000-0000-0000-0000-000000000026',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical',
                '0/16B3748', '0/2000028', 1, 's3://key:secret@bucket/wal');
        RAISE EXCEPTION 'wal_archive_ref_scheme CHECK missing: inline userinfo accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, base_backup_start_lsn,
                                  base_backup_stop_lsn, base_backup_timeline, wal_archive_ref)
        VALUES ('12100000-0000-0000-0000-000000000027',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical',
                '0/16B3748', '0/2000028', 1, 'nfs://nas/export?password=hunter2');
        RAISE EXCEPTION 'wal_archive_ref_scheme CHECK missing: inline credential accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- 121 replaced 120's engine CHECK; the six original values must still hold.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine)
        VALUES ('12100000-0000-0000-0000-000000000028',
                '12100000-0000-0000-0000-00000000aaaa', 'mysql');
        RAISE EXCEPTION 'engine CHECK missing after replacement: unknown engine accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- A physical base backup is cluster-wide: a plane would double-count one
    -- file as three planes' restore point.
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, plane, base_backup_start_lsn,
                                  base_backup_stop_lsn, base_backup_timeline)
        VALUES ('12100000-0000-0000-0000-000000000029',
                '12100000-0000-0000-0000-00000000aaaa', 'postgres-physical', 'platform',
                '0/16B3748', '0/2000028', 1);
        RAISE EXCEPTION 'plane_scope CHECK missing: physical base backup accepted with a plane';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- Two recovery targets cannot both be honoured.
    BEGIN
        INSERT INTO restore_tasks (id, cluster_id, name, pitr_target_lsn, pitr_target_time)
        VALUES ('12100000-0000-0000-0000-000000000030',
                '12100000-0000-0000-0000-00000000aaaa', 'two-targets', '0/16B4000', now());
        RAISE EXCEPTION 'pitr_single_target CHECK missing: LSN and timestamp accepted together';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$neg$;

-- Rollback precondition: 121's rollback restores 120's six-value engine CHECK,
-- and adding a CHECK validates existing rows. A 'postgres-physical' row cannot
-- be mapped onto that closed set, so the rollback is expected to run only after
-- such rows are gone. Remove the fixtures here (the drill asserts the *other*
-- rows survive) instead of letting the rollback delete them silently.
DELETE FROM restore_tasks WHERE id = '12100000-0000-0000-0000-000000000010';
DELETE FROM backup_tasks WHERE engine = 'postgres-physical';

COMMIT;
