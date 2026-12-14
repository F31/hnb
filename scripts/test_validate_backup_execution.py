#!/usr/bin/env python3
"""Negative-control tests for validate_backup_execution.py (HARD-003 3.1/3.2).

Every test copies the real files into a temp root, mutates ONE thing, and asserts
the gate fails the corresponding check. One positive test proves a coherent tree
passes with the expected check count.

Run: cd scripts && python3 -m unittest -v test_validate_backup_execution
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_backup_execution import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "database/postgresql/migrations/120_backup_execution_schema.sql",
    "database/postgresql/migrations/120_backup_execution_schema.rollback.sql",
    "database/postgresql/scripts/backup_execution_schema_rollback_test.sql",
    "database/postgresql/scripts/test-migrations.sh",
    "scripts/validate_migration_rollback.py",
    "openspec/changes/production-platform-hardening/specs/platform-production-hardening/spec.md",
    "pkg/core/backup/execution.go",
    "pkg/core/backup/verification.go",
    "pkg/core/backup/verification_test.go",
    "pkg/core/backup/retention.go",
    "pkg/core/backup/retention_test.go",
    "pkg/core/backup/etcd/etcd.go",
    "pkg/core/backup/etcd/etcd_test.go",
    "pkg/core/backup/postgres/postgres.go",
    "pkg/core/backup/postgres/postgres_test.go",
    "pkg/core/backup/postgres/postgres_pgdrill_test.go",
    "database/postgresql/migrations/121_physical_pitr_backup.sql",
    "database/postgresql/migrations/121_physical_pitr_backup.rollback.sql",
    "database/postgresql/scripts/physical_pitr_schema_rollback_test.sql",
    "pkg/core/backup/postgres/physical.go",
    "pkg/core/backup/postgres/physical_test.go",
    "pkg/core/backup/postgres/physical_pgdrill_test.go",
    "pkg/core/backup/nats/nats.go",
    "pkg/core/backup/nats/nats_test.go",
    "pkg/core/backup/nats/nats_drill_test.go",
    "pkg/core/backup/harbor/harbor.go",
    "pkg/core/backup/harbor/harbor_test.go",
    "pkg/core/backup/harbor/harbor_drill_test.go",
    "pkg/core/backup/secrets/secrets.go",
    "pkg/core/backup/secrets/secrets_test.go",
    "pkg/core/backup/secrets/secrets_drill_test.go",
    "pkg/core/backup/postgres/restoredrill_evidence_test.go",
    "docs/acceptance/restore-drill-evidence.json",
]

MIGRATION = "database/postgresql/migrations/120_backup_execution_schema.sql"
ROLLBACK = "database/postgresql/migrations/120_backup_execution_schema.rollback.sql"
SQL_TEST = "database/postgresql/scripts/backup_execution_schema_rollback_test.sql"
REHEARSAL = "database/postgresql/scripts/test-migrations.sh"
CONTRACT = "pkg/core/backup/execution.go"
ETCD_EXECUTOR = "pkg/core/backup/etcd/etcd.go"
ETCD_EXECUTOR_TEST = "pkg/core/backup/etcd/etcd_test.go"
PG_EXECUTOR = "pkg/core/backup/postgres/postgres.go"
PG_EXECUTOR_TEST = "pkg/core/backup/postgres/postgres_test.go"
PG_DRILL = "pkg/core/backup/postgres/postgres_pgdrill_test.go"
PHYSICAL_MIGRATION = "database/postgresql/migrations/121_physical_pitr_backup.sql"
PHYSICAL_ROLLBACK = "database/postgresql/migrations/121_physical_pitr_backup.rollback.sql"
PHYSICAL_SQL_TEST = "database/postgresql/scripts/physical_pitr_schema_rollback_test.sql"
PHYSICAL_EXECUTOR = "pkg/core/backup/postgres/physical.go"
PHYSICAL_EXECUTOR_TEST = "pkg/core/backup/postgres/physical_test.go"
PHYSICAL_DRILL = "pkg/core/backup/postgres/physical_pgdrill_test.go"
NATS_EXECUTOR = "pkg/core/backup/nats/nats.go"
NATS_EXECUTOR_TEST = "pkg/core/backup/nats/nats_test.go"
NATS_DRILL = "pkg/core/backup/nats/nats_drill_test.go"
HARBOR_EXECUTOR = "pkg/core/backup/harbor/harbor.go"
HARBOR_EXECUTOR_TEST = "pkg/core/backup/harbor/harbor_test.go"
HARBOR_DRILL = "pkg/core/backup/harbor/harbor_drill_test.go"
SECRETS_EXECUTOR = "pkg/core/backup/secrets/secrets.go"
SECRETS_EXECUTOR_TEST = "pkg/core/backup/secrets/secrets_test.go"
SECRETS_DRILL = "pkg/core/backup/secrets/secrets_drill_test.go"
RESTORE_DRILL_HARNESS = "pkg/core/backup/postgres/restoredrill_evidence_test.go"
RESTORE_DRILL_EVIDENCE = "docs/acceptance/restore-drill-evidence.json"


def clone_tree(root: Path) -> None:
    for rel in FILES:
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(SOURCE / rel, dst)


class BackupExecutionGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        clone_tree(self.root)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _edit(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        path.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _append_before_commit(self, rel: str, addition: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn("COMMIT;", text, f"{rel}: no COMMIT anchor")
        path.write_text(text.replace("COMMIT;", addition + "\nCOMMIT;", 1), encoding="utf-8")

    def _edit_json(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        path.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"], f"expected {code}, got {result['failures']}")

    # ---- positive control -------------------------------------------------
    def test_coherent_tree_passes(self) -> None:
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 145)

    # ---- closed-set parity ------------------------------------------------
    def test_kind_removed_from_sql_rejected(self) -> None:
        self._edit(PHYSICAL_MIGRATION, "'harbor', 'secrets', 'pvc'", "'harbor', 'secrets'")
        self._assert_fails("KIND_SET_PARITY")

    def test_engine_set_rewritten_instead_of_widened_rejected(self) -> None:
        self._edit(
            PHYSICAL_MIGRATION,
            "'etcd', 'postgres', 'postgres-physical', 'nats', 'harbor', 'secrets', 'pvc'",
            "'etcd', 'postgres', 'postgres-physical', 'nats', 'harbor', 'pvc'",
        )
        self._assert_fails("ENGINE_SET_WIDENED_NOT_REWRITTEN")

    def test_kind_renamed_in_go_rejected(self) -> None:
        self._edit(CONTRACT, ' Kind = "pvc"', ' Kind = "pvcdata"')
        self._assert_fails("KIND_SET_PARITY")

    def test_plane_value_changed_rejected(self) -> None:
        self._edit(CONTRACT, 'PlaneMarket   Plane = "market"', 'PlaneMarket   Plane = "marketplace"')
        self._assert_fails("PLANE_SET_PARITY")

    def test_check_key_removed_from_sql_rejected(self) -> None:
        self._edit(MIGRATION, ", 'rpo'", "")
        self._assert_fails("CHECK_KEY_SET_PARITY")

    def test_skipped_outcome_reintroduced_rejected(self) -> None:
        self._edit(MIGRATION, "CHECK (outcome IN ('passed', 'failed'))",
                   "CHECK (outcome IN ('passed', 'failed', 'skipped'))")
        self._assert_fails("OUTCOME_SET_PARITY")

    def test_retention_reason_drift_rejected(self) -> None:
        self._edit("pkg/core/backup/retention.go",
                   'RetentionExpired              RetentionReason = "expired"',
                   'RetentionExpired              RetentionReason = "expired_at"')
        self._assert_fails("RETENTION_REASON_SET_PARITY")

    def test_kind_not_covered_by_spec_rejected(self) -> None:
        self._edit(
            "openspec/changes/production-platform-hardening/specs/platform-production-hardening/spec.md",
            "NATS JetStream",
            "NATS",
        )
        self._assert_fails("KIND_SPEC_COVERAGE")

    # ---- schema guards ----------------------------------------------------
    def test_plaintext_key_column_rejected(self) -> None:
        self._append_before_commit(
            MIGRATION, "ALTER TABLE backup_tasks ADD COLUMN IF NOT EXISTS master_key TEXT;"
        )
        self._assert_fails("NO_PLAINTEXT_KEY_COLUMN")

    def test_key_ref_without_uri_scheme_rejected(self) -> None:
        self._edit(MIGRATION, "'^[a-z][a-z0-9+.-]*://[^[:space:]]+$'", "'^[a-z]+$'")
        self._assert_fails("KEY_REF_IS_URI")

    def test_success_without_passed_verification_rejected(self) -> None:
        self._edit(
            MIGRATION,
            "CHECK (status <> 'success' OR (verification_status = 'passed' AND restored_at IS NOT NULL))",
            "CHECK (status <> 'success' OR verification_status IS NOT NULL)",
        )
        self._assert_fails("RESTORE_REQUIRES_VERIFICATION")

    def test_cascade_source_backup_rejected(self) -> None:
        self._edit(MIGRATION, "REFERENCES backup_tasks(id) ON DELETE RESTRICT",
                   "REFERENCES backup_tasks(id) ON DELETE CASCADE")
        self._assert_fails("SOURCE_BACKUP_PINNED")

    def test_retention_index_removed_rejected(self) -> None:
        self._edit(MIGRATION, "idx_backup_tasks_retain_until", "idx_backup_tasks_retention")
        self._assert_fails("RETENTION_SCAN_INDEX")

    def test_rollback_missing_evidence_drop_rejected(self) -> None:
        self._edit(ROLLBACK, "DROP TABLE IF EXISTS backup_verifications;", "")
        self._assert_fails("ROLLBACK_COVERS_EVIDENCE")

    def test_missing_rollback_file_rejected(self) -> None:
        (self.root / ROLLBACK).unlink()
        result = evaluate(self.root)
        self.assertFalse(result["coherent"])
        self.assertIn("MIGRATION_PRESENT", result["failures"])

    # ---- contract hygiene -------------------------------------------------
    def test_external_dependency_in_contract_rejected(self) -> None:
        self._edit(CONTRACT, '\t"regexp"', '\t"regexp"\n\n\t"github.com/lib/pq"')
        self._assert_fails("CONTRACT_STDLIB_ONLY")

    def test_registry_duplicate_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, "is already registered", "is being replaced")
        self._assert_fails("REGISTRY_FAIL_CLOSED")

    # ---- rehearsal wiring -------------------------------------------------
    def test_missing_sql_negative_control_rejected(self) -> None:
        self._edit(SQL_TEST, "RAISE EXCEPTION 'retention reason CHECK missing: unknown reason accepted';",
                   "RAISE EXCEPTION 'unknown reason accepted';")
        self._assert_fails("SQL_NEGATIVE_CONTROLS")

    def test_rehearsal_pin_removed_rejected(self) -> None:
        self._edit(REHEARSAL, '    [[ -f "$script_dir/backup_execution_schema_rollback_test.sql" ]]\n', "")
        self._assert_fails("REHEARSAL_WIRED")

    # ---- physical base backup + PITR (3.4b) --------------------------------
    def test_missing_physical_executor_rejected(self) -> None:
        (self.root / PHYSICAL_EXECUTOR).unlink()
        self._assert_fails("PHYSICAL_EXECUTOR_PRESENT")

    def test_physical_executor_kind_drift_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, "return backup.KindPostgresPhysical", "return backup.KindPostgres")
        self._assert_fails("PHYSICAL_EXECUTOR_KIND")

    def test_physical_artifact_accepting_plane_rejected(self) -> None:
        self._edit(CONTRACT, 'a.Kind == KindPostgresPhysical && a.Plane != ""', 'a.Kind == KindPostgresPhysical && false')
        self._assert_fails("PHYSICAL_KIND_IS_CLUSTER_WIDE")

    def test_base_backup_without_archive_guard_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, "if !status.Ready {", "if false {")
        self._assert_fails("PHYSICAL_REQUIRES_ARCHIVING")

    def test_physical_anchor_read_from_clock_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, 'case "START WAL LOCATION":', 'case "START TIME":')
        self._assert_fails("PHYSICAL_ANCHOR_FROM_BACKUP_LABEL")

    def test_dir_digest_over_bytes_only_rejected(self) -> None:
        self._edit(
            PHYSICAL_EXECUTOR,
            'fmt.Fprintf(hash, "%s\\x00%d\\x00", filepath.ToSlash(rel), info.Size())',
            "fmt.Fprintf(hash, \"%d\\x00\", info.Size())",
        )
        self._assert_fails("PHYSICAL_DIGEST_INCLUDES_NAMES")

    def test_restore_pitr_ignoring_isolation_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, "if !target.Isolated {", "if target.Isolated {")
        self._assert_fails("PHYSICAL_RESTORE_REFUSES_UNSAFE_TARGET")

    def test_recovery_settings_without_restore_command_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, "restore_command = '%s'", "restore_command = 'cp'")
        self._assert_fails("PHYSICAL_RESTORE_WRITES_RECOVERY")

    def test_verify_pitr_accepting_replaying_target_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, "if inRecovery {", "if false {")
        self._assert_fails("PHYSICAL_VERIFY_PITR_FAIL_CLOSED")

    def test_wal_ref_credential_guard_removed_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, 'if strings.Contains(ref, "@") {', "if false {")
        self._assert_fails("PHYSICAL_WAL_REF_NO_CREDENTIALS")

    def test_boolean_parser_collapsed_to_t_only_rejected(self) -> None:
        self._edit(PHYSICAL_EXECUTOR, 'case "f", "false":', 'case "f":')
        self._assert_fails("PHYSICAL_BOOLEAN_PARSED_EXPLICITLY")

    def test_physical_sql_negative_control_removed_rejected(self) -> None:
        self._edit(
            PHYSICAL_SQL_TEST,
            "RAISE EXCEPTION 'physical_range CHECK missing: stop LSN before start LSN accepted';",
            "RAISE EXCEPTION 'stop before start accepted';",
        )
        self._assert_fails("PHYSICAL_SQL_NEGATIVE_CONTROLS")

    def test_physical_anchor_not_bound_to_engine_rejected(self) -> None:
        self._edit(
            PHYSICAL_MIGRATION,
            "CHECK ((engine = 'postgres-physical') = (",
            "CHECK ((engine = 'postgres') = (",
        )
        self._assert_fails("PHYSICAL_ANCHOR_BOUND_TO_ENGINE")

    def test_physical_rollback_missing_column_rejected(self) -> None:
        self._edit(PHYSICAL_ROLLBACK, "ALTER TABLE backup_tasks DROP COLUMN IF EXISTS wal_archive_ref;\n", "")
        self._assert_fails("PHYSICAL_ROLLBACK_REVERSES_EVERY_COLUMN")

    def test_physical_rehearsal_pin_removed_rejected(self) -> None:
        self._edit(REHEARSAL, '    [[ -f "$script_dir/physical_pitr_schema_rollback_test.sql" ]]\n', "")
        self._assert_fails("PHYSICAL_REHEARSAL_WIRED")

    def test_physical_migration_gate_registration_removed_rejected(self) -> None:
        self._edit(
            "scripts/validate_migration_rollback.py",
            '    "121_physical_pitr_backup": "physical_pitr_schema_rollback_test.sql",\n',
            "",
        )
        self._assert_fails("PHYSICAL_MIGRATION_GATE_REGISTERED")

    def test_migration_gate_registration_removed_rejected(self) -> None:
        self._edit(
            "scripts/validate_migration_rollback.py",
            '    "120_backup_execution_schema": "backup_execution_schema_rollback_test.sql",\n',
            "",
        )
        self._assert_fails("MIGRATION_GATE_REGISTERED")


    # ---- etcd executor (3.3) ----------------------------------------------
    def test_missing_etcd_executor_rejected(self) -> None:
        (self.root / ETCD_EXECUTOR).unlink()
        self._assert_fails("ETCD_EXECUTOR_PRESENT")

    def test_etcd_executor_kind_drift_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR, "return backup.KindEtcd", "return backup.KindPVC")
        self._assert_fails("ETCD_EXECUTOR_KIND")

    def test_etcd_verify_without_rehash_rejected(self) -> None:
        self._edit(
            ETCD_EXECUTOR,
            "if digest != art.Digest || size != art.SizeBytes {",
            "if false {",
        )
        self._assert_fails("ETCD_VERIFY_RECOMPUTES_DIGEST")

    def test_etcd_verify_without_status_crosscheck_rejected(self) -> None:
        self._edit(
            ETCD_EXECUTOR,
            "if status.Hash != record.Hash || status.Revision != record.Revision {",
            "if false {",
        )
        self._assert_fails("ETCD_VERIFY_CROSSCHECKS_STATUS")

    def test_etcd_restore_live_target_allowed_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR, "if !req.Isolated {", "if req.Isolated {")
        self._assert_fails("ETCD_RESTORE_REQUIRES_ISOLATION")

    def test_etcd_semantic_check_marked_passed_rejected(self) -> None:
        self._edit(
            ETCD_EXECUTOR,
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomeFailed,",
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomePassed,",
        )
        self._assert_fails("ETCD_SEMANTIC_CHECKS_FAIL_CLOSED")

    def test_etcd_promote_before_verify_rejected(self) -> None:
        # Remove the pre-promotion verification entirely: the gate must notice
        # that nothing verifies the snapshot before it becomes an artifact.
        self._edit(ETCD_EXECUTOR, "if err := status.verify(); err != nil {", "if err := error(nil); err != nil {")
        self._assert_fails("ETCD_PROMOTE_AFTER_VERIFY")

    def test_etcd_failed_backup_cleanup_removed_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR, "_ = os.Remove(e.manifestPath(backupID))", "_ = backupID")
        self._assert_fails("ETCD_FAILED_BACKUP_LEAVES_NOTHING")

    def test_etcd_restore_deleting_snapshot_rejected(self) -> None:
        self._edit(
            ETCD_EXECUTOR,
            "defer os.RemoveAll(dataDir)",
            "defer os.RemoveAll(dataDir)\n\tdefer os.Remove(e.snapshotPath(art.BackupID))",
        )
        self._assert_fails("ETCD_RESTORE_KEEPS_PREVIOUS_SET")

    def test_etcd_snapshot_permissions_loosened_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR, "os.Chmod(tmpPath, 0o600)", "os.Chmod(tmpPath, 0o644)")
        self._assert_fails("ETCD_SNAPSHOT_PERMISSIONS")

    def test_etcd_empty_snapshot_guard_removed_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR, "refusing to treat an empty snapshot as a backup", "accepting a small snapshot")
        self._assert_fails("ETCD_REJECTS_EMPTY_SNAPSHOT")

    def test_etcd_executor_external_dependency_rejected(self) -> None:
        self._edit(
            ETCD_EXECUTOR,
            '\t"github.com/F31/hnb/pkg/core/backup"',
            '\t"github.com/F31/hnb/pkg/core/backup"\n\n\tclientv3 "go.etcd.io/etcd/client/v3"',
        )
        self._assert_fails("ETCD_EXECUTOR_STDLIB_ONLY")

    def test_etcd_negative_tests_removed_rejected(self) -> None:
        self._edit(ETCD_EXECUTOR_TEST, "func TestVerifyDetectsSwappedSnapshotWithSameShape(", "func TestSwappedShape(")
        self._assert_fails("ETCD_EXECUTOR_NEGATIVE_TESTS")


    # ---- postgres plane executor (3.4) ------------------------------------
    def test_missing_postgres_executor_rejected(self) -> None:
        (self.root / PG_EXECUTOR).unlink()
        self._assert_fails("POSTGRES_EXECUTOR_PRESENT")

    def test_postgres_kind_drift_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "return backup.KindPostgres", "return backup.KindEtcd")
        self._assert_fails("POSTGRES_EXECUTOR_KIND")

    def test_postgres_implicit_plane_allowed_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "return backup.Artifact{}, ErrPlaneRequired", "return backup.Artifact{}, nil")
        self._assert_fails("POSTGRES_REQUIRES_EXPLICIT_PLANE")

    def test_postgres_dsn_in_manifest_rejected(self) -> None:
        self._edit(
            PG_EXECUTOR,
            '\tSourceHost  string     `json:"sourceHost"`',
            '\tSourceHost  string     `json:"sourceHost"`\n\tSourceDSN   string     `json:"sourceDsn"`',
        )
        self._assert_fails("POSTGRES_NO_DSN_IN_MANIFEST")

    def test_postgres_fake_dump_accepted_rejected(self) -> None:
        self._edit(PG_EXECUTOR, 'if string(header) != "PGDMP" {', 'if string(header) != "PKZIP" {')
        self._assert_fails("POSTGRES_REJECTS_FAKE_DUMP")

    def test_postgres_pitr_probe_guess_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "if len(fields) != 5 {", "if len(fields) == 0 {")
        self._assert_fails("POSTGRES_PITR_PROBE_FAIL_CLOSED")

    def test_postgres_pitr_attempts_logical_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "return ErrPITRUnavailable", "return nil")
        self._assert_fails("POSTGRES_PITR_REFUSES_LOGICAL")

    def test_postgres_restore_ignores_isolation_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "if !req.Isolated {", "if req.Isolated {")
        self._assert_fails("POSTGRES_RESTORE_REQUIRES_ISOLATION")

    def test_postgres_restore_without_scratch_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "has no isolated scratch DSN", "has no scratch DSN")
        self._assert_fails("POSTGRES_RESTORE_REQUIRES_SCRATCH")

    def test_postgres_semantic_check_marked_passed_rejected(self) -> None:
        self._edit(
            PG_EXECUTOR,
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomeFailed,",
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomePassed,",
        )
        self._assert_fails("POSTGRES_SEMANTIC_CHECKS_FAIL_CLOSED")

    def test_postgres_promote_before_verify_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "if err := verifyDumpMagic(tmpPath); err != nil {", "if err := error(nil); err != nil {")
        self._assert_fails("POSTGRES_PROMOTE_AFTER_VERIFY")

    def test_postgres_failed_backup_cleanup_removed_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "_ = os.Remove(e.manifestPath(backupID))", "_ = backupID")
        self._assert_fails("POSTGRES_FAILED_BACKUP_LEAVES_NOTHING")

    def test_postgres_dump_permissions_loosened_rejected(self) -> None:
        self._edit(PG_EXECUTOR, "os.Chmod(tmpPath, 0o600)", "os.Chmod(tmpPath, 0o644)")
        self._assert_fails("POSTGRES_DUMP_PERMISSIONS")

    def test_postgres_external_dependency_rejected(self) -> None:
        self._edit(
            PG_EXECUTOR,
            '\t"github.com/F31/hnb/pkg/core/backup"',
            '\t"github.com/F31/hnb/pkg/core/backup"\n\n\t"github.com/jackc/pgx/v5"',
        )
        self._assert_fails("POSTGRES_EXECUTOR_STDLIB_ONLY")

    def test_postgres_drill_without_build_tag_rejected(self) -> None:
        self._edit(PG_DRILL, "//go:build pgdrill\n", "")
        self._assert_fails("POSTGRES_DRILL_TAGGED_AND_SKIPPABLE")

    def test_postgres_negative_tests_removed_rejected(self) -> None:
        self._edit(PG_EXECUTOR_TEST, "func TestVerifyDetectsPlaneSwap(", "func TestPlaneSwap(")
        self._assert_fails("POSTGRES_NEGATIVE_TESTS")


    # ---- NATS JetStream executor (3.5) ----------------------------------
    def test_missing_nats_executor_rejected(self) -> None:
        (self.root / NATS_EXECUTOR).unlink()
        self._assert_fails("NATS_EXECUTOR_PRESENT")

    def test_nats_kind_drift_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "return backup.KindNATS", "return backup.KindPVC")
        self._assert_fails("NATS_EXECUTOR_KIND")

    def test_nats_implicit_stream_allowed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "return backup.Artifact{}, ErrStreamRequired", "return backup.Artifact{}, nil")
        self._assert_fails("NATS_REQUIRES_EXPLICIT_STREAM")

    def test_nats_credentials_in_manifest_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "credentialRe.Match(payload)", "false")
        self._assert_fails("NATS_NO_CREDENTIALS_IN_MANIFEST")

    def test_nats_empty_stream_guard_removed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "an empty stream is not a backup", "a small stream is a backup")
        self._assert_fails("NATS_REJECTS_EMPTY_STREAM_OR_FAKE_TAR")

    def test_nats_verify_without_rehash_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "digest != art.Digest || size != art.SizeBytes", "if false {")
        self._assert_fails("NATS_VERIFY_RECOMPUTES_DIGEST")

    def test_nats_verify_without_stream_crosscheck_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "!sameStringSet(entries, record.TarEntries)", "false")
        self._assert_fails("NATS_VERIFY_CROSSCHECKS_STREAM")

    def test_nats_restore_live_target_allowed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "if !req.Isolated {", "if req.Isolated {")
        self._assert_fails("NATS_RESTORE_REQUIRES_ISOLATION")

    def test_nats_restore_same_server_allowed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "sameServer(e.cfg.ServerURL, req.Target)", "false")
        self._assert_fails("NATS_RESTORE_REFUSES_SAME_SERVER")

    def test_nats_semantic_check_marked_passed_rejected(self) -> None:
        self._edit(
            NATS_EXECUTOR,
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomeFailed,",
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomePassed,",
        )
        self._assert_fails("NATS_SEMANTIC_CHECKS_FAIL_CLOSED")

    def test_nats_promote_before_verify_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "if err := verifyTarHasContent(entries); err != nil {", "if err := error(nil); err != nil {")
        self._assert_fails("NATS_PROMOTE_AFTER_VERIFY")

    def test_nats_failed_backup_cleanup_removed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR, "_ = os.Remove(e.manifestPath(backupID))", "_ = backupID")
        self._assert_fails("NATS_FAILED_BACKUP_LEAVES_NOTHING")

    def test_nats_executor_external_dependency_rejected(self) -> None:
        self._edit(
            NATS_EXECUTOR,
            '\t"github.com/F31/hnb/pkg/core/backup"',
            '\t"github.com/F31/hnb/pkg/core/backup"\n\n\t"github.com/nats-io/nats.go"',
        )
        self._assert_fails("NATS_EXECUTOR_STDLIB_ONLY")

    def test_nats_drill_without_build_tag_rejected(self) -> None:
        self._edit(NATS_DRILL, "//go:build natsdrill\n", "")
        self._assert_fails("NATS_DRILL_TAGGED_AND_SKIPPABLE")

    def test_nats_negative_tests_removed_rejected(self) -> None:
        self._edit(NATS_EXECUTOR_TEST, "func TestVerifyDetectsSwappedEntrySet(", "func TestSwappedEntrySet(")
        self._assert_fails("NATS_NEGATIVE_TESTS")


    # ---- Harbor metadata + object-store executor (3.6) ------------------
    def test_missing_harbor_executor_rejected(self) -> None:
        (self.root / HARBOR_EXECUTOR).unlink()
        self._assert_fails("HARBOR_EXECUTOR_PRESENT")

    def test_harbor_kind_drift_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "return backup.KindHarbor", "return backup.KindPVC")
        self._assert_fails("HARBOR_EXECUTOR_KIND")

    def test_harbor_scope_allowed_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "return backup.Artifact{}, ErrScopeNotAllowed", "return backup.Artifact{}, nil")
        self._assert_fails("HARBOR_IS_CLUSTER_WIDE")

    def test_harbor_empty_halves_guard_removed_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "metadataSize < minMetadataDumpBytes", "metadataSize < 0")
        self._assert_fails("HARBOR_REJECTS_EMPTY_HALVES")

    def test_harbor_credentials_in_manifest_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "credentialRe.Match(payload)", "false")
        self._assert_fails("HARBOR_NO_CREDENTIALS_IN_MANIFEST")

    def test_harbor_verify_without_rehash_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "digest != art.Digest || size != art.SizeBytes", "if false {")
        self._assert_fails("HARBOR_VERIFY_RECOMPUTES_DIGEST")

    def test_harbor_verify_without_half_crosscheck_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "objDigest != record.ObjectDigest", "false")
        self._assert_fails("HARBOR_VERIFY_CROSSCHECKS_BOTH_HALVES")

    def test_harbor_restore_live_target_allowed_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "if !req.Isolated {", "if req.Isolated {")
        self._assert_fails("HARBOR_RESTORE_REQUIRES_ISOLATION")

    def test_harbor_restore_same_target_allowed_rejected(self) -> None:
        self._edit(
            HARBOR_EXECUTOR,
            "e.cfg.ScratchObjectDir == e.cfg.ObjectSource",
            "false",
        )
        self._assert_fails("HARBOR_RESTORE_REFUSES_SAME_TARGET")

    def test_harbor_semantic_check_marked_passed_rejected(self) -> None:
        self._edit(
            HARBOR_EXECUTOR,
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomeFailed,",
            "Key:     backup.CheckSecrets,\n\t\t\tOutcome: backup.OutcomePassed,",
        )
        self._assert_fails("HARBOR_SEMANTIC_CHECKS_FAIL_CLOSED")

    def test_harbor_promote_before_verify_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "if err := verifyDumpMagic(metadataPath); err != nil {", "if err := error(nil); err != nil {")
        self._assert_fails("HARBOR_PROMOTE_AFTER_VERIFY")

    def test_harbor_failed_backup_cleanup_removed_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR, "_ = os.Remove(e.manifestPath(backupID))", "_ = backupID")
        self._assert_fails("HARBOR_FAILED_BACKUP_LEAVES_NOTHING")

    def test_harbor_path_traversal_guard_removed_rejected(self) -> None:
        # The guard exists in both readBundle and unpackTarToDir; remove every
        # occurrence or the surviving one would keep the gate green.
        path = self.root / HARBOR_EXECUTOR
        text = path.read_text(encoding="utf-8")
        self.assertIn('strings.Contains(name, "/../")', text)
        path.write_text(text.replace('strings.Contains(name, "/../")', "false"), encoding="utf-8")
        self._assert_fails("HARBOR_RESTORE_REJECTS_PATH_TRAVERSAL")

    def test_harbor_executor_external_dependency_rejected(self) -> None:
        self._edit(
            HARBOR_EXECUTOR,
            '\t"github.com/F31/hnb/pkg/core/backup"',
            '\t"github.com/F31/hnb/pkg/core/backup"\n\n\t"github.com/minio/minio-go/v7"',
        )
        self._assert_fails("HARBOR_EXECUTOR_STDLIB_ONLY")

    def test_harbor_drill_without_build_tag_rejected(self) -> None:
        self._edit(HARBOR_DRILL, "//go:build harbordrill\n", "")
        self._assert_fails("HARBOR_DRILL_TAGGED_AND_SKIPPABLE")

    def test_harbor_negative_tests_removed_rejected(self) -> None:
        self._edit(HARBOR_EXECUTOR_TEST, "func TestVerifyDetectsSwappedInnerHalf(", "func TestSwappedHalf(")
        self._assert_fails("HARBOR_NEGATIVE_TESTS")

    # ---- 5g. secrets/master-key executor (3.7) --------------------------
    def test_missing_secrets_executor_rejected(self) -> None:
        (self.root / SECRETS_EXECUTOR).unlink()
        self._assert_fails("SECRETS_EXECUTOR_PRESENT")

    def test_secrets_kind_drift_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "return backup.KindSecrets", "return backup.KindHarbor")
        self._assert_fails("SECRETS_EXECUTOR_KIND")

    def test_secrets_scope_guard_removed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, 'if scope == "" {', 'if false {')
        self._assert_fails("SECRETS_REQUIRES_SAFE_SCOPE")

    def test_secrets_encrypt_only_guard_removed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "os.Remove(plainPath)", "_ = plainPath")
        self._assert_fails("SECRETS_ENCRYPT_ONLY_NEVER_PLAINTEXT")

    def test_secrets_inline_credential_guard_removed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "credentialRe.Match(plain)", "false")
        self._assert_fails("SECRETS_REJECTS_INLINE_CREDENTIALS")

    def test_secrets_verify_without_rehash_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "digest != art.Digest || size != art.SizeBytes", "false")
        self._assert_fails("SECRETS_VERIFY_RECOMPUTES_DIGEST")

    def test_secrets_binding_crosscheck_removed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, '"secrets-"+record.Secret+"-"', '"secrets-"')
        self._assert_fails("SECRETS_VERIFY_CROSSCHECKS_BINDING")

    def test_secrets_restore_live_target_allowed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "if !req.Isolated {", "if false {")
        self._assert_fails("SECRETS_RESTORE_REQUIRES_ISOLATION")

    def test_secrets_semantic_check_marked_passed_rejected(self) -> None:
        # The four semantic checks must each be emitted as failed observations;
        # flipping one to passed means a restore could grade successful early.
        text = (self.root / SECRETS_EXECUTOR).read_text(encoding="utf-8")
        idx = text.index("CheckTenantIdentity,\n\t\t\tOutcome: backup.OutcomeFailed")
        text = text[:idx] + text[idx:].replace(
            "CheckTenantIdentity,\n\t\t\tOutcome: backup.OutcomeFailed",
            "CheckTenantIdentity,\n\t\t\tOutcome: backup.OutcomePassed",
            1,
        )
        (self.root / SECRETS_EXECUTOR).write_text(text, encoding="utf-8")
        self._assert_fails("SECRETS_SEMANTIC_CHECKS_FAIL_CLOSED")

    def test_secrets_promote_before_verify_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR, "os.Remove(e.manifestPath(backupID))", "_ = backupID")
        self._assert_fails("SECRETS_FAILED_BACKUP_LEAVES_NOTHING")

    def test_secrets_executor_external_dependency_rejected(self) -> None:
        self._edit(
            SECRETS_EXECUTOR,
            '\t"github.com/F31/hnb/pkg/core/backup"',
            '\t"github.com/F31/hnb/pkg/core/backup"\n\n\t"filippo.io/age"',
        )
        self._assert_fails("SECRETS_EXECUTOR_STDLIB_ONLY")

    def test_secrets_negative_tests_removed_rejected(self) -> None:
        self._edit(SECRETS_EXECUTOR_TEST, "func TestVerifyDetectsSecretNameMismatch(", "func TestNameMismatch(")
        self._assert_fails("SECRETS_NEGATIVE_TESTS")

    def test_secrets_drill_without_build_tag_rejected(self) -> None:
        self._edit(SECRETS_DRILL, "//go:build secretsdrill\n", "")
        self._assert_fails("SECRETS_DRILL_TAGGED_AND_SKIPPABLE")

    # ---- 5h. restore verification + retention behavior (3.8/3.9) -------
    def test_verify_budget_guard_removed_rejected(self) -> None:
        self._edit("pkg/core/backup/verification.go", "budget.RTOSeconds <= 0 || budget.RPOSeconds <= 0", "false")
        self._assert_fails("VERIFY_RESTORE_REQUIRES_DECLARED_BUDGET")

    def test_verify_fail_closed_reason_removed_rejected(self) -> None:
        # VerdictDuplicateCheck appears in both the const block and its use;
        # all occurrences must go for the gate's closed-reason set to break.
        path = self.root / "pkg/core/backup/verification.go"
        text = path.read_text(encoding="utf-8")
        path.write_text(text.replace("VerdictDuplicateCheck", "VerdictIgnored"), encoding="utf-8")
        self._assert_fails("VERIFY_RESTORE_FAIL_CLOSED_REASONS")

    def test_verify_required_budget_split_removed_rejected(self) -> None:
        self._edit("pkg/core/backup/verification.go", "BudgetChecks = []CheckKey{CheckRTO, CheckRPO}", "BudgetChecks = []CheckKey{}")
        self._assert_fails("VERIFY_REQUIRED_VS_BUDGET_SPLIT")

    def test_verify_skipped_outcome_introduced_rejected(self) -> None:
        self._edit("pkg/core/backup/verification.go", 'no "skipped"', 'an optional "skipped"')
        self._assert_fails("VERIFY_NO_SKIPPED_OUTCOME")

    def test_verify_an_executor_not_graded_rejected(self) -> None:
        text = (self.root / ETCD_EXECUTOR).read_text(encoding="utf-8")
        (self.root / ETCD_EXECUTOR).write_text(
            text.replace("backup.EvaluateRestore(checks, e.cfg.Budget)", "backup.Verdict{}"),
            encoding="utf-8",
        )
        self._assert_fails("VERIFY_ALL_EXECUTORS_GRADED")

    def test_verify_executor_handwrites_pass_rejected(self) -> None:
        text = (self.root / ETCD_EXECUTOR).read_text(encoding="utf-8")
        (self.root / ETCD_EXECUTOR).write_text(
            text.replace("Verdict: backup.EvaluateRestore(checks, e.cfg.Budget)", "Verdict: backup.Verdict{Passed: true}", 1),
            encoding="utf-8",
        )
        self._assert_fails("VERIFY_EXECUTOR_HANDWRITES_PASS:pkg/core/backup/etcd/etcd.go")

    def test_verify_semantic_check_passed_early_rejected(self) -> None:
        text = (self.root / ETCD_EXECUTOR).read_text(encoding="utf-8")
        idx = text.index("CheckTenantIdentity,")
        tail = text[idx:].replace("Outcome: backup.OutcomeFailed", "Outcome: backup.OutcomePassed", 1)
        (self.root / ETCD_EXECUTOR).write_text(text[:idx] + tail, encoding="utf-8")
        self._assert_fails("VERIFY_SEMANTIC_CHECKS_STAY_FAILED")

    def test_retention_ungoverned_refusal_removed_rejected(self) -> None:
        self._edit("pkg/core/backup/retention.go", "point.RetainUntil.IsZero()", "false")
        self._assert_fails("RETENTION_REJECTS_UNGOVERNED")

    def test_retention_last_restore_protection_removed_rejected(self) -> None:
        self._edit("pkg/core/backup/retention.go", "point.LastRestorePoint && !policy.AllowDeleteLastRestorePoint", "false")
        self._assert_fails("RETENTION_PROTECTS_LAST_RESTORE_POINT")

    def test_retention_delete_instead_of_report_rejected(self) -> None:
        self._edit("pkg/core/backup/retention.go", "never a deletion", "which deletes the backup")
        self._assert_fails("RETENTION_IS_REPORT_NOT_DELETE")

    def test_retention_order_preservation_removed_rejected(self) -> None:
        self._edit("pkg/core/backup/retention.go", "preserving input order", "in arbitrary order")
        self._assert_fails("RETENTION_REPORT_PRESERVES_ORDER")

    # ---- 3.10 clean-target drill evidence --------------------------------
    def test_drill_harness_build_tag_removed_rejected(self) -> None:
        self._edit(RESTORE_DRILL_HARNESS, "//go:build restoredrill\n", "")
        self._assert_fails("RESTORE_DRILL_HARNESS_TAGGED")

    def test_drill_evidence_missing_rejected(self) -> None:
        (self.root / RESTORE_DRILL_EVIDENCE).unlink()
        self._assert_fails("RESTORE_DRILL_HARNESS_TAGGED")

    def test_drill_evidence_hand_written_passed_verdict_rejected(self) -> None:
        # Flip one verdict to "passed" without changing its failed checks: the
        # gate re-grades from the checks and must reject the forgery.
        text = (self.root / RESTORE_DRILL_EVIDENCE).read_text(encoding="utf-8")
        self.assertIn('"passed": false', text)
        (self.root / RESTORE_DRILL_EVIDENCE).write_text(
            text.replace('"passed": false', '"passed": true', 1), encoding="utf-8"
        )
        self._assert_fails("RESTORE_DRILL_EVIDENCE_VERDICT_REGRADED_FAIL_CLOSED")

    def test_drill_evidence_missing_semantic_check_rejected(self) -> None:
        text = (self.root / RESTORE_DRILL_EVIDENCE).read_text(encoding="utf-8")
        # Remove the tenant_identity check block from the first plane.
        start = text.index('          {\n            "key": "tenant_identity"')
        end = text.index('          {\n            "key": "secrets"', start)
        (self.root / RESTORE_DRILL_EVIDENCE).write_text(text[:start] + text[end:], encoding="utf-8")
        self._assert_fails("RESTORE_DRILL_EVIDENCE_VERDICT_REGRADED_FAIL_CLOSED")

    def test_drill_evidence_rows_not_recovered_rejected(self) -> None:
        self._edit_json(RESTORE_DRILL_EVIDENCE, '"rowsObserved": 250', '"rowsObserved": 249')
        self._assert_fails("RESTORE_DRILL_EVIDENCE_DATA_RECOVERED")

    def test_drill_evidence_tamper_not_rejected_rejected(self) -> None:
        self._edit_json(RESTORE_DRILL_EVIDENCE, '"tamperRejected": true', '"tamperRejected": false')
        self._assert_fails("RESTORE_DRILL_EVIDENCE_DATA_RECOVERED")

    def test_drill_evidence_isolation_broken_rejected(self) -> None:
        self._edit_json(RESTORE_DRILL_EVIDENCE, '"distinctDatabase": true', '"distinctDatabase": false')
        self._assert_fails("RESTORE_DRILL_EVIDENCE_ISOLATED")

    def test_drill_evidence_production_claim_rejected(self) -> None:
        self._edit_json(RESTORE_DRILL_EVIDENCE, '"productionAuthorized": false', '"productionAuthorized": true')
        self._assert_fails("RESTORE_DRILL_ENV_NOT_PRODUCTION")


if __name__ == "__main__":
    unittest.main()
