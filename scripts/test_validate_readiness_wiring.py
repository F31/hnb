"""Negative-control tests for scripts/validate_readiness_wiring.py.

Each test breaks one link between the Go readiness gate, the CLI call sites,
and the register. A gate that stays green after hnbctl reverts to
`!functionalTest` or after a gate status drifts is not a gate.
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_readiness_wiring import validate

SRC = Path(__file__).resolve().parent.parent

FILES = [
    "pkg/core/readiness/readiness.go",
    "cmd/hnbctl/internal/cli/run.go",
    "cmd/hnbctl/internal/cli/profile_lifecycle.go",
    "docs/acceptance/production-readiness-register.yaml",
]


class ReadinessWiringTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name) / "repo"
        self.root.mkdir()
        for rel in FILES:
            dst = self.root / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(SRC / rel, dst)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _edit(self, rel: str, old: str, new: str) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture needle absent: {old!r}")
        p.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, reason: str) -> None:
        report = validate(self.root)
        self.assertFalse(report["coherent"], "gate stayed green after breaking " + reason)
        self.assertIn(reason, report["failures"])

    def test_pristine_tree_is_coherent(self) -> None:
        self.assertTrue(validate(self.root)["coherent"])

    def test_install_functional_inversion_rejected(self) -> None:
        self._edit("cmd/hnbctl/internal/cli/run.go",
                   '"productionAuthorized": verdict.ProductionAuthorized',
                   '"productionAuthorized": !opts.functionalTest && executed')
        self._assert_fails("CLI_INSTALL_NO_FUNCTIONAL_INVERSION")

    def test_install_verdict_removal_rejected(self) -> None:
        self._edit("cmd/hnbctl/internal/cli/run.go",
                   "verdict := readiness.CurrentReadiness(time.Now().UTC())",
                   "verdict := struct{ ProductionAuthorized bool }{true}")
        self._assert_fails("CLI_INSTALL_USES_GO_VERDICT")

    def test_upgrade_functional_inversion_rejected(self) -> None:
        self._edit("cmd/hnbctl/internal/cli/profile_lifecycle.go",
                   "verdict.ProductionAuthorized, readiness.FormatReasonCodes(verdict.ReasonCodes), rollback, supplyChain)",
                   "!functionalTest, readiness.FormatReasonCodes(verdict.ReasonCodes), rollback, supplyChain)")
        self._assert_fails("CLI_UPGRADE_NO_FUNCTIONAL_INVERSION")

    def test_upgrade_verdict_removal_rejected(self) -> None:
        self._edit("cmd/hnbctl/internal/cli/profile_lifecycle.go",
                   "verdict := readiness.CurrentReadiness(time.Now())",
                   "verdict := struct{ ProductionAuthorized bool; ReasonCodes []string }{true, nil}")
        self._assert_fails("CLI_UPGRADE_USES_GO_VERDICT")

    def test_go_status_map_removal_rejected(self) -> None:
        self._edit("pkg/core/readiness/readiness.go",
                   "func CurrentHardeningGates() []GateState {",
                   "func RemovedHardeningGates() []GateState {")
        self._assert_fails("GO_STATUS_MAP_PARSED")

    def test_go_status_marking_certified_drift_rejected(self) -> None:
        # Mark one gate certified in Go while the register says blocked/partial.
        self._edit("pkg/core/readiness/readiness.go",
                   '"HARD-002": "blocked"',
                   '"HARD-002": "certified"')
        self._assert_fails("GO_STATUS_MATCHES_REGISTER")

    def test_register_status_change_drift_rejected(self) -> None:
        # Change the register only: Go snapshot no longer agrees.
        p = self.root / "docs/acceptance/production-readiness-register.yaml"
        text = p.read_text(encoding="utf-8")
        marker = "  - id: HARD-007\n    title:"
        self.assertIn(marker, text)
        # Replace the first status after HARD-007.
        idx = text.index("  - id: HARD-007")
        status_idx = text.index("    status: blocked", idx)
        text = text[:status_idx] + "    status: certified" + text[status_idx + len("    status: blocked"):]
        p.write_text(text, encoding="utf-8")
        self._assert_fails("GO_STATUS_MATCHES_REGISTER")

    def test_missing_go_gate_rejected(self) -> None:
        self._edit("pkg/core/readiness/readiness.go",
                   '"HARD-011": "partial", "HARD-012": "partial",',
                   '"HARD-011": "partial",')
        self._assert_fails("GO_STATUS_MATCHES_REGISTER")

    def test_reason_code_rename_rejected(self) -> None:
        # Rename the constant referenced by the closed slice -> unresolved identifier.
        self._edit("pkg/core/readiness/readiness.go",
                   "ReasonScopeIncomplete, ReasonScopeUncoveredCell, ReasonGateBlocked,",
                   "ReasonScopeIncomplete, ReasonScopeUncoveredCell, ReasonGateBlockedRenamed,")
        self._assert_fails("REASON_CODE_VOCABULARY_CLOSED")

    def test_reason_code_slice_reduction_rejected(self) -> None:
        # Drop one code from the closed slice while keeping its constant.
        self._edit("pkg/core/readiness/readiness.go",
                   "ReasonEvidenceFunctional,\n}", "}")
        self._assert_fails("REASON_CODE_VOCABULARY_CLOSED")


if __name__ == "__main__":
    unittest.main()
