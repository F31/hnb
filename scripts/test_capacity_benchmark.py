"""Offline tests for the HARD-008 benchmark harness and its instrumentation.

Everything here is deterministic and in-memory: no real API, PostgreSQL, NATS,
Prometheus or cluster is contacted. A passing test proves the harness records
what it was given; it is not capacity evidence.
"""
from __future__ import annotations

import argparse
import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from capacity_benchmark import (
    BUDGETS,
    REPORT_SCHEMA,
    WORKLOAD_SCHEMA,
    build_report,
    canonical_digest,
    collect_nats,
    collect_pg,
    collect_prometheus,
    evaluate_budget,
    generate_workload,
    grade_report,
    percentile,
    render_markdown,
    render_payload,
    run_list_probe,
    run_submissions,
    summarize,
    validate_template,
    validate_workload,
)

TEMPLATE = json.dumps({
    "tenantId": "{{tenant_id}}",
    "targetId": "{{target_id}}",
    "operationId": "{{operation_id}}",
    "kind": "ImportRuntimeTarget",
})


def small_workload(operations: int = 6, concurrency: int = 2) -> dict:
    workload = generate_workload(targets=3, operations=operations, concurrency=concurrency)
    workload["declared"]["concurrency"] = concurrency
    return workload


def fake_request(url: str, method: str, body: str | None, headers: dict[str, str]) -> dict:
    return {
        "status": 200,
        "headers": {"x-trace-id": "abc123"},
        "latencyMs": 5.0,
        "body": "",
        "error": "",
        "url": url,
        "method": method,
        "bodySent": body,
        "headersSent": headers,
    }


