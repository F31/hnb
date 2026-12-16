-- Migration: 122_quota_schema_version
-- Description: Declare the unit schema version of persisted quota rows (TENANT-011).
--
-- TENANT-011 requires every quota field to declare its unit and requires
-- persisted data to carry a schema-version marker whenever the stored units
-- differ from the new internal units. Before this migration `tenants.quota`,
-- `workspaces.quota`, `namespaces.quota` and
-- `tenant_cluster_allocations.quota` were bare JSONB objects written in the
-- legacy units documented in docs/api-quota-system.md: CPU cores, memory and
-- storage Gi, vgpu percent, vram MB, gpu cards.
--
-- This migration adds the marker and nothing else:
--
--   * `quota_schema_version` is NOT NULL DEFAULT 1 on all four tables, so every
--     existing row is explicitly declared version 1 (legacy units) and every
--     pre-122 writer -- which does not name the column -- keeps writing
--     version 1, matching the units it actually writes.
--   * The stored `quota` JSONB is NOT rewritten and NOT converted: no value is
--     overwritten in place. Legacy rows remain the source of truth under version
--     1, and readers MUST interpret a row by its declared version and convert
--     explicitly (pkg/core.ConvertQuotaToTENANT011). Reading a version 1 row as
--     if it were version 2 would be exactly the silent unit reinterpretation
--     TENANT-011 forbids.
--   * The closed set {1, 2} is enforced by one CHECK per table. Version 2 is the
--     TENANT-011 internal storage schema: CPU millicores (1000m = 1 core),
--     memory/storage/vram MiB, vgpu percent 1-100, gpu cards.
--
-- Conversion evidence: the version 1 -> version 2 mapping is explicit and
-- reversible for exactly representable values (cpu x1000, memory/storage x1024,
-- vgpu/gpu unchanged; non-zero legacy vram is refused because decimal MB vs
-- binary MiB cannot be decided without evidence). It lives in
-- pkg/core/quota_units.go with unit tests and is recorded in
-- docs/api-quota-system.md.
--
-- Additive only: existing INSERTs that do not mention the column keep working
-- and are declared version 1.
BEGIN;

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS quota_schema_version SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS quota_schema_version SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE namespaces
    ADD COLUMN IF NOT EXISTS quota_schema_version SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE tenant_cluster_allocations
    ADD COLUMN IF NOT EXISTS quota_schema_version SMALLINT NOT NULL DEFAULT 1;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'tenants'::regclass AND conname = 'tenants_quota_schema_version_check'
    ) THEN
        ALTER TABLE tenants ADD CONSTRAINT tenants_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'workspaces'::regclass AND conname = 'workspaces_quota_schema_version_check'
    ) THEN
        ALTER TABLE workspaces ADD CONSTRAINT workspaces_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'namespaces'::regclass AND conname = 'namespaces_quota_schema_version_check'
    ) THEN
        ALTER TABLE namespaces ADD CONSTRAINT namespaces_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'tenant_cluster_allocations'::regclass
          AND conname = 'tenant_cluster_allocations_quota_schema_version_check'
    ) THEN
        ALTER TABLE tenant_cluster_allocations
            ADD CONSTRAINT tenant_cluster_allocations_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
END
$$;

COMMIT;
