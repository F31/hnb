#!/usr/bin/env python3
"""Negative-control tests for validate_supply_chain_gate.py (HARD-004 / 4.6).

Every test clones the real files into a temp root, mutates ONE thing, and
asserts the gate fails the expected check. One positive test proves coherence.

Run: cd scripts && python3 -m unittest -v test_validate_supply_chain_gate
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_supply_chain_gate import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "docs/security/supply-chain-gate.yaml",
    "docs/security/supply-chain-gate.md",
    "docs/README.md",
    "docs/acceptance/production-readiness-register.yaml",
    "openspec/changes/production-platform-hardening/tasks.md",
    "pkg/supplychain/contract.go",
    "pkg/supplychain/verify.go",
    "pkg/supplychain/supplychain_test.go",
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


class SupplyChainGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _fresh(self) -> None:
        for child in list(self.root.iterdir()):
            shutil.rmtree(child) if child.is_dir() else child.unlink()
        clone_tree(self.root)

    def _edit(self, rel: str, old: str, new: str, *, all_occurrences: bool = False) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        p.write_text(text.replace(old, new) if all_occurrences
                     else text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"],
                      f"expected {code}, got {result['failures']}")

    def test_coherent_tree_passes(self) -> None:
        self._fresh()
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 10)

    # ---- contract / non-production boundary ------------------------------
    def test_contract_live_cosign_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.yaml",
                   "liveCosign: false", "liveCosign: true")
        self._assert_fails("SUPPLY_CHAIN_CONTRACT_SCHEMA")

    def test_contract_status_promotion_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.yaml",
                   "status: offline-verifier-not-integrated",
                   "status: production-enforced")
        self._assert_fails("SUPPLY_CHAIN_CONTRACT_SCHEMA")

    def test_contract_production_authorization_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.yaml",
                   "authorized: false", "authorized: true")
        self._assert_fails("SUPPLY_CHAIN_CONTRACT_SCHEMA")

    def test_contract_trivy_threshold_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.yaml",
                   "blockedSeverities:\n    - CRITICAL\n    - HIGH",
                   "blockedSeverities:\n    - CRITICAL")
        self._assert_fails("SUPPLY_CHAIN_CONTRACT_SCHEMA")

    def test_contract_binding_path_drift_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.yaml",
                   "goVerifier: pkg/supplychain/verify.go",
                   "goVerifier: pkg/supplychain/verify2.go")
        self._assert_fails("SUPPLY_CHAIN_DOC_AND_BINDINGS")

    # ---- Go guards -------------------------------------------------------
    def test_go_reason_code_drift_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/contract.go",
                   'ReasonGatePassed = "GATE_PASSED"',
                   'ReasonGatePassed = "GATE_OK"')
        self._assert_fails("SUPPLY_CHAIN_GO_CONTRACT_BOUND")

    def test_signature_curve_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   "pub.Curve != elliptic.P256()",
                   "pub.Curve == nil")
        self._assert_fails("SUPPLY_CHAIN_SIGNATURE_GUARDS")

    def test_signature_digest_binding_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   "payload.Critical.Image.DockerManifestDigest != image.Digest",
                   "false")
        self._assert_fails("SUPPLY_CHAIN_SIGNATURE_GUARDS")

    def test_sbom_digest_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   "ev.SHA256 != actual", "false")
        self._assert_fails("SUPPLY_CHAIN_SBOM_GUARDS")

    def test_trivy_results_array_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   "parsed.Results == nil", "false")
        self._assert_fails("SUPPLY_CHAIN_TRIVY_GUARDS")

    def test_trivy_critical_high_policy_floor_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   'if !set["CRITICAL"] || !set["HIGH"]',
                   "if false")
        self._assert_fails("SUPPLY_CHAIN_TRIVY_GUARDS")

    def test_network_or_process_import_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/verify.go",
                   "import (", 'import (\n\t"os/exec"')
        self._assert_fails("SUPPLY_CHAIN_OFFLINE_GUARDS")

    def test_named_go_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/supplychain/supplychain_test.go",
                   "TestEvaluateGatePassesCompleteEvidence",
                   "TestRemovedAggregateGate")
        self._assert_fails("SUPPLY_CHAIN_GO_TESTS_BOUND")

    # ---- docs / task / register -----------------------------------------
    def test_doc_index_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/README.md",
                   "security/supply-chain-gate.md",
                   "security/supply-chain-gate-removed.md")
        self._assert_fails("SUPPLY_CHAIN_DOC_AND_BINDINGS")

    def test_doc_section_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/supply-chain-gate.md",
                   "## 4. Trivy 漏洞门禁", "## 4. 已删除")
        self._assert_fails("SUPPLY_CHAIN_DOC_AND_BINDINGS")

    def test_task_promotion_rejected(self) -> None:
        self._fresh()
        self._edit("openspec/changes/production-platform-hardening/tasks.md",
                   "- [ ] 4.6 (HARD-004)", "- [x] 4.6 (HARD-004)")
        self._assert_fails("SUPPLY_CHAIN_TASK_AND_REGISTER_BOUNDARY")

    def test_register_blocker_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/acceptance/production-readiness-register.yaml",
                   "4.6 supply-chain gate is an offline",
                   "4.6 supply-chain gate is enforced")
        self._assert_fails("SUPPLY_CHAIN_TASK_AND_REGISTER_BOUNDARY")


if __name__ == "__main__":
    unittest.main()
