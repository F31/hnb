#!/usr/bin/env python3
"""Negative-control tests for validate_temporal_evaluation.py (HARD-008 / 8.6).

Every test clones the real files into a temp root, mutates ONE thing, and
asserts the gate fails the expected check. One positive test proves coherence.

Run: cd scripts && python3 -m unittest -v test_validate_temporal_evaluation
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_temporal_evaluation import evaluate

SOURCE = Path(__file__).resolve().parent.parent

CONTRACT = "docs/operations/temporal-cadence-evaluation.yaml"
DOC = "docs/operations/temporal-cadence-evaluation.md"
TASKS = "openspec/changes/production-platform-hardening/tasks.md"
REGISTER = "docs/acceptance/production-readiness-register.yaml"

FILES = [
    CONTRACT,
    DOC,
    "docs/README.md",
    "docs/acceptance/capacity-envelope-template.md",
    "openspec/changes/production-platform-hardening/design.md",
    TASKS,
    REGISTER,
    "deploy/monitoring/hnb-slos.yaml",
    "scripts/capacity_benchmark.py",
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


class TemporalEvaluationGateTests(unittest.TestCase):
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
        self.assertEqual(result["checkCount"], 8)

    # ---- decision / adoption boundary ------------------------------------
    def test_decision_adoption_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "outcome: do-not-adopt", "outcome: adopt-temporal")
        self._assert_fails("TEMPORAL_DECISION_NOT_TRIGGERED")

    def test_decision_engine_replacement_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "operationEngineReplaced: false", "operationEngineReplaced: true")
        self._assert_fails("TEMPORAL_DECISION_NOT_TRIGGERED")

    def test_decision_trigger_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "  triggered: false\n  triggerReason:", "  triggered: true\n  triggerReason:")
        self._assert_fails("TEMPORAL_DECISION_NOT_TRIGGERED")

    def test_decision_dependency_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "temporalCadenceDependencyAdded: false", "temporalCadenceDependencyAdded: true")
        self._assert_fails("TEMPORAL_DECISION_NOT_TRIGGERED")

    def test_status_promotion_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "status: decision-recorded-not-triggered", "status: evaluation-completed")
        self._assert_fails("TEMPORAL_CONTRACT_SCHEMA")

    # ---- baseline / production -------------------------------------------
    def test_baseline_envelope_published_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "  envelopePublished: false", "  envelopePublished: true")
        self._assert_fails("TEMPORAL_BASELINE_AND_PRODUCTION_BOUNDARY")

    def test_production_live_temporal_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "liveTemporalTested: false", "liveTemporalTested: true")
        self._assert_fails("TEMPORAL_BASELINE_AND_PRODUCTION_BOUNDARY")

    def test_production_authorization_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "  authorized: false", "  authorized: true")
        self._assert_fails("TEMPORAL_BASELINE_AND_PRODUCTION_BOUNDARY")

    # ---- thresholds / evidence -------------------------------------------
    def test_threshold_budget_drift_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "submitP95MsBudget: 500", "submitP95MsBudget: 2000")
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_threshold_step_budget_drift_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "operationStepP95SecondsBudget: 30", "operationStepP95SecondsBudget: 120")
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_threshold_backlog_window_drift_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "backlogRecoveryWindowSeconds: [300, 600]", "backlogRecoveryWindowSeconds: [60, 3600]")
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_compensation_measured_claim_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "reviewStatus: not-reviewed", "reviewStatus: reviewed")
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_source_budget_weakening_detected(self) -> None:
        self._fresh()
        self._edit("scripts/capacity_benchmark.py", '"p95MsLessThan": 500', '"p95MsLessThan": 5000',
                   all_occurrences=True)
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_slo_threshold_removal_detected(self) -> None:
        self._fresh()
        self._edit("deploy/monitoring/hnb-slos.yaml", "thresholdSeconds: 30", "thresholdSeconds: 300",
                   all_occurrences=True)
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_lab_evidence_accepted_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "evidenceGradesAccepted:\n    - PRODUCTION_EVIDENCE",
                   "evidenceGradesAccepted:\n    - PRODUCTION_EVIDENCE\n    - lab")
        self._assert_fails("TEMPORAL_THRESHOLD_BUDGET_PARITY")

    def test_rejected_evidence_removal_rejected(self) -> None:
        self._fresh()
        self._edit(CONTRACT, "    - NOT_RUN\n", "")
        self._assert_fails("TEMPORAL_EVIDENCE_GRADING_CLOSED")

    # ---- docs / envelope / register --------------------------------------
    def test_doc_decision_marker_removed_rejected(self) -> None:
        self._fresh()
        self._edit(DOC, "decision-recorded-not-triggered", "evaluation-finished")
        self._assert_fails("TEMPORAL_DOC_AND_DESIGN_BOUND")

    def test_design_link_removed_rejected(self) -> None:
        self._fresh()
        self._edit("openspec/changes/production-platform-hardening/design.md",
                   "docs/operations/temporal-cadence-evaluation.yaml", "docs/operations/removed.yaml")
        self._assert_fails("TEMPORAL_DOC_AND_DESIGN_BOUND")

    def test_doc_index_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/README.md", "operations/temporal-cadence-evaluation.md", "operations/removed.md")
        self._assert_fails("TEMPORAL_DOC_AND_DESIGN_BOUND")

    def test_envelope_publication_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/acceptance/capacity-envelope-template.md",
                   "Status: NOT PUBLISHED", "Status: PUBLISHED")
        self._assert_fails("TEMPORAL_ENVELOPE_STILL_UNPUBLISHED")

    def test_task_promotion_rejected(self) -> None:
        self._fresh()
        self._edit(TASKS, "- [ ] 8.6 (HARD-008)", "- [x] 8.6 (HARD-008)")
        self._assert_fails("TEMPORAL_TASK_AND_REGISTER_BOUNDARY")

    def test_register_blocker_removal_rejected(self) -> None:
        self._fresh()
        self._edit(REGISTER, "8.6 Temporal/Cadence evaluation is a decision record only",
                   "8.6 Temporal/Cadence evaluation completed")
        self._assert_fails("TEMPORAL_TASK_AND_REGISTER_BOUNDARY")


if __name__ == "__main__":
    unittest.main()
