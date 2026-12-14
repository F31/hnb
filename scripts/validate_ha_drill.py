"""Fail-closed gate for HARD-002 / 2.6-2.8 HA drill evidence.

The validator never contacts a cluster, PostgreSQL, NATS or Prometheus. It checks
the shape, arithmetic and honesty of an operator-supplied evidence bundle. A
passing structural check means the bundle is internally consistent; it does NOT
mean a drill ran. Only a bundle whose environment is genuinely production
(productionAuthorized=true, functionalTest=false, approved SLO), with all four
drills completed and their artifacts verified, can be graded PRODUCTION.

Grades: INVALID (inconsistent/dishonest), NOT_RUN (honest default), PRODUCTION.
NOT_RUN and INVALID never close HARD-002.
"""
from __future__ import annotations

import argparse
from pathlib import Path
from typing import Any

import yaml

PROFILE_SCHEMA = "hnb.ha-drill-profile/v1"
EVIDENCE_SCHEMA = "hnb.ha-drill-evidence/v1"
ENV_LEVELS = {"lab", "functional", "production"}
DRILL_IDS = ("ha3n_install", "single_node_failure", "rto_rpo", "promotion_rollback")
ARTIFACT_KINDS = ("logs", "metrics", "audit")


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


def validate_profile(profile: dict[str, Any]) -> list[str]:
    errors: list[str] = []
    if profile.get("schemaVersion") != PROFILE_SCHEMA:
        errors.append("unsupported profile schemaVersion")
    if profile.get("status") not in {"proposed", "approved"}:
        errors.append("profile status must be proposed or approved")
    approval = profile.get("approval") or {}
    if approval.get("gate") != "G0.5":
        errors.append("profile approval gate must be G0.5")
    if profile.get("status") == "approved" and approval.get("state") != "approved":
        errors.append("profile cannot be approved while G0.5 is not approved")
    if profile.get("status") == "proposed" and approval.get("state") == "approved":
        errors.append("approved G0.5 must be reflected in profile status")
    if profile.get("evidenceSchema") != EVIDENCE_SCHEMA:
        errors.append("profile must reference the HA drill evidence schema")

    topo = profile.get("topology") or {}
    for key, minimum in (("availabilityZones", 3), ("controlPlaneReplicas", 3), ("workerNodes", 5)):
        value = topo.get(key)
        if not isinstance(value, int) or isinstance(value, bool) or value < minimum:
            errors.append(f"topology.{key} must be an integer >= {minimum}")
    if topo.get("externalBackingRequired") is not True:
        errors.append("topology.externalBackingRequired must be true (HA3N needs external PG/NATS)")

    ssf = profile.get("singleNodeFailure") or {}
    classes = ssf.get("requiredComponentClasses")
    if not isinstance(classes, list) or not {"control-plane", "backing"}.issubset(set(classes or [])):
        errors.append("singleNodeFailure must require control-plane and backing component classes")
    if ssf.get("quorumMustSurvive") is not True:
        errors.append("singleNodeFailure.quorumMustSurvive must be true")

    rto = profile.get("rtoRpo") or {}
    for key in ("rtoBudgetSeconds", "rpoBudgetSeconds"):
        value = rto.get(key)
        if not isinstance(value, int) or isinstance(value, bool) or value <= 0:
            errors.append(f"rtoRpo.{key} must be a positive integer")
    if rto.get("committedRowsMustSurvive") is not True:
        errors.append("rtoRpo.committedRowsMustSurvive must be true")

    rollback = profile.get("promotionRollback") or {}
    if rollback.get("required") is not True or rollback.get("withinRtoBudget") is not True:
        errors.append("promotionRollback must be required and bounded by the RTO budget")

    grading = (profile.get("grading") or {}).get("productionRequires") or {}
    if grading.get("level") != "production":
        errors.append("production grading requires level=production")
    for key in ("productionAuthorized", "functionalTest", "approvedSlo"):
        expected = False if key == "functionalTest" else True
        if grading.get(key) is not expected:
            errors.append(f"production grading requires {key}={str(expected).lower()}")
    return errors


