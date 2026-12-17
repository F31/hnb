"""Static gate for the committed HARD-007 SLO definitions.

No Prometheus, PostgreSQL or cluster is contacted: source grounding is checked
against committed migrations/Go code, and budget arithmetic is exercised with
in-memory samples only.
"""
import copy
import unittest
from pathlib import Path

import yaml

from slo_definitions import (
    REQUIRED_IDS,
    error_budget_minutes,
    evaluate_ratio,
    repo_root,
    validate_document,
    window_seconds,
)

HERE = Path(__file__).resolve().parent
ROOT = repo_root()


def load():
    return yaml.safe_load((HERE / "hnb-slos.yaml").read_text(encoding="utf-8"))


def find(doc, slo_id):
    for slo in doc["slos"]:
        if slo["id"] == slo_id:
            return slo
    raise AssertionError(f"SLO not found: {slo_id}")


class SLODefinitionTests(unittest.TestCase):
    def test_definitions_are_valid_and_grounded(self):
        errors = validate_document(load(), ROOT)
        self.assertEqual(errors, [], "\n".join(errors))

    def test_all_required_slos_are_present(self):
        doc = load()
        self.assertEqual({s["id"] for s in doc["slos"]}, REQUIRED_IDS)
        self.assertEqual(doc["status"], "proposed")
        self.assertEqual(doc["approval"]["gate"], "G0.5")
        self.assertEqual(doc["approval"]["state"], "blocked")

    def test_error_budget_arithmetic(self):
        doc = load()
        expected = {
            "api-availability": 43.2,
            "operation-success": 432.0,
            "provider-latency": 2160.0,
            "alert-delivery": 2160.0,
        }
        for slo_id, minutes in expected.items():
            with self.subTest(slo_id=slo_id):
                self.assertAlmostEqual(error_budget_minutes(find(doc, slo_id)), minutes)
        # Event/RTO gates have a pass/fail budget, not a time allowance.
        self.assertEqual(error_budget_minutes(find(doc, "restore-rto")), 0.0)
        self.assertEqual(window_seconds("30d"), 30 * 86400)

    def test_ratio_evaluator_keeps_unknown_distinct_from_healthy(self):
        slo = find(load(), "api-availability")
        self.assertEqual(evaluate_ratio(slo, 0, 0)["status"], "unknown")
        self.assertIsNone(evaluate_ratio(slo, 0, 0)["budgetBurn"])
        exhausted = evaluate_ratio(slo, 999, 1000)
        self.assertAlmostEqual(exhausted["ratio"], 0.999)
        self.assertAlmostEqual(exhausted["budgetBurn"], 1.0)
        self.assertEqual(exhausted["status"], "ok")
        twice = evaluate_ratio(slo, 998, 1000)
        self.assertAlmostEqual(twice["budgetBurn"], 2.0)
        self.assertEqual(twice["status"], "breached")

    def test_burn_rate_windows_stay_within_budget(self):
        for slo in load()["slos"]:
            if slo["sli"]["type"] != "ratio":
                continue
            with self.subTest(slo=slo["id"]):
                burn = slo["burnRate"]
                window = window_seconds(slo["sli"]["window"])
                for part in (burn["short"], burn["long"]):
                    consumed = part["multiplier"] * window_seconds(part["window"]) / window
                    self.assertLessEqual(consumed, burn["maxBudgetFraction"] + 1e-9)
                self.assertLess(window_seconds(burn["short"]["window"]),
                                window_seconds(burn["long"]["window"]))

    def test_blocked_slos_carry_explicit_gap(self):
        doc = load()
        for slo in doc["slos"]:
            if slo["evidence"]["readiness"] != "available":
                with self.subTest(slo=slo["id"]):
                    self.assertTrue(slo["evidence"]["gap"].strip())
        api = find(doc, "api-availability")["evidence"]
        provider = find(doc, "provider-latency")["evidence"]
        self.assertIn("probe_success", api["gap"] + " ".join(api["requiredSignals"]))
        self.assertIn("spanmetrics", provider["gap"])

    def test_provider_latency_producer_contract_pinned_not_promoted(self):
        # The producer contract exists offline (task 7.4 producer slice), but
        # readiness must stay blocked: no MeterProvider/Collector pipeline and
        # no real observation window exist. A future edit that claims the SLO
        # is available without a backend must fail this gate.
        provider = find(load(), "provider-latency")["evidence"]
        self.assertEqual(provider["readiness"], "blocked")
        self.assertIn("hnb.provider.step.duration", provider["gap"])
        self.assertIn("30s bucket", provider["gap"])
        metric_src = (ROOT / "pkg" / "observability" / "metric.go").read_text(encoding="utf-8")
        for needle in (
            'ProviderStepDurationName = "hnb.provider.step.duration"',
            'ProviderStepDurationUnit = "s"',
            "ProviderStepDurationBucketSeconds = 30.0",
        ):
            self.assertIn(needle, metric_src)
        driver_src = (ROOT / "cmd" / "operation-worker" / "internal" / "driver" / "http.go").read_text(encoding="utf-8")
        self.assertIn("RecordProviderStep(ctx", driver_src)

    def test_drill_evidence_is_committed_but_not_promoted_to_available(self):
        restore = find(load(), "restore-rto")
        self.assertEqual(restore["evidence"]["backend"], "drill")
        self.assertEqual(restore["evidence"]["readiness"], "drill-only")
        self.assertEqual(restore["evidence"]["measuredSeconds"], 33)
        self.assertTrue((ROOT / restore["evidence"]["artifact"]).is_file())

    def test_negative_control_missing_required_slo(self):
        doc = load()
        doc["slos"] = [s for s in doc["slos"] if s["id"] != "alert-delivery"]
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("missing required SLOs" in e for e in errors), errors)

    def test_negative_control_impossible_objective(self):
        doc = load()
        find(doc, "operation-success")["sli"]["objectivePercent"] = 100.1
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("objectivePercent out of range" in e for e in errors), errors)

    def test_negative_control_budget_disagrees_with_objective(self):
        doc = load()
        find(doc, "provider-latency")["errorBudget"]["allowedBadRatio"] = 0.01
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("allowedBadRatio disagrees" in e for e in errors), errors)

    def test_negative_control_unavailable_signal_marked_available(self):
        doc = load()
        api = find(doc, "api-availability")["evidence"]
        api["readiness"] = "available"
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("not emitted in this repository" in e for e in errors), errors)

    def test_negative_control_drifted_pg_column(self):
        doc = load()
        op = find(doc, "operation-success")["evidence"]
        op["requiredSignals"] = [
            "operations.bogus_column" if s == "operations.status" else s
            for s in op["requiredSignals"]
        ]
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("absent from migrations" in e for e in errors), errors)

    def test_negative_control_signal_absent_from_query(self):
        doc = load()
        op = find(doc, "operation-success")
        op["sli"]["query"] = "SELECT 1"
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("absent from SLI query" in e for e in errors), errors)

    def test_negative_control_event_slo_claims_burn_rate(self):
        doc = load()
        restore = find(doc, "restore-rto")
        restore["burnRate"] = copy.deepcopy(find(doc, "operation-success")["burnRate"])
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("must not claim a burn-rate policy" in e for e in errors), errors)

    def test_negative_control_unapproved_status_promotion(self):
        doc = load()
        doc["status"] = "approved"
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("approval.state=approved" in e for e in errors), errors)

    def test_negative_control_unknown_must_not_become_healthy(self):
        doc = load()
        doc["conventions"]["missingEvidence"] = "zero"
        errors = validate_document(doc, ROOT)
        self.assertTrue(any("missingEvidence must be unknown" in e for e in errors), errors)


if __name__ == "__main__":
    unittest.main()
