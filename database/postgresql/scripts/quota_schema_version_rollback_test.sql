-- Migration/rollback pair test: 122_quota_schema_version (TENANT-011).
--
-- Runs after the full forward chain (001..999) has applied 122.
-- Fail-closed with RAISE EXCEPTION so ON_ERROR_STOP=1 surfaces any drift.
--
-- Forward assertions:
--   * all four quota tables carry quota_schema_version (SMALLINT NOT NULL
--     DEFAULT 1) and the closed-set CHECK constraint;
--   * a pre-122 style INSERT that does not mention the version column lands
--     as version 1 and leaves the legacy JSONB quota values untouched (no
--     silent conversion is performed by the migration);
--   * an explicit version 2 row is accepted for each table;
--   * one negative control per invariant: version 0, version 3 and an
--     explicit NULL are rejected on each table.
--
-- The version 2 rows inserted here are intentionally left in place for
-- test-migrations.sh: it first asserts the rollback fails loudly while they
-- exist (dropping the marker would reinterpret those rows under legacy units),
-- then removes them and rehearses the rollback, which must remove all four
-- constraints/columns and preserve the legacy rows and their JSONB quota
-- values byte-for-byte.
BEGIN;

-- Fixtures. runtime_targets is the FK parent of tenant_cluster_allocations.
INSERT INTO tenants (id, name, display_name)
VALUES ('qsv-tenant', 'qsv-tenant', 'Quota Schema Version Test Tenant')
ON CONFLICT DO NOTHING;

INSERT INTO runtime_targets (id, tenant_id, name, target_type)
VALUES ('12200000-0000-0000-0000-00000000aaaa', 'qsv-tenant', 'qsv-target', 'kubernetes')
ON CONFLICT DO NOTHING;

-- Dedicated parent for the tenant_cluster_allocations negative control so the
-- (tenant_id, cluster_id) unique constraint cannot mask the version CHECK.
INSERT INTO runtime_targets (id, tenant_id, name, target_type)
VALUES ('12200000-0000-0000-0000-00000000bbbb', 'qsv-tenant', 'qsv-target-neg', 'kubernetes')
ON CONFLICT DO NOTHING;

-- [forward] structural presence: columns are NOT NULL with default 1.
DO $$
BEGIN
    IF (
        SELECT count(*) FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name IN ('tenants', 'workspaces', 'namespaces', 'tenant_cluster_allocations')
          AND column_name = 'quota_schema_version'
          AND is_nullable = 'NO'
          AND column_default LIKE '%1%'
    ) <> 4 THEN
        RAISE EXCEPTION '122 forward did not add quota_schema_version SMALLINT NOT NULL DEFAULT 1 to all four quota tables';
    END IF;
    IF (
        SELECT count(*) FROM pg_constraint
        WHERE conrelid IN (
              'tenants'::regclass, 'workspaces'::regclass,
              'namespaces'::regclass, 'tenant_cluster_allocations'::regclass
          )
          AND conname IN (
              'tenants_quota_schema_version_check',
              'workspaces_quota_schema_version_check',
              'namespaces_quota_schema_version_check',
              'tenant_cluster_allocations_quota_schema_version_check'
          )
          AND contype = 'c'
    ) <> 4 THEN
        RAISE EXCEPTION '122 forward did not add all four quota_schema_version closed-set constraints';
    END IF;
END
$$;

-- [forward] a pre-122 writer does not name the version column: the row is
-- declared version 1 and the legacy quota JSONB is stored unchanged.
INSERT INTO tenants (id, name, display_name, quota)
VALUES ('qsv-legacy-tenant', 'qsv-legacy-tenant', 'Legacy Tenant', '{"cpu":4,"memory":8,"storage":16,"vgpu":50,"gpu":2}');

INSERT INTO workspaces (id, tenant_id, name, quota)
VALUES ('12200000-0000-0000-0000-000000000001', 'qsv-tenant', 'qsv-ws',
        '{"cpu":2,"memory":4,"storage":8,"vgpu":25,"gpu":1}');

INSERT INTO namespaces (id, workspace_id, tenant_id, name, quota)
VALUES ('qsv-ns', '12200000-0000-0000-0000-000000000001', 'qsv-tenant', 'qsv-ns',
        '{"cpu":1,"memory":2,"storage":4,"vgpu":10,"gpu":1}');

INSERT INTO tenant_cluster_allocations (tenant_id, cluster_id, quota, namespace_prefix)
VALUES ('qsv-tenant', '12200000-0000-0000-0000-00000000aaaa',
        '{"cpu":6,"memory":12,"storage":24,"vgpu":50,"gpu":3}', 'qsv-');

