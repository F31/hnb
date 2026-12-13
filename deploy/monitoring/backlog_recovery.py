"""Static gate for HARD-008 / 8.5 outbox and NATS backlog recovery evidence.

This module never contacts PostgreSQL, NATS, Prometheus or a cluster. It checks
an operator-supplied evidence bundle for internal consistency and honesty. A
valid bundle means the numbers agree with each other; it does NOT mean a
backlog drill ran. Only an approved profile plus genuinely production evidence
can be graded as PRODUCTION.
"""
from __future__ import annotations

import argparse
import json
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import yaml

PROFILE_SCHEMA = "hnb.backlog-recovery-profile/v1"
EVIDENCE_SCHEMA = "hnb.backlog-recovery-evidence/v1"
TRACE_RE = re.compile(r"^[0-9a-f]{32}$")
ENV_LEVELS = {"lab", "functional", "production"}
STATUSES = {"not_run", "invalid", "observed"}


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


PROFILE = load_yaml(
    repo_root() / "deploy" / "monitoring" / "hnb-backlog-recovery.yaml"
)


def parse_time(value: Any) -> datetime:
    if not isinstance(value, str) or not value.strip():
        raise ValueError("timestamp is missing")
    parsed = datetime.fromisoformat(value.strip().replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        raise ValueError(f"timestamp must carry a timezone: {value}")
    return parsed.astimezone(timezone.utc)


def number(value: Any) -> float | None:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return None
    return float(value)


def validate_profile(profile: dict[str, Any], root: Path | None = None) -> list[str]:
    errors: list[str] = []
    if profile.get("schemaVersion") != PROFILE_SCHEMA:
        errors.append("unsupported backlog recovery profile schemaVersion")
    status = profile.get("status")
    if status not in {"proposed", "approved"}:
        errors.append("profile status must be proposed or approved")
    if profile.get("evidenceSchema") != EVIDENCE_SCHEMA:
        errors.append("profile evidenceSchema mismatch")
    approval = profile.get("approval") or {}
    if approval.get("required") is not True:
        errors.append("approval.required must be true")
    if not isinstance(profile.get("source"), str) or not profile["source"].strip():
        errors.append("profile source is required")

    minimum = number(profile.get("minimumStopWindowSeconds"))
    maximum = number(profile.get("maximumStopWindowSeconds"))
    dedupe = number(profile.get("duplicateSuppressionWindowSeconds"))
    if minimum is None or minimum <= 0 or maximum is None or maximum < minimum:
        errors.append("stop window bounds must be positive and ordered")
    if dedupe is None or (maximum is not None and dedupe < maximum):
        errors.append("duplicate window must cover the maximum stop window")

    outbox = profile.get("outbox") or {}
    consumer = profile.get("consumer") or {}
    for name, section, field in (
        ("relay batch size", outbox, "batchSize"),
        ("relay retry cap", outbox, "retryBackoffCapSeconds"),
        ("consumer maxAckPending", consumer, "maxAckPending"),
        ("consumer ackWait", consumer, "ackWaitSeconds"),
        ("consumer maxDeliveries", consumer, "maxDeliveries"),
    ):
        value = number(section.get(field))
        if value is None or value <= 0:
            errors.append(f"{name} must be positive")

    bound = profile.get("recoveryBound") or {}
    if number(bound.get("duplicateSideEffects")) != 0:
        errors.append("duplicateSideEffects bound must be exactly zero")
    drain = number(bound.get("drainSeconds"))
    if drain is not None and drain <= 0:
        errors.append("approved drainSeconds must be positive")
    if status == "approved":
        if drain is None:
            errors.append("an approved profile needs a measured drainSeconds bound")
        if approval.get("g05Signed") is not True:
            errors.append("an approved profile needs g05Signed=true")
    return errors


def _artifacts(bundle: dict[str, Any], errors: list[str], root: Path | None, verify: bool) -> None:
    artifacts = bundle.get("artifacts") or {}
    trace_ids = bundle.get("traceIds") or []
    if not isinstance(artifacts, dict):
        errors.append("artifacts must be a mapping")
        return
    for kind in ("logs", "metrics", "audit"):
        paths = artifacts.get(kind) or []
        if not isinstance(paths, list) or not paths:
            errors.append(f"artifacts.{kind} must list at least one path")
            continue
        if not verify:
            continue
        for item in paths:
            if not isinstance(item, str):
                errors.append(f"artifacts.{kind} contains a non-string path")
                continue
            path = Path(item)
            if not path.is_absolute() and root is not None:
                path = root / path
            try:
                content = path.read_text(encoding="utf-8")
            except OSError:
                errors.append(f"artifact is unreadable: {item}")
                continue
            for trace_id in trace_ids:
                if not isinstance(trace_id, str) or trace_id not in content:
                    errors.append(f"artifact {item} does not contain trace {trace_id}")


def validate_bundle(
    bundle: dict[str, Any],
    profile: dict[str, Any],
    verify_artifacts: bool = False,
    root: Path | None = None,
) -> list[str]:
    errors: list[str] = []
    if bundle.get("schemaVersion") != EVIDENCE_SCHEMA:
        errors.append("unsupported backlog recovery evidence schemaVersion")
    status = bundle.get("status")
    if status not in STATUSES:
        errors.append("evidence status must be not_run, invalid or observed")
    if status != "observed":
        return errors

    env = bundle.get("environment") or {}
    if env.get("level") not in ENV_LEVELS:
        errors.append("environment.level must be lab, functional or production")
    for field in ("productionAuthorized", "functionalTest", "approvedSlo"):
        if not isinstance(env.get(field), bool):
            errors.append(f"environment.{field} must be boolean")

    scenario = bundle.get("scenario") or {}
    outbox = bundle.get("outbox") or {}
    nats = bundle.get("nats") or {}
    recovery = bundle.get("recovery") or {}

    outbox_stopped = number(scenario.get("outboxStoppedSeconds"))
    nats_stopped = number(scenario.get("natsConsumerStoppedSeconds"))
    minimum = number(profile.get("minimumStopWindowSeconds"))
    maximum = number(profile.get("maximumStopWindowSeconds"))
    for name, value in (("outboxStoppedSeconds", outbox_stopped), ("natsConsumerStoppedSeconds", nats_stopped)):
        if value is None:
            errors.append(f"scenario.{name} must be numeric")
        elif minimum is not None and value < minimum:
            errors.append(f"scenario.{name} is shorter than the documented stop window")
        elif maximum is not None and value > maximum:
            errors.append(f"scenario.{name} exceeds the documented stop window")

    before = number(outbox.get("pendingBefore"))
    published = number(outbox.get("publishedAfterDrain"))
    pending_after = number(outbox.get("pendingAfterDrain"))
    if before is None or before <= 0:
        errors.append("outbox.pendingBefore must be positive")
    if published is None or before is not None and published != before:
        errors.append("outbox published count must equal pendingBefore")
    if pending_after is None or pending_after != 0:
        errors.append("outbox pendingAfterDrain must be zero")

    nats_before = number(nats.get("pendingBefore"))
    nats_after = number(nats.get("pendingAfterDrain"))
    if nats_before is None or nats_before <= 0:
        errors.append("nats.pendingBefore must be positive")
    if nats_after is None or nats_after != 0:
        errors.append("nats pendingAfterDrain must be zero")

    try:
        started = parse_time(recovery.get("drainStartedAt"))
        completed = parse_time(recovery.get("drainCompletedAt"))
        if completed <= started:
            errors.append("recovery.drainCompletedAt must follow drainStartedAt")
    except ValueError as exc:
        errors.append(f"recovery timestamps: {exc}")

    duplicate_deliveries = number(recovery.get("duplicateDeliveries"))
    deduped = number(recovery.get("jetstreamDedupedDuplicates"))
    if duplicate_deliveries is None or deduped is None or duplicate_deliveries < 0 or deduped < 0:
        errors.append("duplicate delivery counters must be non-negative numbers")
    elif duplicate_deliveries + deduped < 1:
        errors.append("no duplicate was exercised; suppression cannot be claimed")

    side_effects = number(recovery.get("duplicateSideEffects"))
    bound_side_effects = number((profile.get("recoveryBound") or {}).get("duplicateSideEffects"))
    if side_effects is None or side_effects < 0:
        errors.append("recovery.duplicateSideEffects must be a non-negative number")
    elif bound_side_effects is not None and side_effects > bound_side_effects:
        errors.append("duplicateSideEffects exceeds the documented bound")

    per_operation = recovery.get("sideEffectsByOperation") or {}
    if not isinstance(per_operation, dict) or not per_operation:
        errors.append("recovery.sideEffectsByOperation must list operations")
    else:
        for key, value in per_operation.items():
            if not isinstance(key, str) or not key.strip():
                errors.append("sideEffectsByOperation contains an empty operation id")
            count = number(value)
            if count is None or count != 1:
                errors.append(f"operation {key} has {value} side effects, want exactly 1")

    trace_ids = bundle.get("traceIds") or []
    if not isinstance(trace_ids, list) or not trace_ids:
        errors.append("traceIds must list at least one trace")
    else:
        for trace_id in trace_ids:
            if not isinstance(trace_id, str) or not TRACE_RE.fullmatch(trace_id):
                errors.append(f"invalid trace id: {trace_id}")

    _artifacts(bundle, errors, root, verify_artifacts)
    return errors


def drain_seconds(bundle: dict[str, Any]) -> float | None:
    if bundle.get("status") != "observed":
        return None
    recovery = bundle.get("recovery") or {}
    try:
        started = parse_time(recovery.get("drainStartedAt"))
        completed = parse_time(recovery.get("drainCompletedAt"))
    except ValueError:
        return None
    return (completed - started).total_seconds()


def grade(
    bundle: dict[str, Any],
    profile: dict[str, Any],
    errors: list[str],
    verify_artifacts: bool = False,
    root: Path | None = None,
) -> str:
    if errors:
        return "INVALID"
    if bundle.get("status") != "observed":
        return "NOT_RUN"

    bound = profile.get("recoveryBound") or {}
    approval = profile.get("approval") or {}
    env = bundle.get("environment") or {}
    if (
        profile.get("status") != "approved"
        or approval.get("g05Signed") is not True
        or number(bound.get("drainSeconds")) is None
    ):
        return "UNPUBLISHED"
    if (
        env.get("level") != "production"
        or env.get("productionAuthorized") is not True
        or env.get("functionalTest") is not False
        or env.get("approvedSlo") is not True
    ):
        return "UNPUBLISHED"
    observed = drain_seconds(bundle)
    approved = number(bound.get("drainSeconds"))
    if observed is None or approved is None or observed > approved:
        return "BOUND_EXCEEDED"
    if verify_artifacts is False:
        return "UNPUBLISHED"
    return "PRODUCTION"


def render_report(bundle: dict[str, Any], profile: dict[str, Any], result: str) -> str:
    scenario = bundle.get("scenario") or {}
    outbox = bundle.get("outbox") or {}
    nats = bundle.get("nats") or {}
    recovery = bundle.get("recovery") or {}
    bound = profile.get("recoveryBound") or {}
    lines = [
        "# HARD-008 backlog recovery evidence",
        "",
        f"- grade: `{result}`",
        f"- profile status: `{profile.get('status')}`",
        f"- stop window: outbox {scenario.get('outboxStoppedSeconds', 'n/a')}s, "
        f"NATS consumer {scenario.get('natsConsumerStoppedSeconds', 'n/a')}s",
        f"- outbox: {outbox.get('pendingBefore', 'n/a')} pending before, "
        f"{outbox.get('publishedAfterDrain', 'n/a')} published after, "
        f"{outbox.get('pendingAfterDrain', 'n/a')} still pending",
        f"- NATS: {nats.get('pendingBefore', 'n/a')} pending before, "
        f"{nats.get('pendingAfterDrain', 'n/a')} still pending",
        f"- observed drain: {drain_seconds(bundle) if result != 'INVALID' else 'n/a'}s",
        f"- approved drain bound: {bound.get('drainSeconds')}",
        f"- duplicate deliveries: {recovery.get('duplicateDeliveries', 'n/a')}",
        f"- JetStream-deduplicated duplicates: {recovery.get('jetstreamDedupedDuplicates', 'n/a')}",
        f"- duplicate side effects: {recovery.get('duplicateSideEffects', 'n/a')} "
        f"(bound {bound.get('duplicateSideEffects', 'n/a')})",
        f"- trace IDs: {', '.join(bundle.get('traceIds') or []) or 'n/a'}",
        "",
    ]
    if result == "PRODUCTION":
        lines.append("PASS: the bundle is internally consistent and carries production evidence.")
    else:
        lines.append(
            "NOT A PASS: this is a static gate result. A backlog drill is proven "
            "only by an approved bound, production evidence and verified artifacts."
        )
    return "\n".join(lines) + "\n"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate HARD-008 backlog recovery evidence")
    parser.add_argument("--profile", required=True, type=Path)
    parser.add_argument("--evidence", required=True, type=Path)
    parser.add_argument("--verify-artifacts", action="store_true")
    parser.add_argument("--report", type=Path, help="write a markdown evidence report")
    args = parser.parse_args(argv)

    profile = load_yaml(args.profile)
    bundle = load_json(args.evidence)
    root = repo_root()
    errors = validate_profile(profile, root) + validate_bundle(
        bundle, profile, verify_artifacts=args.verify_artifacts, root=root,
    )
    result = grade(bundle, profile, errors, verify_artifacts=args.verify_artifacts, root=root)
    report = render_report(bundle, profile, result)
    if args.report:
        args.report.write_text(report, encoding="utf-8")
    print(result)
    for error in errors:
        print(f"- {error}")
    return 1 if result == "INVALID" else 0


if __name__ == "__main__":
    raise SystemExit(main())
