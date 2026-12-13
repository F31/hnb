-- Migration/rollback pair test: 119_provider_manifest_attestation (HARD-012 12.4).
--
-- Runs after the full forward chain (001..999) has applied 119. Fail-closed
-- with RAISE EXCEPTION so ON_ERROR_STOP=1 surfaces any drift.
--
-- Forward assertions:
--   * signature/rollout/expires_at columns, five CHECK constraints and the
--     partial expiry index exist;
--   * a legacy unsigned row (empty signature, empty rollout) is still legal;
--   * a fully signed manifest with ed25519 + keyId + signedDigest + signature
--     and a declared rollout strategy is accepted;
--   * non-object signature/rollout, bad format, incomplete signature and bad
--     rollout strategy are each rejected by their CHECK.
--
-- Rollback rehearsal is covered by validate_migration_rollback.py, which
-- statically pairs every object here with a DROP in 119's rollback file; the
-- docker rehearsal in test-migrations.sh additionally applies the rollback and
-- checks that historical manifest rows survive the additive-column removal.
BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'provider_manifests'
          AND column_name IN ('signature', 'rollout', 'expires_at')
        GROUP BY table_name HAVING count(*) = 3
    ) THEN
        RAISE EXCEPTION '119 forward did not add signature/rollout/expires_at columns';
    END IF;
    IF (SELECT count(*) FROM pg_constraint
        WHERE conrelid = 'provider_manifests'::regclass
          AND conname IN (
              'provider_manifests_signature_object',
              'provider_manifests_rollout_object',
              'provider_manifests_signature_format',
              'provider_manifests_signature_complete',
              'provider_manifests_rollout_strategy'
          )) <> 5 THEN
        RAISE EXCEPTION '119 forward did not add all five attestation CHECK constraints';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_indexes
                   WHERE tablename = 'provider_manifests'
                     AND indexname = 'idx_provider_manifests_manifest_expiry') THEN
        RAISE EXCEPTION '119 forward did not add idx_provider_manifests_manifest_expiry';
    END IF;
END
$$;

-- [forward] legacy unsigned row stays legal (defaults are '{}'::jsonb).
INSERT INTO provider_manifests (provider_id, name, version, protocol_version)
VALUES ('rollback-test-legacy', 'Legacy', '1.0.0', '2.0.0')
ON CONFLICT DO NOTHING;

-- [forward] a fully signed + declared-rollout row is accepted.
INSERT INTO provider_manifests (
    provider_id, name, version, protocol_version,
    signature, rollout, expires_at
) VALUES (
    'rollback-test-signed', 'Signed', '2.0.0', '2.0.0',
    '{"format":"ed25519","keyId":"k-1","signedDigest":"sha256:abc","signature":"base64"}'::jsonb,
    '{"strategy":"canary"}',
    now() + interval '1 day'
)
ON CONFLICT DO NOTHING;

-- [forward] negative controls, one CHECK per block.
DO $neg$
BEGIN
    BEGIN
        INSERT INTO provider_manifests (provider_id, name, version, protocol_version, signature)
        VALUES ('rt-bad-sig-type', 'X', '1', '2.0.0', '"scalar"'::jsonb);
        RAISE EXCEPTION 'signature_object CHECK missing: scalar accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO provider_manifests (provider_id, name, version, protocol_version, rollout)
        VALUES ('rt-bad-rollout-type', 'X', '1', '2.0.0', '[1,2]'::jsonb);
        RAISE EXCEPTION 'rollout_object CHECK missing: array accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO provider_manifests (provider_id, name, version, protocol_version, signature)
        VALUES ('rt-bad-format', 'X', '1', '2.0.0',
                '{"format":"rsa","keyId":"k","signedDigest":"d","signature":"s"}'::jsonb);
        RAISE EXCEPTION 'signature_format CHECK missing: rsa accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO provider_manifests (provider_id, name, version, protocol_version, signature)
        VALUES ('rt-incomplete', 'X', '1', '2.0.0', '{"format":"ed25519","keyId":"k"}'::jsonb);
        RAISE EXCEPTION 'signature_complete CHECK missing: partial signature accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO provider_manifests (provider_id, name, version, protocol_version, rollout)
        VALUES ('rt-bad-strategy', 'X', '1', '2.0.0', '{"strategy":"instant"}'::jsonb);
        RAISE EXCEPTION 'rollout_strategy CHECK missing: instant accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$neg$;

COMMIT;
