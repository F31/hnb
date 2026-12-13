import copy
import json
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

from backlog_recovery import (
    EVIDENCE_SCHEMA,
    PROFILE_SCHEMA,
    PROFILE,
    drain_seconds,
    grade,
    render_report,
    validate_bundle,
    validate_profile,
)

BASE = datetime(2026, 12, 12, 12, 0, tzinfo=timezone.utc)
TRACE = "0" * 32
OPERATION = "11111111-1111-4111-8111-111111111111"


def profile() -> dict:
    return copy.deepcopy(PROFILE)


def approved_profile(bound: int = 120) -> dict:
    result = profile()
    result["status"] = "approved"
    result["approval"]["g05Signed"] = True
    result["recoveryBound"]["drainSeconds"] = bound
    return result


def evidence() -> dict:
    return {
        "schemaVersion": EVIDENCE_SCHEMA,
        "status": "observed",
        "environment": {
            "level": "functional",
            "productionAuthorized": True,
            "functionalTest": True,
            "approvedSlo": False,
        },
        "scenario": {"outboxStoppedSeconds": 300, "natsConsumerStoppedSeconds": 300},
        "outbox": {"pendingBefore": 12, "publishedAfterDrain": 12, "pendingAfterDrain": 0},
        "nats": {"pendingBefore": 12, "pendingAfterDrain": 0},
        "recovery": {
            "drainStartedAt": BASE.isoformat(),
            "drainCompletedAt": (BASE + timedelta(seconds=42)).isoformat(),
            "duplicateDeliveries": 3,
            "jetstreamDedupedDuplicates": 2,
            "duplicateSideEffects": 0,
            "sideEffectsByOperation": {OPERATION: 1},
        },
        "traceIds": [TRACE],
        "artifacts": {
            "logs": ["logs.txt"],
            "metrics": ["metrics.txt"],
            "audit": ["audit.txt"],
        },
    }


class BacklogRecoveryProfileTests(unittest.TestCase):
    def test_profile_schema_is_stable(self):
        self.assertEqual(profile()["schemaVersion"], PROFILE_SCHEMA)
        self.assertEqual(validate_profile(profile()), [])
        self.assertIsNone(profile()["recoveryBound"]["drainSeconds"])

    def test_approved_profile_needs_bound_and_signature(self):
        unsigned = approved_profile()
        unsigned["approval"]["g05Signed"] = False
        self.assertTrue(any("g05Signed" in e for e in validate_profile(unsigned)))
        no_bound = approved_profile()
        no_bound["recoveryBound"]["drainSeconds"] = None
        self.assertTrue(any("drainSeconds" in e for e in validate_profile(no_bound)))

    def test_duplicate_side_effect_bound_cannot_be_relaxed(self):
        relaxed = profile()
        relaxed["recoveryBound"]["duplicateSideEffects"] = 1
        self.assertTrue(any("zero" in e for e in validate_profile(relaxed)))


