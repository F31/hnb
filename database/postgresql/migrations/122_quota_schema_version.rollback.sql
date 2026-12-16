-- Rollback: 122_quota_schema_version
--
-- Reverses 122 exactly: the four closed-set CHECK constraints first, then the
-- four additive columns.
--
-- The marker is what keeps a version 2 row from being read under legacy units.
-- Dropping it while any version 2 row exists would turn those values into
-- unversioned rows that pre-122 readers interpret as cores/Gi -- a silent
-- 1000x/1024x unit corruption. This rollback therefore refuses loudly (RAISE
-- EXCEPTION) when any tenant, workspace, namespace or tenant cluster allocation
-- is declared version 2, and it never rewrites, converts or deletes a row.
-- Roll back before version 2 writes exist, or resolve those rows explicitly
-- first.
BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'tenants'
          AND column_name = 'quota_schema_version'
    ) THEN
        IF EXISTS (SELECT 1 FROM tenants WHERE quota_schema_version = 2) THEN
            RAISE EXCEPTION '122 rollback refused: version 2 quota rows exist in tenants; dropping quota_schema_version would silently reinterpret them under legacy units';
        END IF;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'workspaces'
          AND column_name = 'quota_schema_version'
    ) THEN
        IF EXISTS (SELECT 1 FROM workspaces WHERE quota_schema_version = 2) THEN
            RAISE EXCEPTION '122 rollback refused: version 2 quota rows exist in workspaces; dropping quota_schema_version would silently reinterpret them under legacy units';
        END IF;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'namespaces'
          AND column_name = 'quota_schema_version'
    ) THEN
        IF EXISTS (SELECT 1 FROM namespaces WHERE quota_schema_version = 2) THEN
            RAISE EXCEPTION '122 rollback refused: version 2 quota rows exist in namespaces; dropping quota_schema_version would silently reinterpret them under legacy units';
        END IF;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'tenant_cluster_allocations'
          AND column_name = 'quota_schema_version'
    ) THEN
        IF EXISTS (SELECT 1 FROM tenant_cluster_allocations WHERE quota_schema_version = 2) THEN
            RAISE EXCEPTION '122 rollback refused: version 2 quota rows exist in tenant_cluster_allocations; dropping quota_schema_version would silently reinterpret them under legacy units';
        END IF;
    END IF;
END
$$;

ALTER TABLE tenants DROP CONSTRAINT IF EXISTS tenants_quota_schema_version_check;
ALTER TABLE workspaces DROP CONSTRAINT IF EXISTS workspaces_quota_schema_version_check;
ALTER TABLE namespaces DROP CONSTRAINT IF EXISTS namespaces_quota_schema_version_check;
ALTER TABLE tenant_cluster_allocations DROP CONSTRAINT IF EXISTS tenant_cluster_allocations_quota_schema_version_check;

ALTER TABLE tenants DROP COLUMN IF EXISTS quota_schema_version;
ALTER TABLE workspaces DROP COLUMN IF EXISTS quota_schema_version;
ALTER TABLE namespaces DROP COLUMN IF EXISTS quota_schema_version;
ALTER TABLE tenant_cluster_allocations DROP COLUMN IF EXISTS quota_schema_version;

COMMIT;
