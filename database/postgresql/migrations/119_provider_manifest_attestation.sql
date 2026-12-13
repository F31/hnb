-- Migration: 119_provider_manifest_attestation
-- Description: Make a provider manifest carry its own signature, lifetime and
--              rollout declaration (HARD-011 11.1 / 11.2).
--
-- Before this migration a manifest could not be signed at all. The only
-- integrity signal was the conformance report, which binds
-- `ManifestIdentityDigest(manifest)` when it is registered -- but nothing
-- re-checked that binding afterwards. A row rewritten by SaveManifest kept its
-- `conformance_level = 'production_ready'`, its evidence reference and its
-- expiry while describing a different manifest, so the planner would pin the
-- new identity under the old attestation. `signature` exists so the row can be
-- verified on every read path instead of only at registration.
--
-- `expires_at` retires the manifest version itself. It is deliberately not the
-- same column as `conformance_expires_at`: conformance can be current while the
-- version it qualifies has been withdrawn, and collapsing them would force an
-- operator to delete evidence to retire a version.
--
-- `rollout` is the provider-declared change strategy. An undeclared strategy is
-- NULL/`{}` and the planner refuses it rather than assuming "immediate".
--
-- `compatibility` keeps its JSONB column but changes shape: the untyped keys
-- (`artifactDigest`, `licensed`, `healthy`) become typed fields alongside
-- declared core/Kubernetes version ranges. Existing rows keep the old keys,
-- which unmarshal into their typed counterparts, so no backfill is required.
--
-- Historical rows stay unsigned. This is the intended state: an unsigned
-- manifest is refused at plan time, and re-signing is an operator action with
-- the same keyring that signs conformance reports.
-- Tiers: All
-- Dependencies: 030_provider_conformance_core, 073_storage_driver_package_manifest
BEGIN;

ALTER TABLE provider_manifests ADD COLUMN IF NOT EXISTS signature JSONB NOT NULL DEFAULT '{}';
ALTER TABLE provider_manifests ADD COLUMN IF NOT EXISTS rollout JSONB NOT NULL DEFAULT '{}';
ALTER TABLE provider_manifests ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'provider_manifests_signature_object') THEN
        ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_signature_object CHECK (
            jsonb_typeof(signature) = 'object'
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'provider_manifests_rollout_object') THEN
        ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_rollout_object CHECK (
            jsonb_typeof(rollout) = 'object'
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'provider_manifests_signature_format') THEN
        ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_signature_format CHECK (
            signature->>'format' IS NULL OR signature->>'format' = 'ed25519'
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'provider_manifests_signature_complete') THEN
        ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_signature_complete CHECK (
            signature->>'format' IS NULL
            OR (btrim(coalesce(signature->>'keyId', '')) <> ''
                AND btrim(coalesce(signature->>'signedDigest', '')) <> ''
                AND btrim(coalesce(signature->>'signature', '')) <> '')
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'provider_manifests_rollout_strategy') THEN
        ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_rollout_strategy CHECK (
            rollout->>'strategy' IS NULL
            OR rollout->>'strategy' IN ('immediate', 'canary', 'progressive')
        );
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS idx_provider_manifests_manifest_expiry
    ON provider_manifests(expires_at) WHERE expires_at IS NOT NULL;

COMMIT;
