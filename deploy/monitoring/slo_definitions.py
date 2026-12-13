"""Load, validate and evaluate the committed HNB SLO definitions.

The module is deliberately dependency-light (PyYAML is used by callers) and
never contacts Prometheus, PostgreSQL or a cluster. It validates that every
claim in hnb-slos.yaml is either grounded in a committed signal or explicitly
marked as blocked/drill-only, and provides the error-budget arithmetic used by
the static gate.
"""
from __future__ import annotations

import math
import re
from functools import lru_cache
from pathlib import Path

WINDOW_RE = re.compile(r"^(\d+)([mhd])$")
UNIT_SECONDS = {"m": 60, "h": 3600, "d": 86400}
REQUIRED_IDS = {
    "api-availability",
    "operation-success",
    "provider-latency",
    "alert-delivery",
    "restore-rto",
}
VALID_BACKENDS = {"prometheus", "postgresql", "drill"}
VALID_READINESS = {"available", "blocked", "drill-only"}


def repo_root(here: Path | None = None) -> Path:
    return (here or Path(__file__).resolve().parent).parents[1]


@lru_cache(maxsize=2)
def _corpus(root: str, kind: str) -> str:
    """Cache committed source text; grounding is read-only and repeated by tests."""
    base = Path(root)
    if kind == "sql":
        files = sorted((base / "database" / "postgresql" / "migrations").glob("*.sql"))
    else:
        files = [
            path
            for folder in ("cmd", "pkg")
            for path in (base / folder).rglob("*.go")
            if "node_modules" not in path.parts
        ]
    return "\n".join(path.read_text(encoding="utf-8", errors="replace") for path in files)


def window_seconds(value: object) -> int:
    if not isinstance(value, str):
        return 0
    match = WINDOW_RE.fullmatch(value.strip())
    if not match:
        return 0
    return int(match.group(1)) * UNIT_SECONDS[match.group(2)]


def error_budget_minutes(slo: dict) -> float:
    """Allowed bad minutes in the SLO window; zero when not computable."""
    if slo.get("sli", {}).get("type") != "ratio":
        return 0.0
    objective = slo["sli"].get("objectivePercent", 0)
    if not isinstance(objective, (int, float)) or not 0 < objective <= 100:
        return 0.0
    return window_seconds(slo["sli"].get("window")) * (1 - objective / 100) / 60


def evaluate_ratio(slo: dict, good: int, total: int) -> dict:
    """Compute observed ratio and budget burn for one window sample.

    A missing or invalid denominator is Unknown, never a healthy/zero value.
    """
    budget_ratio = 1 - slo["sli"]["objectivePercent"] / 100
    if total <= 0 or good < 0 or good > total or budget_ratio <= 0:
        return {"status": "unknown", "ratio": None, "budgetBurn": None}
    ratio = good / total
    bad_ratio = 1 - ratio
    burn = bad_ratio / budget_ratio
    return {
        # Hitting the budget exactly is still within the objective; only burn > 1
        # means the budget is exhausted.
        "status": "breached" if burn > 1 + 1e-12 else "ok",
        "ratio": ratio,
        "budgetBurn": burn,
    }


def _signals_in_query(slo: dict, errors: list[str]) -> None:
    query = slo.get("sli", {}).get("query", "")
    evidence = slo.get("evidence", {})
    if not isinstance(query, str) or not query.strip():
        errors.append(f"{slo.get('id')}: empty SLI query")
        return
    for signal in evidence.get("requiredSignals", []) or []:
        if not isinstance(signal, str):
            errors.append(f"{slo.get('id')}: required signal is not a string")
            continue
        # PG signals are table.column; SQL uses aliases, so both parts must be
        # present but need not be adjacent.
        parts = signal.split(".") if "." in signal else [signal]
        if not all(re.search(rf"\b{re.escape(part)}\b", query) for part in parts):
            errors.append(f"{slo.get('id')}: required signal {signal!r} absent from SLI query")


def _grounding(slo: dict, root: Path, migration_sql: str, go_text: str, errors: list[str]) -> None:
    evidence = slo.get("evidence", {})
    backend = evidence.get("backend")
    if backend == "postgresql":
        for signal in evidence.get("requiredSignals", []) or []:
            if "." not in signal:
                errors.append(f"{slo.get('id')}: PG signal {signal!r} must be table.column")
                continue
            table, column = signal.split(".", 1)
            if not re.search(rf"\b{re.escape(table)}\b", migration_sql):
                errors.append(f"{slo.get('id')}: table {table!r} absent from migrations")
            if not re.search(rf"\b{re.escape(column)}\b", migration_sql):
                errors.append(f"{slo.get('id')}: column {column!r} absent from migrations")
    elif backend == "prometheus":
        for signal in evidence.get("requiredSignals", []) or []:
            if evidence.get("readiness") == "available" and signal not in go_text:
                errors.append(
                    f"{slo.get('id')}: signal {signal!r} marked available but not emitted in this repository"
                )
    elif backend == "drill":
        artifact = evidence.get("artifact", "")
        if not artifact or not (root / artifact).is_file():
            errors.append(f"{slo.get('id')}: drill artifact missing: {artifact!r}")


