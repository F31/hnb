"""Negative-control tests for scripts/validate_migration_rollback.py.

Every test breaks exactly one binding between a forward migration and its
rollback pair (or the projection CRD coverage). A gate that stays green when a
column was added without a matching DROP is not a gate.
"""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from validate_migration_rollback import validate

MIG_DIR = "database/postgresql/migrations"
SCRIPTS = "database/postgresql/scripts"
CRD_DIR = "deploy/charts/hnb/templates"

FWD_118 = """-- Migration: 118_operation_policy_decisions
BEGIN;
ALTER TABLE operations ADD COLUMN IF NOT EXISTS policy_key TEXT;
ALTER TABLE operations ADD COLUMN IF NOT EXISTS policy_version BIGINT;
ALTER TABLE operations ADD CONSTRAINT operations_policy_ref_all_or_none CHECK (
    (policy_key IS NULL AND policy_version IS NULL)
    OR (policy_key IS NOT NULL AND policy_version IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS idx_operations_policy_version
    ON operations(tenant_id, policy_key, policy_version) WHERE policy_key IS NOT NULL;
COMMIT;
"""
RBK_118 = """-- Rollback: 118_operation_policy_decisions
BEGIN;
DROP INDEX IF EXISTS idx_operations_policy_version;
ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_ref_all_or_none;
ALTER TABLE operations DROP COLUMN IF EXISTS policy_version;
ALTER TABLE operations DROP COLUMN IF EXISTS policy_key;
COMMIT;
"""
FWD_119 = """-- Migration: 119_provider_manifest_attestation
BEGIN;
ALTER TABLE provider_manifests ADD COLUMN IF NOT EXISTS signature JSONB NOT NULL DEFAULT '{}';
ALTER TABLE provider_manifests ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
ALTER TABLE provider_manifests ADD CONSTRAINT provider_manifests_signature_object CHECK (
    jsonb_typeof(signature) = 'object'
);
CREATE INDEX IF NOT EXISTS idx_provider_manifests_manifest_expiry
    ON provider_manifests(expires_at) WHERE expires_at IS NOT NULL;
COMMIT;
"""
RBK_119 = """-- Rollback: 119_provider_manifest_attestation
BEGIN;
DROP INDEX IF EXISTS idx_provider_manifests_manifest_expiry;
ALTER TABLE provider_manifests DROP CONSTRAINT IF EXISTS provider_manifests_signature_object;
ALTER TABLE provider_manifests DROP COLUMN IF EXISTS expires_at;
ALTER TABLE provider_manifests DROP COLUMN IF EXISTS signature;
COMMIT;
"""
SQL_TEST_118 = "BEGIN;\nDO $$\nBEGIN\n    RAISE EXCEPTION 'bad';\nEND\n$$;\nCOMMIT;\n"
SQL_TEST_119 = "BEGIN;\nDO $$\nBEGIN\n    RAISE EXCEPTION 'bad';\nEND\n$$;\nCOMMIT;\n"

FWD_120 = """-- Migration: 120_backup_execution_schema
BEGIN;
ALTER TABLE backup_tasks ADD COLUMN IF NOT EXISTS engine TEXT;
ALTER TABLE restore_tasks ADD COLUMN IF NOT EXISTS source_backup_task_id UUID;
ALTER TABLE backup_tasks ADD CONSTRAINT backup_tasks_engine_check CHECK (
    engine IS NULL OR engine IN ('etcd', 'postgres')
);
CREATE INDEX IF NOT EXISTS idx_backup_tasks_retain_until
    ON backup_tasks (engine) WHERE engine IS NOT NULL;
COMMIT;
"""
RBK_120 = """-- Rollback: 120_backup_execution_schema
BEGIN;
DROP INDEX IF EXISTS idx_backup_tasks_retain_until;
ALTER TABLE backup_tasks DROP CONSTRAINT IF EXISTS backup_tasks_engine_check;
ALTER TABLE restore_tasks DROP COLUMN IF EXISTS source_backup_task_id;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS engine;
COMMIT;
"""
SQL_TEST_120 = "BEGIN;\nDO $$\nBEGIN\n    RAISE EXCEPTION 'bad';\nEND\n$$;\nCOMMIT;\n"