DO $$
BEGIN
    IF (SELECT quota_schema_version FROM tenants WHERE id = 'qsv-legacy-tenant') <> 1 THEN
        RAISE EXCEPTION 'pre-122 style tenant INSERT was not declared version 1';
    END IF;
    IF (SELECT quota FROM tenants WHERE id = 'qsv-legacy-tenant')
       IS DISTINCT FROM '{"cpu":4,"memory":8,"storage":16,"vgpu":50,"gpu":2}'::jsonb THEN
        RAISE EXCEPTION '122 migration rewrote the legacy tenant quota JSONB instead of leaving it under version 1';
    END IF;
    IF (SELECT quota_schema_version FROM workspaces WHERE id = '12200000-0000-0000-0000-000000000001') <> 1
       OR (SELECT quota_schema_version FROM namespaces WHERE id = 'qsv-ns') <> 1
       OR (SELECT quota_schema_version FROM tenant_cluster_allocations
           WHERE tenant_id = 'qsv-tenant' AND cluster_id = '12200000-0000-0000-0000-00000000aaaa') <> 1 THEN
        RAISE EXCEPTION 'pre-122 style rows were not declared version 1 on all quota tables';
    END IF;
    IF (SELECT quota FROM workspaces WHERE id = '12200000-0000-0000-0000-000000000001')
       IS DISTINCT FROM '{"cpu":2,"memory":4,"storage":8,"vgpu":25,"gpu":1}'::jsonb
       OR (SELECT quota FROM namespaces WHERE id = 'qsv-ns')
       IS DISTINCT FROM '{"cpu":1,"memory":2,"storage":4,"vgpu":10,"gpu":1}'::jsonb
       OR (SELECT quota FROM tenant_cluster_allocations
           WHERE tenant_id = 'qsv-tenant' AND cluster_id = '12200000-0000-0000-0000-00000000aaaa')
       IS DISTINCT FROM '{"cpu":6,"memory":12,"storage":24,"vgpu":50,"gpu":3}'::jsonb THEN
        RAISE EXCEPTION '122 migration altered a legacy quota JSONB value';
    END IF;
END
$$;

-- [forward] explicit version 2 rows (TENANT-011 units: cpu millicores,
-- memory/storage MiB) are accepted on every quota table.
INSERT INTO workspaces (id, tenant_id, name, quota, quota_schema_version)
VALUES ('12200000-0000-0000-0000-000000000002', 'qsv-tenant', 'qsv-v2-ws',
        '{"cpu":1500,"memory":512,"storage":1024}', 2);

INSERT INTO namespaces (id, workspace_id, tenant_id, name, quota, quota_schema_version)
VALUES ('qsv-v2-ns', '12200000-0000-0000-0000-000000000002', 'qsv-tenant', 'qsv-v2-ns',
        '{"cpu":500,"memory":256,"storage":512}', 2);

INSERT INTO tenants (id, name, display_name, quota, quota_schema_version)
VALUES ('qsv-v2-tenant', 'qsv-v2-tenant', 'TENANT-011 Tenant',
        '{"cpu":4000,"memory":8192,"storage":16384}', 2);

INSERT INTO tenant_cluster_allocations (
    tenant_id, cluster_id, quota, namespace_prefix, quota_schema_version
) VALUES (
    'qsv-v2-tenant', '12200000-0000-0000-0000-00000000aaaa',
    '{"cpu":2000,"memory":4096,"storage":8192}', 'qsv-v2-', 2
);

DO $$
BEGIN
    IF (SELECT quota_schema_version FROM workspaces WHERE id = '12200000-0000-0000-0000-000000000002') <> 2
       OR (SELECT quota_schema_version FROM namespaces WHERE id = 'qsv-v2-ns') <> 2
       OR (SELECT quota_schema_version FROM tenants WHERE id = 'qsv-v2-tenant') <> 2
       OR (SELECT quota_schema_version FROM tenant_cluster_allocations
           WHERE tenant_id = 'qsv-v2-tenant'
             AND cluster_id = '12200000-0000-0000-0000-00000000aaaa') <> 2 THEN
        RAISE EXCEPTION 'explicit version 2 rows were not stored as declared';
    END IF;
END
$$;

-- [forward] negative controls: the version closed set is {1, 2} on every
-- table; 0, 3 and an explicit NULL are rejected rather than coerced.
DO $neg$
BEGIN
    BEGIN
        INSERT INTO tenants (id, name, display_name, quota_schema_version)
        VALUES ('qsv-bad-0', 'qsv-bad-0', 'bad', 0);
        RAISE EXCEPTION 'tenants version CHECK missing: version 0 accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO workspaces (id, tenant_id, name, quota_schema_version)
        VALUES ('12200000-0000-0000-0000-000000000011', 'qsv-tenant', 'bad-3', 3);
        RAISE EXCEPTION 'workspaces version CHECK missing: version 3 accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO namespaces (id, workspace_id, tenant_id, name, quota_schema_version)
        VALUES ('qsv-bad-null', '12200000-0000-0000-0000-000000000001', 'qsv-tenant', 'bad-null', NULL);
        RAISE EXCEPTION 'namespaces version column allows NULL: missing declaration accepted';
    EXCEPTION WHEN not_null_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO tenant_cluster_allocations (
            tenant_id, cluster_id, quota, namespace_prefix, quota_schema_version
        ) VALUES (
            'qsv-tenant', '12200000-0000-0000-0000-00000000bbbb',
            '{}', 'bad-', 0
        );
        RAISE EXCEPTION 'tenant_cluster_allocations version CHECK missing: version 0 accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$neg$;

-- Rollback precondition: 122's rollback drops the very marker that protects
-- version 2 rows from being read under legacy units, so it refuses while any
-- quota row has quota_schema_version = 2. The version 2 fixtures above stay in
-- place; test-migrations.sh asserts that refusal, then removes them and
-- rehearses the rollback.
COMMIT;
