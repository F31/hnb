"""Negative-control tests for scripts/validate_runtime_fallback.py (12.2/12.3).

Every meaningful invariant is broken exactly once in an isolated copy of the
repository. A gate that stays green after a projection writes to PostgreSQL, or
after the audit-before-403 call is moved, is not a gate -- it is a rubber stamp.
Two positive cases prove the gate is not simply hard-coded to fail.
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_runtime_fallback import validate

SRC = Path(__file__).resolve().parent.parent


class RuntimeFallbackTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name) / "repo"
        self.root.mkdir()
        self._copy_tree()

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _copy_tree(self) -> None:
        # Only the files the gate reads need to be present.
        rels = [
            "docs/deployment/feature-flags.yaml",
            "deploy/charts/hnb/test_crds.py",
            "cmd/platform-api/internal/stale/policy.go",
            "cmd/platform-api/internal/api/server.go",
            "cmd/platform-api/internal/api/server_test.go",
            "cmd/projection-controller/internal/projection/resource.go",
            "cmd/projection-controller/main.go",
        ]
        for rel in rels:
            src = SRC / rel
            if src.is_file():
                dst = self.root / rel
                dst.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(src, dst)

    def _edit(self, rel: str, old: str, new: str) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture needle absent: {old!r}")
        p.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, reason: str) -> None:
        report = validate(self.root)
        self.assertFalse(report["coherent"], "gate stayed green after breaking " + reason)
        self.assertIn(reason, report["failures"])

    # ---- positive controls ----
    def test_pristine_tree_is_coherent(self) -> None:
        report = validate(self.root)
        self.assertTrue(report["coherent"], f"pristine tree must be green: {report['failures']}")

    # ---- 12.2 anti-bypass ----
    def test_projection_sql_write_is_rejected(self) -> None:
        p = self.root / "cmd/projection-controller/main.go"
        p.write_text(p.read_text(encoding="utf-8") + '\nvar _ = "INSERT INTO operations"\n', encoding="utf-8")
        self._assert_fails("PROJ_NO_PG_WRITE_SQL")

    def test_projection_exec_call_is_rejected(self) -> None:
        p = self.root / "cmd/projection-controller/main.go"
        p.write_text(p.read_text(encoding="utf-8") + '\nvar _ = db.ExecContext(ctx, q)\n', encoding="utf-8")
        self._assert_fails("PROJ_NO_PG_EXEC")

    def test_projection_command_verb_is_rejected(self) -> None:
        p = self.root / "cmd/projection-controller/main.go"
        p.write_text(p.read_text(encoding="utf-8") + '\nvar _ = CreateOperation(ctx, x)\n', encoding="utf-8")
        self._assert_fails("PROJ_NO_COMMAND_CREATION")

    def test_read_model_contract_removal_is_rejected(self) -> None:
        self._edit("cmd/projection-controller/internal/projection/resource.go",
                   "derived, never an instruction", "a command stream")
        self._assert_fails("PROJ_READ_MODEL_CONTRACT")

    def test_disable_test_removal_is_rejected(self) -> None:
        self._edit("deploy/charts/hnb/test_crds.py",
                   "def test_disabling_projection_removes_only_the_schema",
                   "def test_something_unrelated")
        self._assert_fails("PROJ_DISABLE_TEST_PRESENT")

    def test_disable_test_schema_assertion_removal_is_rejected(self) -> None:
        self._edit("deploy/charts/hnb/test_crds.py",
                   "self.assertEqual(self.crds(result), [])",
                   "self.assertTrue(True)")
        self._assert_fails("PROJ_DISABLE_TEST_ASSERTS_SCHEMA_ONLY")

    def test_disable_test_workload_assertion_removal_is_rejected(self) -> None:
        self._edit("deploy/charts/hnb/test_crds.py",
                   "must not drop platform workloads", "this is fine")
        self._assert_fails("PROJ_DISABLE_TEST_ASSERTS_WORKLOAD_KEPT")

    def test_crd_consumed_as_command_is_rejected(self) -> None:
        p = self.root / "cmd/platform-api" / "main.go"
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text('package main\nvar gv = "platform.hnb.io"\n', encoding="utf-8")
        self._assert_fails("NO_CRD_AS_COMMAND")

    # ---- 12.3 audit-first policy ----
    def test_missing_outcome_is_rejected(self) -> None:
        # Remove the declaration (not just a reference in validOutcome).
        self._edit("cmd/platform-api/internal/stale/policy.go",
                   'OutcomeQueuedOffline   Outcome = "queued_offline"',
                   'OutcomeRemoved         Outcome = "removed"')
        self._assert_fails("STALE_FOUR_OUTCOMES_DECLARED")

    def test_http_outcome_table_removal_is_rejected(self) -> None:
        self._edit("cmd/platform-api/internal/api/server_test.go",
                   "func TestStalePolicyHTTPOutcomes", "func TestUnrelated")
        self._assert_fails("STALE_HTTP_FOUR_CASES")

    def test_deny_no_operation_assertion_removal_is_rejected(self) -> None:
        self._edit("cmd/platform-api/internal/api/server_test.go",
                   '{"deny", http.StatusConflict, "", 0}',
                   '{"deny", http.StatusConflict, "", 99}')
        self._assert_fails("STALE_DENY_WRITES_NO_OPERATION")

    def test_deny_audit_assertion_removal_is_rejected(self) -> None:
        self._edit("cmd/platform-api/internal/api/server_test.go",
                   'len(denials) != 1', 'len(denials) != 99')
        self._assert_fails("AUDIT_BEFORE_403_DENY_TEST")

    def test_audit_before_403_reorder_is_rejected(self) -> None:
        self._edit(
            "cmd/platform-api/internal/api/server.go",
            's.auditPermissionDenied(r, trusted, "permission_denied", route.Action, route.ResourceKind, resourceID)\n'
            '\twriteError(w, http.StatusForbidden, "permission_denied", "permission denied")',
            'writeError(w, http.StatusForbidden, "permission_denied", "permission denied")\n'
            '\ts.auditPermissionDenied(r, trusted, "permission_denied", route.Action, route.ResourceKind, resourceID)',
        )
        self._assert_fails("AUDIT_BEFORE_403_CALL_SITE")

    def test_audit_record_shape_weakening_is_rejected(self) -> None:
        self._edit("cmd/platform-api/internal/api/server.go",
                   'EventType: "permission_denied"', 'EventType: "info"')
        self._assert_fails("AUDIT_RECORD_SHAPE")

    # ---- contract wiring ----
    def test_flag_verification_unwire_is_rejected(self) -> None:
        self._edit("docs/deployment/feature-flags.yaml",
                   "TestStalePolicyHTTPOutcomes", "TestRemoved")
        self._assert_fails("FLAG_VERIFICATION_WIRED")


if __name__ == "__main__":
    unittest.main()
