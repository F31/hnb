-- Rollback: 119_provider_manifest_attestation
BEGIN;

DROP INDEX IF EXISTS idx_provider_manifests_manifest_expiry;

ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_rollout_strategy;
ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_signature_complete;
ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_signature_format;
ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_rollout_object;
ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_signature_object;

ALTER TABLE provider_manifests DROP COLUMN IF EXISTS expires_at;
ALTER TABLE provider_manifests DROP COLUMN IF EXISTS rollout;
ALTER TABLE provider_manifests DROP COLUMN IF EXISTS signature;

COMMIT;
