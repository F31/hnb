-- Migration/rollback pair test: 120_backup_execution_schema (HARD-003 3.1/3.2).
--
-- Runs after the full forward chain (001..999) has applied 120. Fail-closed with
-- RAISE EXCEPTION so ON_ERROR_STOP=1 surfaces any drift.
--
-- Forward assertions:
--   * the fifteen execution columns, twelve CHECK constraints, four indexes and
--     the two evidence tables exist;
--   * a legacy 115 row (all new columns NULL) is still legal -- additive means
--     additive;
--   * a fully bound postgres-plane backup and an etcd backup without a plane are
--     both accepted;
--   * a successful restore is accepted only when verification passed and a
--     completion time exists;
--   * one negative control per closed set: unknown engine, plane/engine
--     mismatch, malformed digest, key material instead of a URI reference,
--     retain_until before created_at, success without verification, success
--     with pending verification, unknown verification outcome, duplicate
--     verdict, unknown retention reason;
--   * ON DELETE RESTRICT pins the source backup of a restore task.
--
-- Rollback rehearsal is covered by test-migrations.sh, which applies 120's
-- rollback and asserts the columns/tables are gone while historical rows
-- survive.
BEGIN;

-- Fixtures. runtime_targets is the FK parent of backup_tasks.cluster_id.
INSERT INTO tenants (id, name, display_name)
VALUES ('rt-backup-tenant', 'rt-backup-tenant', 'Backup Execution Test Tenant')
ON CONFLICT DO NOTHING;

INSERT INTO runtime_targets (id, tenant_id, name, target_type)
VALUES ('12000000-0000-0000-0000-00000000aaaa', 'rt-backup-tenant', 'rt-backup-target', 'kubernetes')
ON CONFLICT DO NOTHING;

-- [forward] structural presence: columns.
DO $$
BEGIN
    IF (
        SELECT count(*) FROM information_schema.columns
        WHERE table_name = 'backup_tasks'
          AND column_name IN (
              'engine', 'plane', 'backup_scope', 'artifact_digest',
              'artifact_size_bytes', 'encryption_key_ref', 'retain_until',
              'started_by', 'trace_id'
          )
    ) <> 9 THEN
        RAISE EXCEPTION '120 forward did not add all nine backup_tasks execution columns';
    END IF;
    IF (
        SELECT count(*) FROM information_schema.columns
        WHERE table_name = 'restore_tasks'
          AND column_name IN (
              'source_backup_task_id', 'verification_status', 'rto_target_seconds',
              'rto_actual_seconds', 'rpo_target_seconds', 'restored_at'
          )
    ) <> 6 THEN
        RAISE EXCEPTION '120 forward did not add all six restore_tasks execution columns';
    END IF;
    IF to_regclass('backup_verifications') IS NULL
       OR to_regclass('backup_retention_evaluations') IS NULL THEN
        RAISE EXCEPTION '120 forward did not create the verification/retention evidence tables';
    END IF;
END
$$;

-- [forward] structural presence: constraints and indexes.
DO $$
BEGIN
    IF (
        SELECT count(*) FROM pg_constraint
        WHERE conrelid IN ('backup_tasks'::regclass, 'restore_tasks'::regclass)
          AND conname IN (
              'backup_tasks_engine_check',
              'backup_tasks_plane_check',
              'backup_tasks_plane_scope',
              'backup_tasks_digest_format',
              'backup_tasks_size_nonnegative',
              'backup_tasks_key_ref_scheme',
              'backup_tasks_retain_after_created',
              'restore_tasks_verification_status_check',
              'restore_tasks_verification_required',
              'restore_tasks_rto_target_positive',
              'restore_tasks_rto_actual_nonnegative',
              'restore_tasks_rpo_target_positive'
          )
    ) <> 12 THEN
        RAISE EXCEPTION '120 forward did not add all twelve CHECK constraints';
    END IF;
    IF (
        SELECT count(*) FROM pg_indexes
        WHERE indexname IN (
            'idx_backup_tasks_retain_until',
            'idx_restore_tasks_source_backup',
            'idx_backup_verifications_task',
            'idx_backup_retention_evaluations_task'
        )
    ) <> 4 THEN
        RAISE EXCEPTION '120 forward did not add all four execution indexes';
    END IF;
END
$$;

-- [forward] a legacy 115 row stays legal, and the recorded-but-ungoverned backup
-- path is unchanged: no engine, no retention, no verification.
INSERT INTO backup_tasks (id, cluster_id, backup_file_name, status)
VALUES (
    '12000000-0000-0000-0000-000000000001',
    '12000000-0000-0000-0000-00000000aaaa',
    'legacy.dump', 'success'
);

-- [forward] a fully bound postgres-platform backup is accepted.
INSERT INTO backup_tasks (
    id, cluster_id, backup_file_name, status,
    engine, plane, backup_scope, artifact_digest, artifact_size_bytes,
    encryption_key_ref, retain_until, started_by, trace_id
) VALUES (
    '12000000-0000-0000-0000-000000000002',
    '12000000-0000-0000-0000-00000000aaaa',
    'platform.dump', 'success',
    'postgres', 'platform', 'platform',
    'sha256:' || repeat('a', 64), 4096,
    'kms://backup/platform', now() + interval '7 days', 'operator@example', 'trace-120'
);