class CapacityBenchmarkTests(unittest.TestCase):
    def test_workload_is_deterministic_and_scoped(self):
        first = generate_workload(targets=10, operations=100, concurrency=10, tenant_id="tenant-a")
        second = generate_workload(targets=10, operations=100, concurrency=10, tenant_id="tenant-a")
        self.assertEqual(canonical_digest(first), canonical_digest(second))
        self.assertEqual(validate_workload(first), [])
        self.assertEqual(len(first["targets"]), 10)
        self.assertEqual(len(first["operations"]), 100)
        self.assertEqual(len({row["targetId"] for row in first["operations"]}), 10)
        self.assertEqual({row["tenantId"] for row in first["operations"]}, {"tenant-a"})

    def test_workload_negative_controls(self):
        base = generate_workload(targets=10, operations=100)
        broken = json.loads(json.dumps(base))
        broken["declared"]["operations"] = 99
        self.assertTrue(any("do not match" in e for e in validate_workload(broken)))
        broken = json.loads(json.dumps(base))
        broken["operations"][0]["targetId"] = "missing-target"
        self.assertTrue(any("unknown target" in e for e in validate_workload(broken)))
        broken = json.loads(json.dumps(base))
        broken["declared"]["concurrency"] = 101
        self.assertTrue(any("ceiling" in e for e in validate_workload(broken)))
        broken = json.loads(json.dumps(base))
        broken["operations"][1]["id"] = broken["operations"][0]["id"]
        self.assertTrue(any("not unique" in e for e in validate_workload(broken)))

    def test_template_renders_all_placeholders_and_rejects_bad_templates(self):
        self.assertEqual(validate_template(TEMPLATE), [])
        rendered = render_payload(TEMPLATE, "tenant-a", "target-1", "op-1")
        self.assertEqual(json.loads(rendered), {
            "tenantId": "tenant-a", "targetId": "target-1",
            "operationId": "op-1", "kind": "ImportRuntimeTarget",
        })
        self.assertTrue(any("missing placeholders" in e for e in validate_template('{"a":"{{tenant_id}}"}'))) 
        self.assertTrue(any("not valid JSON" in e for e in validate_template('{"a": "{{target_id}}",}')))
        self.assertTrue(any("JSON object" in e for e in validate_template('"{{target_id}}"'))) 

    def test_percentile_is_nearest_rank_and_empty_is_none(self):
        self.assertEqual(percentile([], 0.95), None)
        self.assertEqual(percentile([5, 1, 3, 2, 4], 0.50), 3)
        self.assertEqual(percentile([5, 1, 3, 2, 4], 0.95), 5)

    def test_summarize_records_errors_throughput_and_traces(self):
        results = [
            {"status": 200, "latencyMs": 10.0, "headers": {"x-trace-id": "t1"}},
            {"status": 503, "latencyMs": 20.0, "headers": {}},
            {"status": None, "latencyMs": 30.0, "headers": {}, "error": "timeout"},
        ]
        summary = summarize(results, 2.0, "submit")
        self.assertEqual(summary["requests"], 3)
        self.assertEqual(summary["successes"], 1)
        self.assertEqual(summary["errors"], 2)
        self.assertEqual(summary["errorRate"], round(2 / 3, 6))
        self.assertEqual(summary["throughputRps"], 1.5)
        self.assertEqual(summary["latencyMs"]["p95"], 30.0)
        self.assertEqual(summary["traceIdsCaptured"], 1)
        self.assertEqual(summary["statusCounts"]["503"], 1)

    def test_submissions_use_explicit_url_and_render_each_operation(self):
        workload = small_workload()
        sent: list[dict] = []

        def request(url, method, body, headers):
            result = fake_request(url, method, body, headers)
            sent.append(result)
            return result

        summary = run_submissions(workload, TEMPLATE, "http://localhost:8080/", "tenant-a", "secret-token",
                                  concurrency=2, limit=4, request_fn=request,
                                  clock=lambda: 0.0)
        self.assertEqual(summary["requests"], 4)
        self.assertEqual(summary["errors"], 0)
        self.assertEqual({r["url"] for r in sent}, {"http://localhost:8080/api/v1/runtime-intents"})
        self.assertEqual({r["method"] for r in sent}, {"POST"})
        self.assertEqual({r["headersSent"]["Authorization"] for r in sent}, {"Bearer secret-token"})
        self.assertEqual({r["headersSent"]["X-Tenant-Id"] for r in sent}, {"tenant-a"})
        bodies = [json.loads(r["bodySent"]) for r in sent]
        self.assertEqual({b["operationId"] for b in bodies},
                         {op["id"] for op in workload["operations"][:4]})

    def test_list_probe_can_be_skipped_without_pretending_zero(self):
        result = run_list_probe("http://localhost:8080", "tenant-a", "token", 0, 2)
        self.assertEqual(result, {"phase": "listOperations", "status": "not_configured"})

    def test_budget_comparison_is_strict_and_unknown_on_missing_data(self):
        passing = evaluate_budget({"latencyMs": {"p95": 499.0}, "throughputRps": 101.0}, BUDGETS["submit"])
        self.assertEqual(passing["p95Ms"]["status"], "pass")
        self.assertEqual(passing["throughputRps"]["status"], "pass")
        boundary = evaluate_budget({"latencyMs": {"p95": 500.0}, "throughputRps": 100.0}, BUDGETS["submit"])
        self.assertEqual(boundary["p95Ms"]["status"], "fail")
        self.assertEqual(boundary["throughputRps"]["status"], "fail")
        unknown = evaluate_budget({"latencyMs": {"p95": None}, "throughputRps": None}, BUDGETS["submit"])
        self.assertEqual(unknown["p95Ms"]["status"], "unknown")
        self.assertEqual(unknown["throughputRps"]["status"], "unknown")

    def test_grading_rejects_fake_production_and_unrun_reports(self):
        lab = {"schemaVersion": REPORT_SCHEMA, "status": "measured", "environment": {
            "level": "lab", "functionalTest": True, "productionAuthorized": False, "approvedSlo": False}}
        self.assertEqual(grade_report(lab), "MEASURED")
        lab["status"] = "not_run"
        self.assertEqual(grade_report(lab), "NOT_RUN")
        production = {"status": "measured", "environment": {
            "level": "production", "functionalTest": False,
            "productionAuthorized": True, "approvedSlo": True}}
        self.assertEqual(grade_report(production), "PRODUCTION_EVIDENCE")
        production["environment"]["approvedSlo"] = False
        self.assertEqual(grade_report(production), "INVALID")
        lab["environment"]["approvedSlo"] = True
        lab["status"] = "measured"
        self.assertEqual(grade_report(lab), "INVALID")

    def test_prometheus_missing_query_error_and_no_data_are_never_zero(self):
        self.assertEqual(collect_prometheus({}, None), {"status": "not_configured", "signals": {}})
        ok = collect_prometheus(
            {"providerLatencyP95Ms": "histogram_quantile(0.95, up)"},
            "http://prom.example/api/v1/query",
            http_get=lambda url, timeout: (200, json.dumps({
                "status": "success", "data": {"result": [{"value": [1, "12.5"]}]}})),
        )
        self.assertEqual(ok["signals"]["providerLatencyP95Ms"]["value"], "12.5")
        error = collect_prometheus(
            {"outboxBacklog": "sum(outbox_pending)"},
            "http://prom.example/api/v1/query",
            http_get=lambda url, timeout: (500, "boom"),
        )
        self.assertEqual(error["signals"]["outboxBacklog"]["status"], "query_error")
        self.assertIsNone(error["signals"]["outboxBacklog"]["value"])
        empty = collect_prometheus(
            {"apiProbe": "probe_success"},
            "http://prom.example/api/v1/query",
            http_get=lambda url, timeout: (200, json.dumps({
                "status": "success", "data": {"result": []}})),
        )
        self.assertEqual(empty["signals"]["apiProbe"]["status"], "no_data")
        self.assertIsNone(empty["signals"]["apiProbe"]["value"])

    def test_pg_collector_does_not_leak_dsn_and_maps_errors(self):
        self.assertEqual(collect_pg(None, None)["status"], "not_configured")
        with tempfile.TemporaryDirectory() as tmp:
            sql = Path(tmp) / "queries.sql"
            sql.write_text("SELECT 1;\n", encoding="utf-8")
            with patch.dict(os.environ, {"HNB_BENCH_DSN": "postgres://user:pass@host/db"}):
                ok = collect_pg(str(sql), "HNB_BENCH_DSN",
                                lambda dsn, query: (0, "a|b\n1|2\n", ""))
                self.assertEqual(ok["status"], "ok")
                self.assertEqual(ok["rows"], [["a", "b"], ["1", "2"]])
                self.assertNotIn("postgres://", json.dumps(ok))
                bad = collect_pg(str(sql), "HNB_BENCH_DSN",
                                 lambda dsn, query: (2, "", "relation does not exist"))
                self.assertEqual(bad["status"], "query_error")
                self.assertEqual(bad["exitCode"], 2)

    def test_nats_collector_maps_bad_payloads_to_errors(self):
        self.assertEqual(collect_nats(None)["status"], "not_configured")
        with patch.dict(os.environ, {"HNB_BENCH_NATS": "http://nats.example/jsz"}):
            ok = collect_nats("HNB_BENCH_NATS", http_get=lambda url, t: (200, '{"streams":[]}'))
            self.assertEqual(ok["status"], "ok")
            bad = collect_nats("HNB_BENCH_NATS", http_get=lambda url, t: (503, "down"))
            self.assertEqual(bad["status"], "query_error")
            malformed = collect_nats("HNB_BENCH_NATS", http_get=lambda url, t: (200, "not-json"))
            self.assertEqual(malformed["status"], "query_error")

    def test_report_renderer_never_claims_capacity_from_not_run(self):
        not_run = build_report(generate_workload(targets=1, operations=2, concurrency=1), {},
                               {"phase": "submit", "status": "not_run"},
                               {"pg": {"status": "not_configured"}},
                               {"level": "lab", "functionalTest": True,
                                "productionAuthorized": False, "approvedSlo": False}, "not_run")
        text = render_markdown(not_run)
        self.assertIn("NOT_RUN", text)
        self.assertNotIn("PRODUCTION_EVIDENCE", text)
        self.assertIn("cannot support a capacity claim", text)

    def test_build_report_uses_current_grading_function(self):
        workload = generate_workload(targets=1, operations=2, concurrency=1)
        submit = summarize([{"status": 200, "latencyMs": 4.0, "headers": {}}], 0.1, "submit")
        report = build_report(workload, submit, {"status": "not_configured"},
                              {"pg": {"status": "not_configured"}},
                              {"level": "functional", "functionalTest": True,
                               "productionAuthorized": False, "approvedSlo": False}, "measured")
        self.assertEqual(report["grade"], "MEASURED")
        self.assertEqual(report["budgets"]["submit"]["p95Ms"]["status"], "pass")


if __name__ == "__main__":
    unittest.main()