def _validate_drill(drill_id: str, drill: Any, completed: bool, profile: dict[str, Any],
                    root: Path, verify: bool, errors: list[str]) -> None:
    prefix = f"drills.{drill_id}"
    if not isinstance(drill, dict):
        errors.append(f"{prefix} must be a mapping")
        return
    status = drill.get("status")
    if status not in {"not_run", "completed"}:
        errors.append(f"{prefix}.status must be not_run or completed")
    if completed and status != "completed":
        errors.append(f"{prefix} must be completed when the bundle is completed")
    if not completed:
        if status == "completed":
            errors.append(f"{prefix} cannot be completed while the bundle is not_run")
        for field in ("traceId", "startedAt", "finishedAt", "artifacts"):
            if field in drill and drill[field] not in (None, {}, []):
                errors.append(f"{prefix}.{field} must be empty in a not_run bundle")
        return

    trace = drill.get("traceId")
    if not isinstance(trace, str) or not trace.strip():
        errors.append(f"{prefix}.traceId is required")
    for field in ("startedAt", "finishedAt"):
        if not isinstance(drill.get(field), str) or not drill[field].strip():
            errors.append(f"{prefix}.{field} is required")
    for field, seen in (("eventId", "_events"), ("jobId", "_jobs"), ("idempotencyKey", "_keys")):
        value = drill.get(field)
        if not isinstance(value, str) or not value.strip():
            errors.append(f"{prefix}.{field} is required")

    artifacts = drill.get("artifacts")
    if not isinstance(artifacts, dict):
        errors.append(f"{prefix}.artifacts must be a mapping")
    else:
        for kind in ARTIFACT_KINDS:
            paths = artifacts.get(kind)
            if not isinstance(paths, list) or not paths or not all(isinstance(p, str) and p for p in paths):
                errors.append(f"{prefix}.artifacts.{kind} must be a non-empty list of paths")
                continue
            if not verify:
                continue
            for rel in paths:
                path = root / rel
                if not path.is_file():
                    errors.append(f"{prefix}.artifacts.{kind} is missing: {rel}")
                    continue
                if trace and trace not in path.read_text(encoding="utf-8", errors="replace"):
                    errors.append(f"{prefix}.artifact {rel} does not reference trace {trace}")

    obs = drill.get("observed") or {}
    if not isinstance(obs, dict):
        errors.append(f"{prefix}.observed must be a mapping")
        return
    if drill_id in {"ha3n_install", "single_node_failure"}:
        topo = profile.get("topology") or {}
        for key, minimum in (("availabilityZones", 3), ("controlPlaneReplicas", 3), ("workerNodes", 5)):
            value = obs.get(key)
            if not isinstance(value, int) or isinstance(value, bool) or value < minimum:
                errors.append(f"{prefix}.observed.{key} must be >= {minimum} (profile topology)")
        if obs.get("externalBacking") is not True:
            errors.append(f"{prefix}.observed.externalBacking must be true")
    if drill_id == "single_node_failure":
        if obs.get("quorumSurvived") is not True:
            errors.append(f"{prefix}.observed.quorumSurvived must be true")
        classes = obs.get("failedComponentClasses")
        if not isinstance(classes, list) or not {"control-plane", "backing"}.issubset(set(classes or [])):
            errors.append(f"{prefix} must record a control-plane and a backing node failure")
    if drill_id == "rto_rpo":
        rto = profile.get("rtoRpo") or {}
        for key, budget_key in (("rtoSeconds", "rtoBudgetSeconds"), ("rpoSeconds", "rpoBudgetSeconds")):
            value, budget = obs.get(key), rto.get(budget_key)
            if not isinstance(value, (int, float)) or isinstance(value, bool) or value < 0:
                errors.append(f"{prefix}.observed.{key} must be a non-negative number")
            elif not isinstance(budget, int) or value > budget:
                errors.append(f"{prefix}.observed.{key} exceeds {budget_key}={budget}")
        if obs.get("committedRowsSurvived") is not True:
            errors.append(f"{prefix}.observed.committedRowsSurvived must be true")
    if drill_id == "promotion_rollback":
        if obs.get("rollbackSucceeded") is not True:
            errors.append(f"{prefix}.observed.rollbackSucceeded must be true")
        if obs.get("withinRtoBudget") is not True:
            errors.append(f"{prefix}.observed.withinRtoBudget must be true")
        if obs.get("witnessedBy") in (None, "", [], {}):
            errors.append(f"{prefix}.observed.witnessedBy is required (rollback cannot self-certify)")