FWD_121 = """-- Migration: 121_physical_pitr_backup
BEGIN;
ALTER TABLE backup_tasks
    ADD COLUMN IF NOT EXISTS base_backup_start_lsn PG_LSN,
    ADD COLUMN IF NOT EXISTS wal_archive_ref TEXT;
ALTER TABLE backup_tasks
    ADD CONSTRAINT backup_tasks_wal_archive_ref_scheme CHECK (wal_archive_ref IS NULL OR wal_archive_ref ~ '^[a-z]+://');
CREATE INDEX IF NOT EXISTS idx_backup_tasks_physical_anchor
    ON backup_tasks (base_backup_start_lsn) WHERE base_backup_start_lsn IS NOT NULL;
COMMIT;
"""
RBK_121 = """-- Rollback: 121_physical_pitr_backup
BEGIN;
DROP INDEX IF EXISTS idx_backup_tasks_physical_anchor;
ALTER TABLE backup_tasks DROP CONSTRAINT IF EXISTS backup_tasks_wal_archive_ref_scheme;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS wal_archive_ref;
ALTER TABLE backup_tasks DROP COLUMN IF EXISTS base_backup_start_lsn;
COMMIT;
"""
SQL_TEST_121 = "BEGIN;\nDO $$\nBEGIN\n    RAISE EXCEPTION 'bad';\nEND\n$$;\nCOMMIT;\n"

FWD_122 = """-- Migration: 122_quota_schema_version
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
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tenants_quota_schema_version_check') THEN
        ALTER TABLE tenants ADD CONSTRAINT tenants_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'workspaces_quota_schema_version_check') THEN
        ALTER TABLE workspaces ADD CONSTRAINT workspaces_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'namespaces_quota_schema_version_check') THEN
        ALTER TABLE namespaces ADD CONSTRAINT namespaces_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tenant_cluster_allocations_quota_schema_version_check') THEN
        ALTER TABLE tenant_cluster_allocations ADD CONSTRAINT tenant_cluster_allocations_quota_schema_version_check
            CHECK (quota_schema_version IN (1, 2));
    END IF;
END
$$;
COMMIT;
"""
RBK_122 = """-- Rollback: 122_quota_schema_version
BEGIN;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM tenants WHERE quota_schema_version = 2) THEN
        RAISE EXCEPTION '122 rollback refused: version 2 quota rows exist in tenants';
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
"""
SQL_TEST_122 = "BEGIN;\nDO $$\nBEGIN\n    RAISE EXCEPTION 'bad';\nEND\n$$;\nCOMMIT;\n"

TEST_MIGRATIONS = """#!/usr/bin/env bash
static_checks() {
    [[ -f "$script_dir/../migrations/118_operation_policy_decisions.sql" ]]
    [[ -f "$script_dir/operation_policy_rollback_test.sql" ]]
    [[ -f "$script_dir/manifest_attestation_rollback_test.sql" ]]
    [[ -f "$script_dir/backup_execution_schema_rollback_test.sql" ]]
    [[ -f "$script_dir/physical_pitr_schema_rollback_test.sql" ]]
    [[ -f "$script_dir/../migrations/122_quota_schema_version.sql" ]]
    [[ -f "$script_dir/quota_schema_version_rollback_test.sql" ]]
}
psql --file "$script_dir/operation_policy_rollback_test.sql" >/dev/null
psql --file "$script_dir/manifest_attestation_rollback_test.sql" >/dev/null
psql --file "$script_dir/backup_execution_schema_rollback_test.sql" >/dev/null
psql --file "$script_dir/physical_pitr_schema_rollback_test.sql" >/dev/null
psql --file "$script_dir/quota_schema_version_rollback_test.sql" >/dev/null
"""


def crd(name: str, version: str = "v1alpha1", keep: bool = True) -> str:
    policy = "    helm.sh/resource-policy: keep\n" if keep else ""
    return (
        "apiVersion: apiextensions.k8s.io/v1\n"
        "kind: CustomResourceDefinition\n"
        "metadata:\n"
        f"  name: {name}.platform.hnb.io\n"
        f"labels:\n{policy}"
        "spec:\n"
        "  group: platform.hnb.io\n"
        f"  versions:\n    - name: {version}\n      served: true\n      storage: true\n"
    )


