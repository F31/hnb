"""Static, offline tests for the 60s drill / 72h soak evidence gate.

No cluster, broker, Prometheus, PostgreSQL or Alertmanager is contacted. Every
fixture is an in-memory evidence claim; a passing test proves the gate rejects
or accepts the claim consistently, not that a real drill happened.
"""
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

from drill_evidence import (
    grade,
    load_yaml,
    parse_time,
    render_report,
    repo_root,
    validate_bundle,
    validate_profile,
)

HERE = Path(__file__).resolve().parent
ROOT = repo_root(HERE)
PROFILE = load_yaml(HERE / "hnb-drill-profile.yaml")
BASE = datetime(2026, 12, 1, 0, 0, tzinfo=timezone.utc)
CHANNELS = ["webhook", "sms"]


def make_cycle(index: int, *, seconds: int = 12, trace: str | None = None,
               channels: list[str] | None = None, state: str = "delivered") -> dict:
    fired = BASE + timedelta(hours=6 * (index - 1))
    scheduled = fired + timedelta(seconds=1)
    delivered = scheduled + timedelta(seconds=seconds)
    chosen = CHANNELS if channels is None else channels
    return {
        "index": index,
        "traceId": trace or f"{index:032x}",
        "eventId": f"event-{index}",
        "jobId": f"job-{index}",
        "idempotencyKey": f"notification-drill-{index}",
        "recoveryEventId": f"recovery-{index}",
        "firedAt": fired.isoformat(),
        "resolvedAt": (fired + timedelta(seconds=60)).isoformat(),
        "deliveries": [
            {
                "channel": channel,
                "scheduledAt": scheduled.isoformat(),
                "deliveredAt": delivered.isoformat(),
                "state": state,
            }
            for channel in chosen
        ],
        "artifacts": {
            "logs": [f"evidence/{index}/api.log"],
            "metrics": [f"evidence/{index}/slo.json"],
            "audit": [f"evidence/{index}/audit.jsonl"],
        },
    }


def make_bundle(*, status: str = "completed", cycles: list[dict] | None = None,
                level: str = "production", production_authorized: bool = True,
                functional_test: bool = False, approved_slo: bool = True) -> dict:
    return {
        "schemaVersion": "hnb.drill-evidence/v1",
        "status": status,
        "environment": {
            "level": level,
            "productionAuthorized": production_authorized,
            "functionalTest": functional_test,
            "approvedSlo": approved_slo,
            "configuredChannels": CHANNELS,
        },
        "startedAt": BASE.isoformat(),
        "finishedAt": (BASE + timedelta(hours=72)).isoformat(),
        "cycles": [make_cycle(i) for i in range(1, 13)] if cycles is None else cycles,
    }


class DrillEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.assertEqual(validate_profile(PROFILE, ROOT), [])

    def test_profile_fixture_is_valid(self):
        self.assertEqual(PROFILE["criticalAlert60s"]["timeline"]["deliveryDeadlineSeconds"], 60)
        self.assertEqual(PROFILE["soak72h"]["requiredCycles"], 12)
        self.assertEqual(PROFILE["status"], "proposed")

    def test_completed_production_bundle_is_production_grade(self):
        bundle = make_bundle()
        self.assertEqual(validate_bundle(bundle, PROFILE, ROOT), [])
        self.assertEqual(grade(bundle, PROFILE, ROOT), "PRODUCTION")

    def test_not_run_bundle_has_no_cycles_and_never_passes(self):
        bundle = make_bundle(status="not_run", cycles=[])
        bundle.pop("startedAt")
        bundle.pop("finishedAt")
        self.assertEqual(grade(bundle, PROFILE, ROOT), "NOT_RUN")
        report = render_report(bundle, "NOT_RUN")
        self.assertIn("NOT RUN", report)
        self.assertNotIn("PASS", report)

    def test_not_run_with_cycles_is_rejected(self):
        bundle = make_bundle(status="not_run")
        self.assertIn("not_run evidence must not contain cycles", validate_bundle(bundle, PROFILE))

    def test_delivery_slower_than_60_seconds_is_rejected(self):
        bundle = make_bundle(cycles=[make_cycle(1, seconds=61)] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("> 60s" in e for e in validate_bundle(bundle, PROFILE)))

    def test_delivery_before_schedule_is_rejected(self):
        bundle = make_bundle(cycles=[make_cycle(1, seconds=-2)] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("precedes scheduledAt" in e for e in validate_bundle(bundle, PROFILE)))

    def test_missing_and_duplicate_channels_are_rejected(self):
        missing = make_bundle(cycles=[make_cycle(1, channels=["webhook"])] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("no receipt for channels" in e for e in validate_bundle(missing, PROFILE)))
        dup = make_cycle(1)
        dup["deliveries"].append(dict(dup["deliveries"][0]))
        bundle = make_bundle(cycles=[dup] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("duplicates a receipt" in e for e in validate_bundle(bundle, PROFILE)))

    def test_unknown_delivery_state_is_rejected(self):
        bundle = make_bundle(cycles=[make_cycle(1, state="unknown")] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("Unknown is not a pass" in e for e in validate_bundle(bundle, PROFILE)))

    def test_reused_ids_are_rejected(self):
        broken = make_cycle(2)
        broken["jobId"] = make_cycle(1)["jobId"]
        bundle = make_bundle(cycles=[make_cycle(1), broken] + [make_cycle(i) for i in range(3, 13)])
        self.assertTrue(any("jobId is reused" in e for e in validate_bundle(bundle, PROFILE)))

    def test_malformed_trace_id_is_rejected(self):
        bundle = make_bundle(cycles=[make_cycle(1, trace="not-a-trace")] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("32-hex trace ID" in e for e in validate_bundle(bundle, PROFILE)))

    def test_recovery_event_must_differ_from_firing_event(self):
        cycle = make_cycle(1)
        cycle["recoveryEventId"] = cycle["eventId"]
        bundle = make_bundle(cycles=[cycle] + [make_cycle(i) for i in range(2, 13)])
        self.assertTrue(any("recoveryEventId must differ" in e for e in validate_bundle(bundle, PROFILE)))

    def test_functional_environment_cannot_claim_production(self):
        bundle = make_bundle(level="functional", production_authorized=False, functional_test=True)
        self.assertEqual(grade(bundle, PROFILE, ROOT), "INVALID")
        self.assertTrue(any("cannot be graded production" in e for e in validate_bundle(bundle, PROFILE)))

    def test_unapproved_slo_cannot_close_drill(self):
        bundle = make_bundle(approved_slo=False)
        self.assertTrue(any("G0.5-approved SLO" in e for e in validate_bundle(bundle, PROFILE)))

    def test_soak_requires_all_cycles_and_full_window(self):
        bundle = make_bundle(cycles=[make_cycle(i) for i in range(1, 12)])
        self.assertTrue(any("11 cycles" in e for e in validate_bundle(bundle, PROFILE)))
        short = make_bundle()
        short["finishedAt"] = (BASE + timedelta(hours=71)).isoformat()
        self.assertTrue(any("less than 72 hours" in e for e in validate_bundle(short, PROFILE)))

    def test_profile_cannot_be_faked_to_approved(self):
        fake = dict(PROFILE)
        fake["status"] = "approved"
        self.assertTrue(any("G0.5 is not approved" in e for e in validate_profile(fake)))
        fake = dict(PROFILE)
        fake["approval"] = dict(PROFILE["approval"], state="approved")
        self.assertTrue(any("reflected in profile status" in e for e in validate_profile(fake)))

    def test_soak_arithmetic_negative_control(self):
        fake = dict(PROFILE)
        fake["soak72h"] = dict(PROFILE["soak72h"], intervalHours=8)
        self.assertTrue(any("do not cover" in e for e in validate_profile(fake)))

    def test_artifact_verification_checks_trace_in_logs_and_audit(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for kind, content in (("logs", "trace 0123\n"), ("metrics", "{\"ratio\": 1}"), ("audit", "{}")):
                path = root / f"{kind}.txt"
                path.write_text(content, encoding="utf-8")
            cycles = []
            for index in range(1, 13):
                cycle = make_cycle(index, trace="0" * 32)
                cycle["artifacts"] = {kind: [str(root / f"{kind}.txt")] for kind in ("logs", "metrics", "audit")}
                cycles.append(cycle)
            bundle = make_bundle(cycles=cycles)
            errors = validate_bundle(bundle, PROFILE, verify_artifacts=True)
            self.assertTrue(any("does not contain trace" in e for e in errors))
            (root / "logs.txt").write_text("trace " + "0" * 32, encoding="utf-8")
            (root / "audit.txt").write_text("trace " + "0" * 32, encoding="utf-8")
            self.assertEqual(validate_bundle(bundle, PROFILE, verify_artifacts=True), [])

    def test_completed_report_carries_trace_and_delivery_time(self):
        report = render_report(make_bundle(), "PRODUCTION")
        rows = [line for line in report.splitlines() if line.startswith("| 12 |")]
        self.assertEqual(len(rows), 1)
        self.assertIn("0" * 31 + "c", rows[0])
        self.assertIn("| 12 |", rows[0])
        self.assertEqual(parse_time(BASE.isoformat()), BASE)


if __name__ == "__main__":
    unittest.main()
