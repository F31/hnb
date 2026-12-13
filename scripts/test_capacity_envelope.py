"""Offline tests for the HARD-008 / 8.3 capacity-envelope publication gate.

The fixtures are synthetic. A passing test proves the gate rejects weak
evidence; it is not a capacity measurement or a published envelope.
"""
from __future__ import annotations

import copy
import json
import unittest

from capacity_benchmark import REPORT_SCHEMA, canonical_digest
from capacity_envelope import (
    EVIDENCE_SCHEMA,
    EXPECTED_DECLARED,
    envelope_template,
    evaluate,
    render,
    validate,
)


def phase(name: str, *, requests: int = 1000, throughput: float, p95: float, p99: float) -> dict:
    return {
        "phase": name,
        "status": "measured",
        "requests": requests,
        "successes": requests,
        "errors": 0,
        "errorRate": 0.0,
        "throughputRps": throughput,
        "wallSeconds": round(requests / throughput, 3),
        "latencyMs": {"p50": p95 / 2, "p95": p95, "p99": p99, "max": p99 * 1.2, "method": "nearest-rank"},
        "statusCounts": {"200": requests},
        "traceIdsCaptured": requests,
    }


def make_inputs() -> tuple[dict, dict]:
    report = {
        "schemaVersion": REPORT_SCHEMA,
        "status": "measured",
        "grade": "PRODUCTION_EVIDENCE",
        "environment": {
            "level": "production",
            "functionalTest": False,
            "productionAuthorized": True,
            "approvedSlo": True,
        },
        "declared": dict(EXPECTED_DECLARED),
        "submit": phase("submit", throughput=240.0, p95=120.0, p99=240.0),
        "listOperations": phase("listOperations", throughput=900.0, p95=80.0, p99=150.0),
        "instrumentation": {
            "pg": {"status": "ok", "rows": [["pending", "3"]]},
            "prometheus": {
                "status": "ok",
                "signals": {
                    "outboxBacklog": {"status": "ok", "value": "3"},
                    "natsBacklog": {"status": "ok", "value": "7"},
                    "providerLatencyP95Ms": {"status": "ok", "value": "4300"},
                },
            },
            "nats": {"status": "ok"},
        },
    }
    evidence = {
        "schemaVersion": EVIDENCE_SCHEMA,
        "reportDigest": canonical_digest(report),
        "releaseFacts": {
            "releaseLockDigest": "lock-1",
            "chartDigest": "chart-1",
            "cliDigest": "cli-1",
            "imageDigests": {"apiserver": "sha256:aaa"},
            "migrationChecksums": ["sha256:bbb"],
            "profile": "production",
            "os": "Ubuntu 24.04 amd64",
            "kubernetes": "v1.32",
            "cni": "cilium",
            "csi": "topolvm",
            "nodeCount": 3,
            "cpuPerNodeMillicores": 2000,
        },
        "run": {
            "tenantId": "tenant-a",
            "operator": "operator-1",
            "approvedBy": "approver-1",
            "approvedAt": "2026-12-12T18:00:00+00:00",
            "startedAt": "2026-12-12T17:00:00+00:00",
            "finishedAt": "2026-12-12T18:00:00+00:00",
        },
    }
    return report, evidence