def validate_document(doc: dict, root: Path | None = None) -> list[str]:
    """Return a list of validation errors; an empty list means the gate passes."""
    root = root or repo_root()
    errors: list[str] = []
    if doc.get("schemaVersion") != "hnb.slo/v1":
        errors.append("unsupported schemaVersion")
    if doc.get("status") not in {"proposed", "approved"}:
        errors.append("document status must be proposed or approved")

    approval = doc.get("approval") or {}
    if doc.get("status") == "approved" and approval.get("state") != "approved":
        errors.append("status approved requires approval.state=approved")
    if not approval.get("reference"):
        errors.append("approval.reference missing")

    conventions = doc.get("conventions") or {}
    if conventions.get("missingEvidence") != "unknown":
        errors.append("conventions.missingEvidence must be unknown")
    if window_seconds(conventions.get("window")) <= 0:
        errors.append("conventions.window invalid")

    slos = doc.get("slos") or []
    ids = [s.get("id") for s in slos]
    if len(ids) != len(set(ids)):
        errors.append("duplicate SLO id")
    missing = REQUIRED_IDS - set(ids)
    if missing:
        errors.append(f"missing required SLOs: {sorted(missing)}")

    migration_sql = _corpus(str(root), "sql")
    go_text = _corpus(str(root), "go")

    for slo in slos:
        sid = slo.get("id", "<unknown>")
        sli = slo.get("sli") or {}
        evidence = slo.get("evidence") or {}
        budget = slo.get("errorBudget") or {}
        sli_type = sli.get("type")
        if evidence.get("backend") not in VALID_BACKENDS:
            errors.append(f"{sid}: invalid evidence backend")
        if evidence.get("readiness") not in VALID_READINESS:
            errors.append(f"{sid}: invalid evidence readiness")
        if evidence.get("onMissing") != "unknown":
            errors.append(f"{sid}: onMissing must be unknown")
        if evidence.get("readiness") != "available" and not str(evidence.get("gap", "")).strip():
            errors.append(f"{sid}: blocked/drill-only SLO needs an explicit gap")
        if not (root / str(slo.get("runbook", ""))).is_file():
            errors.append(f"{sid}: runbook missing")
        _signals_in_query(slo, errors)
        _grounding(slo, root, migration_sql, go_text, errors)

        if sli_type == "ratio":
            objective = sli.get("objectivePercent")
            if not isinstance(objective, (int, float)) or not 0 < objective <= 100:
                errors.append(f"{sid}: objectivePercent out of range")
                continue
            if window_seconds(sli.get("window")) <= 0:
                errors.append(f"{sid}: invalid ratio window")
            allowed = 1 - objective / 100
            if not math.isclose(budget.get("allowedBadRatio", -1), allowed, abs_tol=1e-9):
                errors.append(f"{sid}: allowedBadRatio disagrees with objectivePercent")
            if budget.get("type") != "ratio":
                errors.append(f"{sid}: ratio SLI needs ratio error budget")
            burn = slo.get("burnRate") or {}
            window = window_seconds(sli.get("window"))
            for name in ("short", "long"):
                part = burn.get(name) or {}
                if window_seconds(part.get("window")) <= 0 or not isinstance(part.get("multiplier"), (int, float)):
                    errors.append(f"{sid}: invalid burnRate.{name}")
                    continue
                consumed = part["multiplier"] * window_seconds(part["window"]) / window
                if consumed > (burn.get("maxBudgetFraction", 0) + 1e-9):
                    errors.append(f"{sid}: burnRate.{name} consumes too much budget")
            if not isinstance(burn.get("minEvents"), int) or burn["minEvents"] <= 0:
                errors.append(f"{sid}: burnRate.minEvents must be positive")
        elif sli_type == "event":
            if not isinstance(sli.get("objectiveSeconds"), (int, float)) or sli["objectiveSeconds"] <= 0:
                errors.append(f"{sid}: objectiveSeconds invalid")
            if budget.get("type") != "event" or budget.get("allowedMisses") != 0:
                errors.append(f"{sid}: event SLO must allow zero misses")
            if "burnRate" in slo:
                errors.append(f"{sid}: event SLO must not claim a burn-rate policy")
        else:
            errors.append(f"{sid}: invalid SLI type {sli_type!r}")

    return errors