class BacklogRecoveryEvidenceTests(unittest.TestCase):
    def test_observed_bundle_is_valid_but_unpublished(self):
        bundle = evidence()
        self.assertEqual(validate_bundle(bundle, profile()), [])
        self.assertEqual(drain_seconds(bundle), 42.0)
        result = grade(bundle, profile(), validate_bundle(bundle, profile()))
        self.assertEqual(result, "UNPUBLISHED")
        report = render_report(bundle, profile(), result)
        self.assertIn("42.0s", report)
        self.assertIn("NOT A PASS", report)

    def test_not_run_cannot_pass(self):
        bundle = evidence()
        bundle["status"] = "not_run"
        errors = validate_bundle(bundle, profile())
        self.assertEqual(errors, [])
        self.assertEqual(grade(bundle, profile(), errors), "NOT_RUN")
        self.assertIn("NOT A PASS", render_report(bundle, profile(), "NOT_RUN"))

    def test_invalid_schema_is_invalid(self):
        bundle = evidence()
        bundle["schemaVersion"] = "hnb.backlog-recovery-evidence/v0"
        errors = validate_bundle(bundle, profile())
        self.assertTrue(errors)
        self.assertEqual(grade(bundle, profile(), errors), "INVALID")

    def test_short_stop_window_is_rejected(self):
        bundle = evidence()
        bundle["scenario"]["outboxStoppedSeconds"] = 30
        self.assertTrue(any("shorter than" in e for e in validate_bundle(bundle, profile())))

    def test_stop_window_beyond_duplicate_window_is_rejected(self):
        bundle = evidence()
        bundle["scenario"]["natsConsumerStoppedSeconds"] = 700
        self.assertTrue(any("exceeds" in e for e in validate_bundle(bundle, profile())))

    def test_outbox_must_be_fully_published(self):
        bundle = evidence()
        bundle["outbox"]["publishedAfterDrain"] = 11
        self.assertTrue(any("published count" in e for e in validate_bundle(bundle, profile())))

    def test_nats_must_be_drained(self):
        bundle = evidence()
        bundle["nats"]["pendingAfterDrain"] = 1
        self.assertTrue(any("pendingAfterDrain must be zero" in e for e in validate_bundle(bundle, profile())))

    def test_duplicate_side_effects_are_rejected(self):
        bundle = evidence()
        bundle["recovery"]["duplicateSideEffects"] = 1
        self.assertTrue(any("exceeds" in e for e in validate_bundle(bundle, profile())))
        bundle["recovery"]["sideEffectsByOperation"] = {OPERATION: 2}
        self.assertTrue(any("want exactly 1" in e for e in validate_bundle(bundle, profile())))

    def test_duplicate_suppression_must_be_exercised(self):
        bundle = evidence()
        bundle["recovery"]["duplicateDeliveries"] = 0
        bundle["recovery"]["jetstreamDedupedDuplicates"] = 0
        self.assertTrue(any("no duplicate" in e for e in validate_bundle(bundle, profile())))

    def test_trace_ids_must_be_32_hex(self):
        bundle = evidence()
        bundle["traceIds"] = ["not-a-trace"]
        self.assertTrue(any("invalid trace id" in e for e in validate_bundle(bundle, profile())))

    def test_timestamps_must_be_ordered(self):
        bundle = evidence()
        bundle["recovery"]["drainCompletedAt"] = BASE.isoformat()
        self.assertTrue(any("must follow" in e for e in validate_bundle(bundle, profile())))

    def test_missing_artifact_is_rejected_when_verifying(self):
        bundle = evidence()
        missing = Path(tempfile.mkdtemp()) / "logs.txt"
        bundle["artifacts"]["logs"] = [str(missing)]
        errors = validate_bundle(bundle, profile(), verify_artifacts=True, root=Path(tempfile.mkdtemp()))
        self.assertTrue(any("unreadable" in e for e in errors))

    def test_production_grade_needs_artifact_verification(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            bundle = evidence()
            bundle["environment"] = {
                "level": "production",
                "productionAuthorized": True,
                "functionalTest": False,
                "approvedSlo": True,
            }
            for kind in ("logs", "metrics", "audit"):
                path = root / f"{kind}.txt"
                path.write_text(f"drain trace {TRACE}\n", encoding="utf-8")
                bundle["artifacts"][kind] = [str(path)]
            approved = approved_profile()
            errors = validate_bundle(bundle, approved, verify_artifacts=True, root=root)
            self.assertEqual(errors, [])
            self.assertEqual(grade(bundle, approved, errors, verify_artifacts=True, root=root), "PRODUCTION")
            self.assertEqual(grade(bundle, approved, errors, verify_artifacts=False, root=root), "UNPUBLISHED")
            report = render_report(bundle, approved, "PRODUCTION")
            self.assertIn("PASS:", report)

    def test_bound_exceeded_is_not_a_pass(self):
        bundle = evidence()
        bundle["environment"] = {
            "level": "production",
            "productionAuthorized": True,
            "functionalTest": False,
            "approvedSlo": True,
        }
        tight = approved_profile(bound=10)
        errors = validate_bundle(bundle, tight)
        self.assertEqual(errors, [])
        self.assertEqual(grade(bundle, tight, errors), "BOUND_EXCEEDED")

    def test_cli_json_contract_round_trip(self):
        bundle = evidence()
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "evidence.json"
            path.write_text(json.dumps(bundle), encoding="utf-8")
            self.assertEqual(json.loads(path.read_text(encoding="utf-8"))["status"], "observed")


if __name__ == "__main__":
    unittest.main()