class CapacityEnvelopeTests(unittest.TestCase):
    def test_valid_report_publishes_without_extrapolation(self):
        report, evidence = make_inputs()
        self.assertEqual(validate(report, evidence), [])
        envelope = evaluate(report, evidence)
        self.assertEqual(envelope["status"], "published")
        self.assertEqual(envelope["scope"]["targets"], 1000)
        self.assertEqual(envelope["scope"]["operations"], 10000)
        self.assertEqual(envelope["scope"]["concurrency"], 100)
        self.assertEqual(envelope["supported"]["submit"]["throughputRps"], 240.0)
        self.assertEqual(envelope["extrapolation"], "none")
        self.assertEqual(envelope["failures"], [])

    def test_template_is_not_published(self):
        template = envelope_template()
        self.assertIsNone(template["supported"])
        self.assertIn("NOT PUBLISHED", render(template))

    def test_digest_mismatch_and_non_production_grade_are_invalid(self):
        report, evidence = make_inputs()
        evidence["reportDigest"] = "0" * 64
        result = evaluate(report, evidence)
        self.assertEqual(result["status"], "invalid")
        self.assertTrue(any("reportDigest does not match" in e for e in result["errors"]))
        self.assertIsNone(result["supported"])

        report, evidence = make_inputs()
        report["grade"] = "MEASURED"
        evidence["reportDigest"] = canonical_digest(report)
        self.assertTrue(any("PRODUCTION_EVIDENCE" in e for e in validate(report, evidence)))
        report, evidence = make_inputs()
        report["status"] = "not_run"
        evidence["reportDigest"] = canonical_digest(report)
        self.assertTrue(any("not measured" in e for e in validate(report, evidence)))

    def test_scope_must_match_the_declared_benchmark(self):
        report, evidence = make_inputs()
        report["declared"]["operations"] = 9999
        evidence["reportDigest"] = canonical_digest(report)
        self.assertTrue(any("10000 operations" in e for e in validate(report, evidence)))

    def test_missing_instrumentation_is_invalid(self):
        changes = [
            ("pg", lambda r: r["instrumentation"].__setitem__("pg", {"status": "not_configured"})),
            ("nats", lambda r: r["instrumentation"].__setitem__("nats", {"status": "query_error"})),
            ("signal", lambda r: r["instrumentation"]["prometheus"]["signals"].__setitem__(
                "outboxBacklog", {"status": "no_data", "value": None})),
        ]
        for label, mutate in changes:
            with self.subTest(case=label):
                report, evidence = make_inputs()
                mutate(report)
                evidence["reportDigest"] = ""
                evidence["reportDigest"] = canonical_digest(report)
                errors = validate(report, evidence)
                self.assertTrue(any("instrumentation" in e or "signal" in e or "NATS" in e for e in errors), errors)

    def test_unknown_latency_is_invalid(self):
        report, evidence = make_inputs()
        report["submit"]["latencyMs"]["p95"] = None
        evidence["reportDigest"] = canonical_digest(report)
        self.assertTrue(any("submit.latencyMs.p95" in e for e in validate(report, evidence)))

    def test_budget_failure_is_measured_but_not_supported(self):
        report, evidence = make_inputs()
        report["submit"]["latencyMs"]["p95"] = 600.0
        evidence["reportDigest"] = canonical_digest(report)
        result = evaluate(report, evidence)
        self.assertEqual(result["status"], "not_supported")
        self.assertIn("submit.p95Ms", result["failures"])
        self.assertIn("MEASURED BUT NOT SUPPORTED", render(result))
        self.assertNotIn("- Status: `published`", render(result))

    def test_release_facts_and_approval_are_required(self):
        report, evidence = make_inputs()
        evidence["releaseFacts"]["cliDigest"] = ""
        evidence["releaseFacts"]["imageDigests"] = {}
        evidence["run"]["approvedBy"] = ""
        errors = validate(report, evidence)
        self.assertTrue(any("cliDigest" in e for e in errors))
        self.assertTrue(any("imageDigests" in e for e in errors))
        self.assertTrue(any("approvedBy" in e for e in errors))

    def test_published_render_includes_scope_and_signal_values(self):
        report, evidence = make_inputs()
        text = render(evaluate(report, evidence))
        self.assertIn("1000 targets / 10000 operations / 100 concurrent submissions", text)
        self.assertIn("\"outboxBacklog\": \"3\"", text)
        self.assertIn("Extrapolation: none", text)
        self.assertEqual(json.loads(json.dumps(evaluate(report, evidence)))["status"], "published")

    def test_deep_copy_fixture_does_not_leak_between_tests(self):
        first, _ = make_inputs()
        second = copy.deepcopy(first)
        second["submit"]["throughputRps"] = 1.0
        self.assertEqual(first["submit"]["throughputRps"], 240.0)


if __name__ == "__main__":
    unittest.main()
