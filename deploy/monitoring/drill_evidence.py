"""Static gate for HARD-007 / 7.6-7.7 60s drill and 72h soak evidence.

This module never contacts Prometheus, PostgreSQL, Alertmanager or a cluster.
It validates the shape, arithmetic and honesty of an operator-supplied evidence
bundle. Passing validation means the bundle is internally consistent; it does
NOT mean a drill ran. Only a completed bundle whose environment is genuinely
production and whose artifacts are verified can be graded as production.
"""
from __future__ import annotations

import argparse
import json
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import yaml

EVIDENCE_SCHEMA = "hnb.drill-evidence/v1"
TRACE_RE = re.compile(r"^[0-9a-f]{32}$")
DELIVERY_STATES = {"delivered", "read"}
ENV_LEVELS = {"lab", "functional", "production"}


def repo_root(here: Path | None = None) -> Path:
    base = (here or Path(__file__).resolve().parent).resolve()
    for candidate in (base, *base.parents):
        if (candidate / "openspec").is_dir() and (candidate / "deploy").is_dir():
            return candidate
    raise RuntimeError(f"repository root not found from {base}")


def load_yaml(path: Path) -> dict[str, Any]:
    doc = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(doc, dict):
        raise ValueError(f"expected mapping in {path}")
    return doc


def load_json(path: Path) -> dict[str, Any]:
    doc = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(doc, dict):
        raise ValueError(f"expected JSON object in {path}")
    return doc