FILES = {
    f"{MIG_DIR}/118_operation_policy_decisions.sql": FWD_118,
    f"{MIG_DIR}/118_operation_policy_decisions.rollback.sql": RBK_118,
    f"{MIG_DIR}/119_provider_manifest_attestation.sql": FWD_119,
    f"{MIG_DIR}/119_provider_manifest_attestation.rollback.sql": RBK_119,
    f"{MIG_DIR}/120_backup_execution_schema.sql": FWD_120,
    f"{MIG_DIR}/120_backup_execution_schema.rollback.sql": RBK_120,
    f"{SCRIPTS}/operation_policy_rollback_test.sql": SQL_TEST_118,
    f"{SCRIPTS}/manifest_attestation_rollback_test.sql": SQL_TEST_119,
    f"{SCRIPTS}/backup_execution_schema_rollback_test.sql": SQL_TEST_120,
    f"{MIG_DIR}/121_physical_pitr_backup.sql": FWD_121,
    f"{MIG_DIR}/121_physical_pitr_backup.rollback.sql": RBK_121,
    f"{SCRIPTS}/physical_pitr_schema_rollback_test.sql": SQL_TEST_121,
    f"{MIG_DIR}/122_quota_schema_version.sql": FWD_122,
    f"{MIG_DIR}/122_quota_schema_version.rollback.sql": RBK_122,
    f"{SCRIPTS}/quota_schema_version_rollback_test.sql": SQL_TEST_122,
    f"{SCRIPTS}/test-migrations.sh": TEST_MIGRATIONS,
    f"{CRD_DIR}/crd-runtime-target.yaml": crd("runtimetargets"),
    f"{CRD_DIR}/crd-hnb-operation.yaml": crd("hnboperations"),
    f"{CRD_DIR}/crd-hnb-release.yaml": crd("hnbreleases"),
    f"{CRD_DIR}/crd-hnb-backup-policy.yaml": crd("hnbbackuppolicies"),
    f"{CRD_DIR}/crd-hnb-maintenance-policy.yaml": crd("hnbmaintenancepolicies"),
    "cmd/projection-controller/internal/projection/resource.go": 'Version = "v1alpha1"\n',
    "cmd/projection-controller/internal/projection/crdconformance_test.go": "package projection\n// TestRenderedObjectsSatisfyCRDSchema\n",
    "deploy/charts/hnb/test_crds.py": "class T:\n    def test_disabling_projection_removes_only_the_schema(self):\n        pass\n",
}


class MigrationRollbackGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        for rel, content in FILES.items():
            path = self.root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def write(self, rel: str, content: str) -> None:
        (self.root / rel).write_text(content, encoding="utf-8")

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, rel)
        path.write_text(text.replace(old, new, 1), encoding="utf-8")

    def assert_has_error(self, needle: str) -> None:
        result = validate(self.root)
        self.assertTrue(
            any(needle in e for e in result["errors"]),
            f"expected error containing {needle!r}, got {result['errors']}",
        )

    def test_fixture_is_valid(self) -> None:
        self.assertEqual(validate(self.root)["errors"], [])

    def test_missing_rollback_file_is_caught(self) -> None:
        (self.root / f"{MIG_DIR}/119_provider_manifest_attestation.rollback.sql").unlink()
        self.assert_has_error("missing rollback")

    def test_added_column_without_drop_is_caught(self) -> None:
        self.replace(f"{MIG_DIR}/118_operation_policy_decisions.rollback.sql",
                     "ALTER TABLE operations DROP COLUMN IF EXISTS policy_version;\n", "")
        self.assert_has_error("no DROP for added column policy_version")

    def test_drop_without_add_is_caught(self) -> None:
        self.replace(f"{MIG_DIR}/119_provider_manifest_attestation.rollback.sql",
                     "ALTER TABLE provider_manifests DROP COLUMN IF EXISTS signature;\n",
                     "ALTER TABLE provider_manifests DROP COLUMN IF EXISTS phantom;\n")
        self.assert_has_error("no matching forward ADD")

    def test_added_constraint_without_drop_is_caught(self) -> None:
        self.replace(f"{MIG_DIR}/118_operation_policy_decisions.rollback.sql",
                     "ALTER TABLE operations DROP CONSTRAINT IF EXISTS operations_policy_ref_all_or_none;\n", "")
        self.assert_has_error("no DROP for added constraint operations_policy_ref_all_or_none")

    def test_added_index_without_drop_is_caught(self) -> None:
        self.replace(f"{MIG_DIR}/119_provider_manifest_attestation.rollback.sql",
                     "DROP INDEX IF EXISTS idx_provider_manifests_manifest_expiry;\n", "")
        self.assert_has_error("no DROP for added index idx_provider_manifests_manifest_expiry")

    def test_backup_execution_pair_is_registered(self) -> None:
        # HARD-003 3.2: the 120 pair must be gated, not merely present on disk.
        self.replace(f"{MIG_DIR}/120_backup_execution_schema.rollback.sql",
                     "ALTER TABLE backup_tasks DROP COLUMN IF EXISTS engine;\n", "")
        self.assert_has_error("no DROP for added column engine")

    def test_quota_schema_version_pair_is_registered(self) -> None:
        # TENANT-011: the 122 pair must be gated, not merely present on disk.
        # Object matching is set-based (the four tables share the column name),
        # so removing one DROP line is not enough: remove them all. Each half is
        # mutated on a fresh fixture so the rollback keeps some recognisable DDL.
        rbk_columns = f"{MIG_DIR}/122_quota_schema_version.rollback.sql"
        for table in ("tenants", "workspaces", "namespaces", "tenant_cluster_allocations"):
            self.replace(rbk_columns, f"ALTER TABLE {table} DROP COLUMN IF EXISTS quota_schema_version;\n", "")
        self.assert_has_error("no DROP for added column quota_schema_version")
        self.tearDown()
        self.setUp()
        rbk_constraints = f"{MIG_DIR}/122_quota_schema_version.rollback.sql"
        for table in ("tenants", "workspaces", "namespaces", "tenant_cluster_allocations"):
            self.replace(
                rbk_constraints,
                f"ALTER TABLE {table} DROP CONSTRAINT IF EXISTS {table}_quota_schema_version_check;\n",
                "",
            )
        self.assert_has_error("no DROP for added constraint tenants_quota_schema_version_check")

    def test_sql_test_not_invoked_is_caught(self) -> None:
        self.replace(f"{SCRIPTS}/test-migrations.sh",
                     'psql --file "$script_dir/operation_policy_rollback_test.sql" >/dev/null\n', "")
        self.assert_has_error("never invoked the SQL test")

    def test_sql_test_static_check_missing_is_caught(self) -> None:
        self.replace(f"{SCRIPTS}/test-migrations.sh",
                     '    [[ -f "$script_dir/operation_policy_rollback_test.sql" ]]\n', "")
        self.assert_has_error("static_checks does not pin")

    def test_sql_test_file_missing_is_caught(self) -> None:
        (self.root / f"{SCRIPTS}/manifest_attestation_rollback_test.sql").unlink()
        # The test-migrations.sh still references it; gate must report both.
        self.assert_has_error("SQL test file does not exist")

    def test_crd_missing_is_caught(self) -> None:
        (self.root / f"{CRD_DIR}/crd-hnb-release.yaml").unlink()
        self.assert_has_error("missing projection CRD")

    def test_crd_wrong_served_version_is_caught(self) -> None:
        self.replace(f"{CRD_DIR}/crd-runtime-target.yaml", "    - name: v1alpha1\n", "    - name: v1beta1\n")
        self.assert_has_error("does not serve")

    def test_crd_without_keep_policy_is_caught(self) -> None:
        self.replace(f"{CRD_DIR}/crd-hnb-operation.yaml", "    helm.sh/resource-policy: keep\n", "")
        self.assert_has_error("resource-policy: keep")

    def test_crd_not_rendered_in_tests_is_caught(self) -> None:
        self.write(f"{CRD_DIR}/crd-hnb-release.yaml", crd("hnbreleases") + "# marker\n")
        # Remove conformance coverage by emptying the file's test reference.
        self.write("cmd/projection-controller/internal/projection/crdconformance_test.go", "package projection\n// no schema test\n")
        self.assert_has_error("CRD schema conformance")

    def test_unparseable_forward_fails_loudly(self) -> None:
        self.write(f"{MIG_DIR}/118_operation_policy_decisions.sql", "this is not SQL at all;\n")
        with self.assertRaises(ValueError):
            validate(self.root)

    def test_unparseable_rollback_fails_loudly(self) -> None:
        self.write(f"{MIG_DIR}/119_provider_manifest_attestation.rollback.sql", "nonsense;\n")
        with self.assertRaises(ValueError):
            validate(self.root)


if __name__ == "__main__":
    unittest.main()
