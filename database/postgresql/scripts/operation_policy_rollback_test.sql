-- Migration/rollback pair test: 118_operation_policy_decisions (HARD-012 12.4).
--
-- Runs after the full forward chain (001..999) has applied 118, and again
-- against a database where 118's rollback has been applied. Fail-closed with
-- RAISE EXCEPTION so ON_ERROR_STOP=1 surfaces any drift.
--
-- Forward assertions:
--   * the four policy columns, five CHECK constraints and partial index exist;
--   * an all-NULL legacy row is still legal (no backfill obligation);
--   * a fully bound policy tuple is accepted;
--   * every all-or-none / blank / enum / positive violation is rejected.
BEGIN;

-- [forward] structural presence.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'operations'
          AND column_name IN ('policy_key', 'policy_version', 'policy_decision', 'stale_policy_outcome')
        GROUP BY table_name HAVING count(*) = 4
    ) THEN
        RAISE EXCEPTION '118 forward did not add all four policy columns';
    END IF;
    IF (SELECT count(*) FROM pg_constraint
        WHERE conrelid = 'operations'::regclass
          AND conname IN (
              'operations_policy_ref_all_or_none',
              'operations_policy_key_not_blank',
              'operations_policy_version_positive',
              'operations_policy_decision_check',
              'operations_stale_policy_outcome_check'
          )) <> 5 THEN
        RAISE EXCEPTION '118 forward did not add all five policy CHECK constraints';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_indexes
                   WHERE tablename = 'operations' AND indexname = 'idx_operations_policy_version') THEN
        RAISE EXCEPTION '118 forward did not add idx_operations_policy_version';
    END IF;
END
$$;

-- [forward] legacy rows stay legal and a fully bound row is accepted.
INSERT INTO operations (id, tenant_id, operation_type, initiated_by, idempotency_key)
VALUES ('a1000000-0000-4000-8000-000000000001', 'rollback-test-a', 'deploy', 'tester', 'op-118-legacy')
ON CONFLICT (id) DO NOTHING;

INSERT INTO operations (
    id, tenant_id, operation_type, initiated_by, idempotency_key,
    policy_key, policy_version, policy_decision, stale_policy_outcome
) VALUES (
    'a1000000-0000-4000-8000-000000000002', 'rollback-test-a', 'deploy', 'tester', 'op-118-bound',
    'default', 1, 'allow', 'allow'
)
ON CONFLICT (id) DO NOTHING;

-- [forward] negative controls: each rejected INSERT must be its own
-- statement so ON_ERROR_STOP stops the script if a CHECK silently disappears.
DO $neg$
BEGIN
    BEGIN
        INSERT INTO operations (
            id, tenant_id, operation_type, initiated_by, idempotency_key, policy_key
        ) VALUES (
            'a1000000-0000-4000-8000-000000000003', 'rollback-test-a', 'deploy', 'tester',
            'op-118-partial', 'default'
        );
        RAISE EXCEPTION 'all-or-none CHECK missing: a lone policy_key was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO operations (
            id, tenant_id, operation_type, initiated_by, idempotency_key,
            policy_key, policy_version, policy_decision
        ) VALUES (
            'a1000000-0000-4000-8000-000000000004', 'rollback-test-a', 'deploy', 'tester',
            'op-118-blank', '   ', 1, 'allow'
        );
        RAISE EXCEPTION 'blank policy_key CHECK missing';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO operations (
            id, tenant_id, operation_type, initiated_by, idempotency_key,
            policy_key, policy_version, policy_decision
        ) VALUES (
            'a1000000-0000-4000-8000-000000000005', 'rollback-test-a', 'deploy', 'tester',
            'op-118-negative-version', 'default', -1, 'allow'
        );
        RAISE EXCEPTION 'positive policy_version CHECK missing';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO operations (
            id, tenant_id, operation_type, initiated_by, idempotency_key,
            policy_key, policy_version, policy_decision
        ) VALUES (
            'a1000000-0000-4000-8000-000000000006', 'rollback-test-a', 'deploy', 'tester',
            'op-118-bad-decision', 'default', 1, 'maybe'
        );
        RAISE EXCEPTION 'policy_decision enum CHECK missing';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO operations (
            id, tenant_id, operation_type, initiated_by, idempotency_key,
            policy_key, policy_version, policy_decision, stale_policy_outcome
        ) VALUES (
            'a1000000-0000-4000-8000-000000000007', 'rollback-test-a', 'deploy', 'tester',
            'op-118-bad-outcome', 'default', 1, 'allow', 'maybe'
        );
        RAISE EXCEPTION 'stale_policy_outcome enum CHECK missing';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$neg$;

COMMIT;
