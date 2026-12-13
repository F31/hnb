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

TEST_MIGRATIONS = """#!/usr/bin/env bash
static_checks() {
    [[ -f "$script_dir/../migrations/118_operation_policy_decisions.sql" ]]
    [[ -f "$script_dir/operation_policy_rollback_test.sql" ]]
    [[ -f "$script_dir/manifest_attestation_rollback_test.sql" ]]
}
psql --file "$script_dir/operation_policy_rollback_test.sql" >/dev/null
psql --file "$script_dir/manifest_attestation_rollback_test.sql" >/dev/null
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
    f"{SCRIPTS}/operation_policy_rollback_test.sql": SQL_TEST_118,
    f"{SCRIPTS}/manifest_attestation_rollback_test.sql": SQL_TEST_119,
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