def parse_time(value: Any) -> datetime:
    if not isinstance(value, str) or not value.strip():
        raise ValueError("timestamp is missing")
    parsed = datetime.fromisoformat(value.strip().replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        raise ValueError(f"timestamp must carry a timezone: {value}")
    return parsed.astimezone(timezone.utc)


def validate_profile(profile: dict[str, Any], root: Path | None = None) -> list[str]:
    errors: list[str] = []
    if profile.get("schemaVersion") != "hnb.drill-profile/v1":
        errors.append("unsupported drill profile schemaVersion")
    if profile.get("status") not in {"proposed", "approved"}:
        errors.append("profile status must be proposed or approved")
    approval = profile.get("approval") or {}
    if approval.get("gate") != "G0.5":
        errors.append("profile approval gate must be G0.5")
    if profile.get("status") == "approved" and approval.get("state") != "approved":
        errors.append("profile cannot be approved while G0.5 is not approved")
    if profile.get("status") == "proposed" and approval.get("state") == "approved":
        errors.append("approved G0.5 must be reflected in profile status")

    critical = profile.get("criticalAlert60s") or {}
    deadline = critical.get("timeline", {}).get("deliveryDeadlineSeconds")
    if not isinstance(deadline, int) or deadline <= 0:
        errors.append("criticalAlert60s delivery deadline must be a positive integer")
    if (critical.get("trigger") or {}).get("severity") != "critical":
        errors.append("critical drill must fire a critical alert")
    if (critical.get("trigger") or {}).get("fingerprint") != "notification-drill":
        errors.append("drill fingerprint must match the alert-manager endpoint")
    if profile.get("evidenceSchema") != EVIDENCE_SCHEMA:
        errors.append("profile must reference the drill evidence schema")

    soak = profile.get("soak72h") or {}
    window, interval, cycles = (
        soak.get("windowHours"),
        soak.get("intervalHours"),
        soak.get("requiredCycles"),
    )
    if window != 72 or interval <= 0 or cycles <= 0:
        errors.append("soak window/interval/cycles are invalid")
    elif window * 60 != interval * 60 * cycles:
        errors.append("soak cycles do not cover the 72h window")
    if soak.get("maxMissedCycles") != 0:
        errors.append("soak must not silently allow missed cycles")
    if soak.get("perCycle") != critical.get("id"):
        errors.append("soak must reuse the defined 60s drill")

    grading = profile.get("grading") or {}
    requirement = grading.get("productionRequires") or {}
    if requirement.get("level") != "production":
        errors.append("production grading requires production level")
    if requirement.get("productionAuthorized") is not True:
        errors.append("production grading requires productionAuthorized=true")
    if requirement.get("functionalTest") is not False:
        errors.append("production grading requires functionalTest=false")

    if root is not None:
        for key, rel in (profile.get("procedure") or {}).items():
            if rel and not (root / str(rel)).exists():
                errors.append(f"procedure.{key} points to a missing file: {rel}")
    return errors


def _artifacts(cycle: dict[str, Any], errors: list[str], verify: bool) -> None:
    artifacts = cycle.get("artifacts") or {}
    trace = cycle.get("traceId") or ""
    for kind in ("logs", "metrics", "audit"):
        paths = artifacts.get(kind)
        if not isinstance(paths, list) or not paths or not all(isinstance(p, str) and p for p in paths):
            errors.append(f"artifacts.{kind} must be a non-empty list of paths")
            continue
        if not verify:
            continue
        for rel in paths:
            path = Path(rel)
            if not path.is_file():
                errors.append(f"artifact is missing: {rel}")
                continue
            text = path.read_text(encoding="utf-8", errors="replace")
            if kind in {"logs", "audit"} and trace not in text:
                errors.append(f"artifact {rel} does not contain trace {trace}")


def _cycle(cycle: dict[str, Any], index: int, deadline: int, channels: list[str], verify: bool,
           errors: list[str]) -> None:
    prefix = f"cycle[{index}]"
    if cycle.get("index") != index:
        errors.append(f"{prefix}.index must be {index}")
    trace = cycle.get("traceId")
    if not isinstance(trace, str) or not TRACE_RE.match(trace):
        errors.append(f"{prefix}.traceId must be a 32-hex trace ID")
    for field in ("eventId", "jobId", "idempotencyKey", "recoveryEventId"):
        if not isinstance(cycle.get(field), str) or not cycle[field].strip():
            errors.append(f"{prefix}.{field} is required")
    if cycle.get("recoveryEventId") and cycle.get("recoveryEventId") == cycle.get("eventId"):
        errors.append(f"{prefix}.recoveryEventId must differ from eventId")
    for field in ("firedAt", "resolvedAt"):
        try:
            parse_time(cycle.get(field))
        except ValueError as exc:
            errors.append(f"{prefix}.{field}: {exc}")

    deliveries = cycle.get("deliveries")
    if not isinstance(deliveries, list) or not deliveries:
        errors.append(f"{prefix}.deliveries must be a non-empty list")
        return
    seen: set[str] = set()
    for pos, delivery in enumerate(deliveries):
        label = f"{prefix}.deliveries[{pos}]"
        channel = delivery.get("channel")
        if channel not in channels:
            errors.append(f"{label}.channel is not in the runtime configuration snapshot")
        if channel in seen:
            errors.append(f"{label} duplicates a receipt for {channel}")
        seen.add(channel)
        if delivery.get("state") not in DELIVERY_STATES:
            errors.append(f"{label}.state must be delivered or read; Unknown is not a pass")
        try:
            scheduled = parse_time(delivery.get("scheduledAt"))
            delivered = parse_time(delivery.get("deliveredAt"))
        except ValueError as exc:
            errors.append(f"{label}: {exc}")
            continue
        seconds = (delivered - scheduled).total_seconds()
        if seconds < 0:
            errors.append(f"{label}.deliveredAt precedes scheduledAt")
        elif seconds > deadline:
            errors.append(f"{label} delivery took {seconds:.0f}s > {deadline}s")
    missing = set(channels) - seen
    if missing:
        errors.append(f"{prefix} has no receipt for channels: {sorted(missing)}")

    _artifacts(cycle, errors, verify)


def validate_bundle(bundle: dict[str, Any], profile: dict[str, Any], root: Path | None = None,
                    verify_artifacts: bool = False) -> list[str]:
    """Return all inconsistencies; an empty list means the bundle is well formed."""
    errors = validate_profile(profile, root)
    if bundle.get("schemaVersion") != EVIDENCE_SCHEMA:
        errors.append("unsupported drill evidence schemaVersion")
    status = bundle.get("status")
    if status not in {"not_run", "completed"}:
        errors.append("evidence status must be not_run or completed")
    env = bundle.get("environment") or {}
    if env.get("level") not in ENV_LEVELS:
        errors.append("environment.level must be lab, functional or production")
    if not isinstance(env.get("productionAuthorized"), bool):
        errors.append("environment.productionAuthorized must be a boolean")
    if not isinstance(env.get("functionalTest"), bool):
        errors.append("environment.functionalTest must be a boolean")
    if not isinstance(env.get("approvedSlo"), bool):
        errors.append("environment.approvedSlo must be a boolean")
    channels = env.get("configuredChannels")
    if not isinstance(channels, list) or not channels or not all(isinstance(c, str) and c for c in channels):
        errors.append("environment.configuredChannels must be a non-empty list of channel names")
        channels = []
    elif len(channels) != len(set(channels)):
        errors.append("environment.configuredChannels contains duplicates")

    if status == "completed":
        if env.get("level") != "production" or not env.get("productionAuthorized") or env.get("functionalTest"):
            errors.append("a completed drill cannot be graded production from lab/functional evidence")
        if not env.get("approvedSlo"):
            errors.append("a completed drill requires the G0.5-approved SLO")
        try:
            started, finished = parse_time(bundle.get("startedAt")), parse_time(bundle.get("finishedAt"))
            if (finished - started).total_seconds() < 72 * 3600:
                errors.append("72h soak finished in less than 72 hours")
        except ValueError as exc:
            errors.append(f"soak timestamps: {exc}")
    elif status == "not_run" and bundle.get("cycles"):
        errors.append("not_run evidence must not contain cycles")

    cycles = bundle.get("cycles") or []
    if not isinstance(cycles, list):
        errors.append("cycles must be a list")
        cycles = []
    deadline = (profile.get("criticalAlert60s") or {}).get("timeline", {}).get("deliveryDeadlineSeconds", 60)
    required = (profile.get("soak72h") or {}).get("requiredCycles", 12)
    if status == "completed" and len(cycles) < required:
        errors.append(f"completed soak has {len(cycles)} cycles; {required} required")
    seen_jobs: set[str] = set()
    seen_keys: set[str] = set()
    seen_events: set[str] = set()
    for index, cycle in enumerate(cycles, start=1):
        if not isinstance(cycle, dict):
            errors.append(f"cycle[{index}] must be a mapping")
            continue
        _cycle(cycle, index, deadline, channels, verify_artifacts, errors)
        for field, seen in (("jobId", seen_jobs), ("idempotencyKey", seen_keys), ("eventId", seen_events)):
            value = cycle.get(field)
            if value in seen:
                errors.append(f"cycle[{index}].{field} is reused across cycles")
            seen.add(value)
    return errors


def grade(bundle: dict[str, Any], profile: dict[str, Any], root: Path | None = None,
          verify_artifacts: bool = False) -> str:
    errors = validate_bundle(bundle, profile, root, verify_artifacts)
    if errors:
        return "INVALID"
    if bundle.get("status") == "not_run":
        return "NOT_RUN"
    return "PRODUCTION"


def render_report(bundle: dict[str, Any], grade_value: str) -> str:
    """Render an evidence-facing report. Never prints PASS for NOT_RUN/INVALID bundles."""
    env = bundle.get("environment") or {}
    lines = [
        "# HARD-007 observability drill / soak acceptance evidence",
        "",
        f"- Grade: `{grade_value}`",
        f"- Evidence status: `{bundle.get('status', 'missing')}`",
        f"- Environment: `{env.get('level', 'unknown')}` "
        f"(productionAuthorized={env.get('productionAuthorized', 'missing')}, "
        f"functionalTest={env.get('functionalTest', 'missing')}, "
        f"approvedSlo={env.get('approvedSlo', 'missing')})",
        f"- Window: `{bundle.get('startedAt', 'not recorded')}` → `{bundle.get('finishedAt', 'not recorded')}`",
        "",
        "| Cycle | Trace ID | Alert event | Job | Max delivery (s) | Log / metric / audit artifacts |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    cycles = bundle.get("cycles") or []
    if not cycles:
        lines.append("| — | NOT RUN | NOT RUN | NOT RUN | NOT RUN | NOT RUN |")
    for cycle in cycles:
        receipts = cycle.get("deliveries") or []
        seconds = []
        for receipt in receipts:
            try:
                seconds.append((parse_time(receipt["deliveredAt"]) - parse_time(receipt["scheduledAt"])).total_seconds())
            except (KeyError, ValueError):
                continue
        worst = f"{max(seconds):.0f}" if seconds else "Unknown"
        artifacts = cycle.get("artifacts") or {}
        files = ", ".join(
            f"{kind}:{','.join(artifacts.get(kind) or [])}"
            for kind in ("logs", "metrics", "audit")
        )
        lines.append(
            f"| {cycle.get('index')} | `{cycle.get('traceId', 'missing')}` | {cycle.get('eventId', 'missing')} "
            f"| {cycle.get('jobId', 'missing')} | {worst} | {files or 'NOT RUN'} |"
        )
    lines += [
        "",
        "Structural validation only: the validator does not authenticate artifacts, execute "
        "PromQL/SQL, or observe Alertmanager delivery. `NOT_RUN` and `INVALID` bundles cannot "
        "close HARD-007 or G0.5. Burn-rate signals remain proposed/blocked; this report is not "
        "evidence of a real SLO breach or production failover.",
        "",
    ]
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate a HARD-007 drill evidence bundle")
    parser.add_argument("--profile", required=True, type=Path)
    parser.add_argument("--evidence", required=True, type=Path)
    parser.add_argument("--verify-artifacts", action="store_true")
    parser.add_argument("--report", type=Path, help="write a markdown acceptance report")
    args = parser.parse_args(argv)
    profile, bundle = load_yaml(args.profile), load_json(args.evidence)
    grade_value = grade(bundle, profile, repo_root(), args.verify_artifacts)
    errors = validate_bundle(bundle, profile, repo_root(), args.verify_artifacts)
    for error in errors:
        print(f"ERROR: {error}")
    print(f"grade: {grade_value}")
    if args.report:
        args.report.write_text(render_report(bundle, grade_value), encoding="utf-8")
    return 0 if grade_value != "INVALID" else 1


if __name__ == "__main__":
    raise SystemExit(main())