-- [forward] an etcd snapshot has no plane and is still accepted.
INSERT INTO backup_tasks (
    id, cluster_id, backup_file_name, status,
    engine, artifact_digest, artifact_size_bytes, encryption_key_ref, retain_until
) VALUES (
    '12000000-0000-0000-0000-000000000003',
    '12000000-0000-0000-0000-00000000aaaa',
    'etcd.db', 'success',
    'etcd', 'sha256:' || repeat('b', 64), 8192,
    'secret://backup/etcd', now() + interval '3 days'
);

-- [forward] a verified, time-stamped restore of that backup is accepted, and the
-- six verification verdicts are recorded.
INSERT INTO restore_tasks (
    id, cluster_id, name, status,
    source_backup_task_id, verification_status, restored_at,
    rto_target_seconds, rto_actual_seconds, rpo_target_seconds
) VALUES (
    '12000000-0000-0000-0000-000000000010',
    '12000000-0000-0000-0000-00000000aaaa',
    'restore-120', 'success',
    '12000000-0000-0000-0000-000000000002', 'passed', now(),
    900, 640, 300
);

INSERT INTO backup_verifications (restore_task_id, check_key, outcome, observed_seconds, detail)
VALUES
    ('12000000-0000-0000-0000-000000000010', 'data_integrity', 'passed', 30, 'row counts match'),
    ('12000000-0000-0000-0000-000000000010', 'tenant_identity', 'passed', 4, 'tenant ids preserved'),
    ('12000000-0000-0000-0000-000000000010', 'secrets', 'passed', 2, 'key refs resolvable'),
    ('12000000-0000-0000-0000-000000000010', 'audit_continuity', 'passed', 6, 'audit chain unbroken'),
    ('12000000-0000-0000-0000-000000000010', 'rto', 'passed', 640, 'within 900s'),
    ('12000000-0000-0000-0000-000000000010', 'rpo', 'passed', 60, 'within 300s');

-- [forward] retention evaluation rows are recorded, protected points included.
INSERT INTO backup_retention_evaluations (backup_task_id, candidate, reason, policy_key)
VALUES
    ('12000000-0000-0000-0000-000000000003', true, 'expired', 'default-7d'),
    ('12000000-0000-0000-0000-000000000002', false, 'protected_last_restore_point', 'default-7d');

-- [forward] negative controls, one closed set per block.
DO $neg$
BEGIN
    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine)
        VALUES ('12000000-0000-0000-0000-000000000021',
                '12000000-0000-0000-0000-00000000aaaa', 'mysql');
        RAISE EXCEPTION 'engine CHECK missing: unknown engine accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, plane)
        VALUES ('12000000-0000-0000-0000-000000000022',
                '12000000-0000-0000-0000-00000000aaaa', 'postgres', NULL);
        RAISE EXCEPTION 'plane_scope CHECK missing: postgres backup without a plane accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, plane)
        VALUES ('12000000-0000-0000-0000-000000000023',
                '12000000-0000-0000-0000-00000000aaaa', 'etcd', 'platform');
        RAISE EXCEPTION 'plane_scope CHECK missing: plane accepted for a non-postgres engine';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, artifact_digest)
        VALUES ('12000000-0000-0000-0000-000000000024',
                '12000000-0000-0000-0000-00000000aaaa', 'etcd', 'sha256:short');
        RAISE EXCEPTION 'digest_format CHECK missing: malformed digest accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, encryption_key_ref)
        VALUES ('12000000-0000-0000-0000-000000000025',
                '12000000-0000-0000-0000-00000000aaaa', 'etcd', 'plain-key-material');
        RAISE EXCEPTION 'key_ref_scheme CHECK missing: raw key material accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_tasks (id, cluster_id, engine, retain_until)
        VALUES ('12000000-0000-0000-0000-000000000026',
                '12000000-0000-0000-0000-00000000aaaa', 'etcd', now() - interval '1 day');
        RAISE EXCEPTION 'retain_after_created CHECK missing: retention ending before creation accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO restore_tasks (id, cluster_id, name, status)
        VALUES ('12000000-0000-0000-0000-000000000027',
                '12000000-0000-0000-0000-00000000aaaa', 'unverified-success', 'success');
        RAISE EXCEPTION 'verification_required CHECK missing: success accepted without verification';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO restore_tasks (id, cluster_id, name, status, verification_status, restored_at)
        VALUES ('12000000-0000-0000-0000-000000000028',
                '12000000-0000-0000-0000-00000000aaaa', 'pending-success', 'success', 'pending', now());
        RAISE EXCEPTION 'verification_required CHECK missing: success accepted with pending verification';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_verifications (restore_task_id, check_key, outcome)
        VALUES ('12000000-0000-0000-0000-000000000010', 'secrets', 'skipped');
        RAISE EXCEPTION 'outcome CHECK missing: skipped verdict accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_verifications (restore_task_id, check_key, outcome)
        VALUES ('12000000-0000-0000-0000-000000000010', 'rpo', 'failed');
        RAISE EXCEPTION 'verification uniqueness missing: duplicate verdict accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO backup_retention_evaluations (backup_task_id, candidate, reason)
        VALUES ('12000000-0000-0000-0000-000000000001', true, 'expired_because_old');
        RAISE EXCEPTION 'retention reason CHECK missing: unknown reason accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    -- The restore task above still references backup ...0002 with ON DELETE
    -- RESTRICT: pruning it must fail, not silently orphan the evidence.
    BEGIN
        DELETE FROM backup_tasks WHERE id = '12000000-0000-0000-0000-000000000002';
        RAISE EXCEPTION 'ON DELETE RESTRICT missing: referenced backup was deleted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
END
$neg$;

COMMIT;
