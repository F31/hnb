"""HARD-008 / 8.3 capacity-envelope publication gate.

This tool turns a *real* benchmark report from scripts/capacity_benchmark.py
into a publishable envelope. It refuses fixture/lab/partial evidence, refuses a
report whose digest does not match the attached evidence, refuses missing
PG/outbox/NATS/provider signals, and never extrapolates beyond the measured
1k-target / 10k-operation / 100-concurrency scope.

Nothing has been published by this file. The committed template is explicitly
NOT PUBLISHED until an operator supplies production evidence.
"""
from __future__ import annotations

import argparse
import json
import math
import sys
from datetime import datetime
from pathlib import Path
from typing import Any

from capacity_benchmark import BUDGETS, REPORT_SCHEMA, canonical_digest, evaluate_budget

EVIDENCE_SCHEMA = "hnb.capacity-evidence/v1"
ENVELOPE_SCHEMA = "hnb.capacity-envelope/v1"
REQUIRED_SIGNALS = ("outboxBacklog", "natsBacklog", "providerLatencyP95Ms")
REQUIRED_FACTS = (
    "releaseLockDigest", "chartDigest", "cliDigest", "imageDigests",
    "migrationChecksums", "profile", "os", "kubernetes", "cni", "csi",
    "nodeCount", "cpuPerNodeMillicores",
)
REQUIRED_RUN_FIELDS = ("tenantId", "operator", "approvedBy", "approvedAt", "startedAt", "finishedAt")
EXPECTED_DECLARED = {"targets": 1000, "operations": 10000, "concurrency": 100}


def envelope_template() -> dict[str, Any]:
    return {
        "schemaVersion": ENVELOPE_SCHEMA,
        "status": "not_published",
        "reason": "No production benchmark report and evidence bundle were supplied.",
        "scope": {"targets": 1000, "operations": 10000, "concurrency": 100},
        "supported": None,
        "extrapolation": "none",
    }


def _nonempty(value: Any) -> bool:
    return isinstance(value, str) and bool(value.strip())


def _number(value: Any) -> bool:
    if isinstance(value, bool) or value is None:
        return False
    try:
        parsed = float(value)
    except (TypeError, ValueError):
        return False
    return math.isfinite(parsed)


def validate(report: dict[str, Any], evidence: dict[str, Any]) -> list[str]:
    """Return all reasons why these inputs cannot support a published envelope."""
    errors: list[str] = []
    if report.get("schemaVersion") != REPORT_SCHEMA:
        errors.append("unsupported benchmark report schemaVersion")
    if report.get("status") != "measured":
        errors.append("benchmark report status is not measured")
    if report.get("grade") != "PRODUCTION_EVIDENCE":
        errors.append("benchmark report is not graded PRODUCTION_EVIDENCE")

    env = report.get("environment") or {}
    if env.get("level") != "production":
        errors.append("environment.level must be production")
    if env.get("productionAuthorized") is not True:
        errors.append("environment.productionAuthorized must be true")
    if env.get("functionalTest") is not False:
        errors.append("environment.functionalTest must be false")
    if env.get("approvedSlo") is not True:
        errors.append("environment.approvedSlo must be true")

    if report.get("declared") != EXPECTED_DECLARED:
        errors.append("benchmark scope is not 1000 targets / 10000 operations / 100 concurrent")

    submit = report.get("submit") or {}
    listing = report.get("listOperations") or report.get("list") or {}
    if submit.get("status") != "measured":
        errors.append("submit phase is not measured")
    if listing.get("status") != "measured":
        errors.append("listOperations phase is not measured")
    for key in ("throughputRps", "errorRate"):
        if not _number(submit.get(key)):
            errors.append(f"submit.{key} is missing or not numeric")
    for key in ("throughputRps",):
        if not _number(listing.get(key)):
            errors.append(f"listOperations.{key} is missing or not numeric")
    for phase, summary in (("submit", submit), ("listOperations", listing)):
        latency = summary.get("latencyMs") or {}
        for key in ("p95", "p99"):
            if not _number(latency.get(key)):
                errors.append(f"{phase}.latencyMs.{key} is missing or not numeric")

    instrumentation = report.get("instrumentation") or {}
    if (instrumentation.get("pg") or {}).get("status") != "ok":
        errors.append("PG instrumentation is not ok")
    prometheus = instrumentation.get("prometheus") or {}
    if prometheus.get("status") != "ok":
        errors.append("Prometheus instrumentation is not configured")
    signals = prometheus.get("signals") or {}
    for name in REQUIRED_SIGNALS:
        signal = signals.get(name) or {}
        if signal.get("status") != "ok" or not _number(signal.get("value")):
            errors.append(f"signal {name} is missing/Unknown, not ok with a numeric value")
    if (instrumentation.get("nats") or {}).get("status") != "ok":
        errors.append("NATS instrumentation is not ok")

    if evidence.get("schemaVersion") != EVIDENCE_SCHEMA:
        errors.append("unsupported capacity evidence schemaVersion")
    if not _nonempty(evidence.get("reportDigest")):
        errors.append("evidence.reportDigest is required")
    elif evidence["reportDigest"] != canonical_digest(report):
        errors.append("evidence.reportDigest does not match the benchmark report")

    facts = evidence.get("releaseFacts") or {}
    for field in REQUIRED_FACTS:
        value = facts.get(field)
        if field in {"imageDigests", "migrationChecksums"}:
            if not isinstance(value, (dict, list)) or not value:
                errors.append(f"releaseFacts.{field} is empty")
        elif field in {"nodeCount", "cpuPerNodeMillicores"}:
            if not isinstance(value, int) or value <= 0:
                errors.append(f"releaseFacts.{field} must be a positive integer")
        elif not _nonempty(value):
            errors.append(f"releaseFacts.{field} is required")
    run = evidence.get("run") or {}
    for field in REQUIRED_RUN_FIELDS:
        if not _nonempty(run.get(field)):
            errors.append(f"run.{field} is required")
    try:
        started = datetime.fromisoformat(str(run.get("startedAt", "")).replace("Z", "+00:00"))
        finished = datetime.fromisoformat(str(run.get("finishedAt", "")).replace("Z", "+00:00"))
        if finished <= started:
            errors.append("run.finishedAt must be later than startedAt")
    except ValueError:
        errors.append("run timestamps must be ISO 8601 with a timezone")
    return errors