def validate_bundle(bundle: dict[str, Any], profile: dict[str, Any], root: Path | None = None,
                    verify_artifacts: bool = False) -> list[str]:
    errors = validate_profile(profile)
    root = root or repo_root()
    if bundle.get("schemaVersion") != EVIDENCE_SCHEMA:
        errors.append("unsupported evidence schemaVersion")
    status = bundle.get("status")
    if status not in {"not_run", "completed"}:
        errors.append("evidence status must be not_run or completed")
    completed = status == "completed"

    env = bundle.get("environment") or {}
    if env.get("level") not in ENV_LEVELS:
        errors.append("environment.level must be lab, functional or production")
    if not isinstance(env.get("productionAuthorized"), bool):
        errors.append("environment.productionAuthorized must be a boolean")
    if not isinstance(env.get("functionalTest"), bool):
        errors.append("environment.functionalTest must be a boolean")
    if not isinstance(env.get("approvedSlo"), bool):
        errors.append("environment.approvedSlo must be a boolean")
    if completed:
        if env.get("level") != "production" or not env.get("productionAuthorized") or env.get("functionalTest"):
            errors.append("a completed HA drill cannot be graded production from lab/functional evidence")
        if not env.get("approvedSlo"):
            errors.append("a completed HA drill requires the approved SLO")

    drills = bundle.get("drills")
    if not isinstance(drills, dict):
        errors.append("drills must be a mapping")
        return errors
    missing = set(DRILL_IDS) - set(drills)
    if missing:
        errors.append(f"drills missing required ids: {sorted(missing)}")
    seen_ids: set[str] = set()
    seen_keys: set[str] = set()
    for drill_id in DRILL_IDS:
        drill = drills.get(drill_id)
        _validate_drill(drill_id, drill, completed, profile, root, verify_artifacts, errors)
        if not isinstance(drill, dict) or not completed:
            continue
        for field, seen in (("eventId", seen_ids), ("idempotencyKey", seen_keys)):
            value = drill.get(field)
            if value in seen:
                errors.append(f"{drill_id}.{field} is reused across drills")
            seen.add(value)
    return errors


def grade(bundle: dict[str, Any], profile: dict[str, Any], root: Path | None = None,
          verify_artifacts: bool = False) -> str:
    if validate_bundle(bundle, profile, root, verify_artifacts):
        return "INVALID"
    return "NOT_RUN" if bundle.get("status") == "not_run" else "PRODUCTION"


def render_report(grade_value: str) -> str:
    return "\n".join([
        "# HARD-002 HA drill acceptance evidence",
        "",
        f"- Grade: `{grade_value}`",
        "- Drills: 2.6 HA3N install + single-node failure, 2.7 RTO/RPO, 2.8 promotion rollback",
        "",
        "Structural validation only: the validator does not contact a cluster, replay SQL, "
        "or authenticate artifacts beyond referencing trace IDs. `NOT_RUN` and `INVALID` "
        "cannot close HARD-002. The 2026-11-14 RTO/RPO drill is functional, not a production "
        "SLO certificate. `productionAuthorized` remains false until a real production HA "
        "drill is executed and witnessed.",
        "",
    ])


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate a HARD-002 HA drill evidence bundle")
    parser.add_argument("--profile", required=True, type=Path)
    parser.add_argument("--evidence", required=True, type=Path)
    parser.add_argument("--verify-artifacts", action="store_true")
    parser.add_argument("--report", type=Path, help="write a markdown acceptance report")
    args = parser.parse_args(argv)
    profile, bundle = load_yaml(args.profile), load_yaml(args.evidence)
    grade_value = grade(bundle, profile, repo_root(), args.verify_artifacts)
    for error in validate_bundle(bundle, profile, repo_root(), args.verify_artifacts):
        print(f"ERROR: {error}")
    print(f"grade: {grade_value}")
    if args.report:
        args.report.write_text(render_report(grade_value), encoding="utf-8")
    return 0 if grade_value != "INVALID" else 1


if __name__ == "__main__":
    raise SystemExit(main())