def evaluate(report: dict[str, Any], evidence: dict[str, Any]) -> dict[str, Any]:
    errors = validate(report, evidence)
    if errors:
        result = envelope_template()
        result.update({"status": "invalid", "errors": errors})
        return result

    submit = report["submit"]
    listing = report.get("listOperations") or report.get("list") or {}
    budgets = {
        "submit": evaluate_budget(submit, BUDGETS["submit"]),
        "listOperations": evaluate_budget(listing, BUDGETS["listOperations"]),
    }
    failures = [
        f"{phase}.{metric}"
        for phase, evaluation in budgets.items()
        for metric in ("p95Ms", "throughputRps")
        if evaluation[metric]["status"] != "pass"
    ]
    status = "not_supported" if failures else "published"
    facts = evidence["releaseFacts"]
    run = evidence["run"]
    signals = report["instrumentation"]["prometheus"]["signals"]
    return {
        "schemaVersion": ENVELOPE_SCHEMA,
        "status": status,
        "reportDigest": evidence["reportDigest"],
        "scope": {
            "tenantId": run["tenantId"],
            "targets": report["declared"]["targets"],
            "operations": report["declared"]["operations"],
            "concurrency": report["declared"]["concurrency"],
            "profile": facts["profile"],
            "os": facts["os"],
            "kubernetes": facts["kubernetes"],
            "cni": facts["cni"],
            "csi": facts["csi"],
            "nodeCount": facts["nodeCount"],
            "cpuPerNodeMillicores": facts["cpuPerNodeMillicores"],
            "startedAt": run["startedAt"],
            "finishedAt": run["finishedAt"],
        },
        "measured": {
            "submit": {
                "requests": submit["requests"],
                "successes": submit["successes"],
                "errorRate": submit["errorRate"],
                "throughputRps": submit["throughputRps"],
                "p95Ms": submit["latencyMs"]["p95"],
                "p99Ms": submit["latencyMs"]["p99"],
            },
            "listOperations": {
                "requests": listing["requests"],
                "successes": listing["successes"],
                "errorRate": listing["errorRate"],
                "throughputRps": listing["throughputRps"],
                "p95Ms": listing["latencyMs"]["p95"],
                "p99Ms": listing["latencyMs"]["p99"],
            },
        },
        "supported": {
            "submit": {
                "throughputRps": submit["throughputRps"],
                "p95Ms": submit["latencyMs"]["p95"],
                "p99Ms": submit["latencyMs"]["p99"],
                "errorRate": submit["errorRate"],
            },
            "listOperations": {
                "throughputRps": listing["throughputRps"],
                "p95Ms": listing["latencyMs"]["p95"],
                "p99Ms": listing["latencyMs"]["p99"],
                "errorRate": listing["errorRate"],
            },
        },
        "instrumentation": {
            "pg": {"status": report["instrumentation"]["pg"]["status"]},
            "prometheus": {name: signals[name]["value"] for name in REQUIRED_SIGNALS},
            "nats": {"status": report["instrumentation"]["nats"]["status"]},
        },
        "budgets": budgets,
        "failures": failures,
        "releaseFacts": facts,
        "approval": {
            "operator": run["operator"],
            "approvedBy": run["approvedBy"],
            "approvedAt": run["approvedAt"],
        },
        "extrapolation": "none",
        "claimRule": "Values are the measured results under the stated scope; do not claim better values or a larger scope.",
    }


def render(envelope: dict[str, Any]) -> str:
    status = envelope.get("status", "unknown")
    lines = ["# HARD-008 capacity envelope", "", f"- Status: `{status}`", ""]
    if status == "not_published":
        lines += [
            "**NOT PUBLISHED.** No production benchmark evidence was supplied.",
            "The 1k targets / 10k operations / 100 concurrent scope is a test definition,",
            "not a supported capacity claim.", "",
        ]
        return "\n".join(lines)
    if status == "invalid":
        lines += ["**INVALID.** No envelope was published.", ""]
        lines += [f"- {error}" for error in envelope.get("errors", [])]
        lines.append("")
        return "\n".join(lines)

    scope = envelope.get("scope", {})
    lines += [
        f"- Tenant: `{scope.get('tenantId')}`",
        f"- Scope: {scope.get('targets')} targets / {scope.get('operations')} operations / "
        f"{scope.get('concurrency')} concurrent submissions",
        f"- Matrix: {scope.get('profile')} / {scope.get('os')} / {scope.get('kubernetes')} / "
        f"{scope.get('cni')} / {scope.get('csi')}",
        f"- Nodes: {scope.get('nodeCount')} × {scope.get('cpuPerNodeMillicores')}m CPU",
        f"- Report digest: `{envelope.get('reportDigest')}`",
        "",
        "| Phase | Requests | Error rate | Throughput (req/s) | p95 (ms) | p99 (ms) |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    for key, label in (("submit", "submit"), ("listOperations", "list operations")):
        value = (envelope.get("measured") or {}).get(key) or {}
        lines.append(
            f"| {label} | {value.get('requests')} | {value.get('errorRate')} | "
            f"{value.get('throughputRps')} | {value.get('p95Ms')} | {value.get('p99Ms')} |"
        )
    lines += ["", "## Instrumentation", ""]
    for name, value in (envelope.get("instrumentation") or {}).items():
        lines.append(f"- {name}: {json.dumps(value, sort_keys=True)}")
    if status == "not_supported":
        lines += ["", "**MEASURED BUT NOT SUPPORTED.** Budget failures: "
                  + ", ".join(envelope.get("failures", [])) + ".", ""]
    else:
        lines += ["", "Published only for the measured scope. Extrapolation: none.", ""]
    return "\n".join(lines)


def cmd_validate(args: argparse.Namespace) -> int:
    report = json.loads(Path(args.report).read_text(encoding="utf-8"))
    evidence = json.loads(Path(args.evidence).read_text(encoding="utf-8"))
    envelope = evaluate(report, evidence)
    for error in envelope.get("errors", []):
        print(f"ERROR: {error}")
    print(f"status: {envelope['status']}")
    if args.out_envelope:
        Path(args.out_envelope).write_text(json.dumps(envelope, indent=2) + "\n", encoding="utf-8")
    if args.out_markdown:
        Path(args.out_markdown).write_text(render(envelope), encoding="utf-8")
    return 2 if envelope["status"] == "invalid" else 0


def cmd_template(args: argparse.Namespace) -> int:
    envelope = envelope_template()
    Path(args.out).write_text(json.dumps(envelope, indent=2) + "\n", encoding="utf-8")
    if args.out_markdown:
        Path(args.out_markdown).write_text(render(envelope), encoding="utf-8")
    print(f"template: {args.out} (NOT PUBLISHED)")
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)
    validate_cmd = sub.add_parser("validate", help="evaluate a real benchmark report")
    validate_cmd.add_argument("--report", required=True)
    validate_cmd.add_argument("--evidence", required=True)
    validate_cmd.add_argument("--out-envelope")
    validate_cmd.add_argument("--out-markdown")
    validate_cmd.set_defaults(func=cmd_validate)
    template_cmd = sub.add_parser("template", help="write a NOT PUBLISHED envelope template")
    template_cmd.add_argument("--out", required=True)
    template_cmd.add_argument("--out-markdown")
    template_cmd.set_defaults(func=cmd_template)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        return args.func(args)
    except (ValueError, OSError, json.JSONDecodeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
