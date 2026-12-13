"""Load, validate and render the committed HNB burn-rate alert definitions.

This module never contacts Prometheus, PostgreSQL or a cluster. It checks that
hnb-burnrate-alerts.yaml stays derivable from hnb-slos.yaml (windows,
multipliers, services, budgets, runbooks and signal grounding), and renders the
PrometheusRule manifest for the prometheus-backed subset.

The evaluator helper applies the same strict ">" threshold as the committed
expressions and keeps Unknown distinct from inactive/healthy.
"""
from __future__ import annotations

import re
from pathlib import Path

WINDOW_RE = re.compile(r"^(\d+)([mhd])$")
UNIT_SECONDS = {"m": 60, "h": 3600, "d": 86400}
SQL_INTERVAL = {"1h": "interval '1 hour'", "6h": "interval '6 hours'", "30m": "interval '30 minutes'"}
VALID_BACKENDS = {"prometheus", "postgresql"}
VALID_TIERS = {"fast", "slow"}
# Alert tiers are operational names; the SLO definitions call the same windows
# short/long. Keep the translation explicit so a rename cannot silently drift.
TIER_TO_BURN = {"fast": "short", "slow": "long"}
ANNOTATION_FIELDS = ("service", "window", "burnRate", "runbook_url")


def repo_root(here: Path | None = None) -> Path:
    return (here or Path(__file__).resolve().parent).parents[1]


def load_yaml(path: Path) -> dict:
    import yaml  # imported lazily so the pure helpers stay dependency-light

    return yaml.safe_load(path.read_text(encoding="utf-8"))


def window_seconds(value: object) -> int:
    if not isinstance(value, str):
        return 0
    match = WINDOW_RE.fullmatch(value.strip())
    if not match:
        return 0
    return int(match.group(1)) * UNIT_SECONDS[match.group(2)]


def format_number(value: float) -> str:
    return f"{value:.10g}"


def bad_ratio_threshold(slo: dict, multiplier: float) -> float:
    objective = slo["sli"]["objectivePercent"]
    return multiplier * (1 - objective / 100)


def budget_fraction(slo: dict, alert: dict) -> float:
    slo_window = window_seconds(slo["sli"]["window"])
    if slo_window <= 0:
        return 0.0
    return alert["multiplier"] * window_seconds(alert["window"]) / slo_window


def _signals_in_expr(alert: dict, slo: dict, errors: list[str]) -> None:
    expr = alert.get("expr", "")
    if not isinstance(expr, str) or not expr.strip():
        errors.append(f"{alert.get('id')}: empty expr")
        return
    backend = alert.get("backend")
    for signal in slo.get("evidence", {}).get("requiredSignals", []) or []:
        if not isinstance(signal, str):
            errors.append(f"{alert.get('id')}: required signal is not a string")
            continue
        if backend == "postgresql" and "." in signal:
            # SQL uses aliases; both table and column tokens must appear.
            if not all(re.search(rf"\b{re.escape(part)}\b", expr) for part in signal.split(".")):
                errors.append(f"{alert.get('id')}: signal {signal!r} absent from SQL expr")
        elif signal not in expr:
            errors.append(f"{alert.get('id')}: signal {signal!r} absent from expr")


def validate(alerts_doc: dict, slo_doc: dict, root: Path | None = None) -> list[str]:
    """Return validation errors; an empty list means the static gate passes."""
    root = root or repo_root()
    errors: list[str] = []

    if alerts_doc.get("schemaVersion") != "hnb.burnrate-alerts/v1":
        errors.append("unsupported schemaVersion")
    if alerts_doc.get("status") != "proposed":
        errors.append("alert status must be proposed while G0.5 is blocked")
    if alerts_doc.get("sourceSlo") != "hnb-slos.yaml":
        errors.append("sourceSlo must name hnb-slos.yaml")
    if slo_doc.get("status") != "proposed":
        errors.append("SLO document must stay proposed")

    conventions = alerts_doc.get("conventions") or {}
    for key in ("fastTier", "slowTier", "fastSuffix", "slowSuffix", "unknownPolicy", "blockedPolicy"):
        if not str(conventions.get(key, "")).strip():
            errors.append(f"conventions.{key} missing")
    if conventions.get("unknownPolicy", "").lower().find("unknown") < 0:
        errors.append("unknownPolicy must preserve Unknown")

    slos = {s.get("id"): s for s in slo_doc.get("slos", [])}
    runbook = str(alerts_doc.get("runbook", ""))
    if not (root / runbook).is_file():
        errors.append("burn-rate runbook missing")
    else:
        runbook_text = (root / runbook).read_text(encoding="utf-8")
        for sid, slo in slos.items():
            if str(slo.get("runbook", "")) not in runbook_text:
                errors.append(f"{sid}: SLO runbook not linked from burn-rate runbook")

    alerts = alerts_doc.get("alerts") or []
    ids = [a.get("id") for a in alerts]
    if len(ids) != len(set(ids)):
        errors.append("duplicate alert id")
    names = [a.get("alertName") for a in alerts]
    if len(names) != len(set(names)):
        errors.append("duplicate alertName")

    expected: set[str] = set()
    for sid, slo in slos.items():
        if slo.get("sli", {}).get("type") != "ratio":
            continue
        for tier in VALID_TIERS:
            expected.add(f"{sid}-{conventions.get(tier + 'Suffix', tier + '-burn')}")

    if set(ids) != expected:
        errors.append(f"alert ids drift from SLOs: missing={sorted(expected - set(ids))} extra={sorted(set(ids) - expected)}")

    for alert in alerts:
        aid = str(alert.get("id", "<unknown>"))
        slo = slos.get(alert.get("slo"))
        if slo is None:
            errors.append(f"{aid}: unknown SLO reference {alert.get('slo')!r}")
            continue
        if slo.get("sli", {}).get("type") != "ratio":
            errors.append(f"{aid}: event SLO must not have a burn-rate alert")
            continue

        tier = alert.get("tier")
        if tier not in VALID_TIERS:
            errors.append(f"{aid}: invalid tier {tier!r}")
            continue
        burn_key = TIER_TO_BURN[tier]
        part = (slo.get("burnRate") or {}).get(burn_key)
        if not isinstance(part, dict):
            errors.append(f"{aid}: SLO has no burnRate.{burn_key}")
            continue
        if alert.get("window") != part.get("window"):
            errors.append(f"{aid}: window drift from SLO burnRate.{burn_key}")
        if alert.get("multiplier") != part.get("multiplier"):
            errors.append(f"{aid}: multiplier drift from SLO burnRate.{burn_key}")
        if alert.get("service") != slo.get("service"):
            errors.append(f"{aid}: service drift from SLO")
        if alert.get("severity") != conventions.get(tier + "Tier"):
            errors.append(f"{aid}: severity disagrees with tier convention")
        if alert.get("backend") not in VALID_BACKENDS:
            errors.append(f"{aid}: invalid backend")
        if alert.get("backend") != slo.get("evidence", {}).get("backend"):
            errors.append(f"{aid}: backend disagrees with SLO evidence")
        if alert.get("readiness") != slo.get("evidence", {}).get("readiness"):
            errors.append(f"{aid}: readiness disagrees with SLO evidence")
        if alert.get("minEvents") != (slo.get("burnRate") or {}).get("minEvents"):
            errors.append(f"{aid}: minEvents drift from SLO burnRate")

        fraction = budget_fraction(slo, alert)
        if not isinstance(alert.get("budgetFraction"), (int, float)) or abs(alert["budgetFraction"] - fraction) > 1e-9:
            errors.append(f"{aid}: budgetFraction arithmetic drift")
        if fraction > (slo.get("burnRate") or {}).get("maxBudgetFraction", 0) + 1e-9:
            errors.append(f"{aid}: burn window consumes too much budget")

        name = str(alert.get("alertName", ""))
        if not name.startswith("HNB") or not name.endswith(("FastBurn", "SlowBurn")):
            errors.append(f"{aid}: alertName must be HNB*FastBurn/SlowBurn")

        expr = alert.get("expr", "")
        threshold = bad_ratio_threshold(slo, part["multiplier"])
        if format_number(threshold) not in str(expr):
            errors.append(f"{aid}: expr threshold {format_number(threshold)} missing")
        if alert.get("backend") == "prometheus":
            if f"[{alert.get('window')}]" not in str(expr):
                errors.append(f"{aid}: expr does not use the alert window")
        else:
            interval = SQL_INTERVAL.get(str(alert.get("window")))
            if not interval or interval not in str(expr):
                errors.append(f"{aid}: SQL interval for window missing")
        _signals_in_expr(alert, slo, errors)

        annotations = alert.get("annotations") or {}
        for field in ANNOTATION_FIELDS:
            if not str(annotations.get(field, "")).strip():
                errors.append(f"{aid}: annotation {field} missing")
        if annotations.get("service") != alert.get("service"):
            errors.append(f"{aid}: annotation service disagrees with alert")
        if annotations.get("window") != alert.get("window"):
            errors.append(f"{aid}: annotation window disagrees with alert")
        if format_number(part["multiplier"]) not in str(annotations.get("burnRate", "")):
            errors.append(f"{aid}: annotation burnRate disagrees with multiplier")
        if annotations.get("runbook_url") != runbook:
            errors.append(f"{aid}: annotation runbook_url drift")
        if annotations.get("readiness") != alert.get("readiness"):
            errors.append(f"{aid}: annotation readiness drift")
        if alert.get("readiness") != "available" and not str(annotations.get("gap", "")).strip():
            errors.append(f"{aid}: blocked alert needs an explicit gap annotation")

    return errors


def evaluate_alert(alert: dict, slo: dict, bad_ratio: float | None, events: int | None) -> str:
    """Return firing / inactive / unknown for one observed window sample."""
    minimum = alert.get("minEvents", 1)
    if bad_ratio is None or events is None or events < minimum:
        return "unknown"
    threshold = bad_ratio_threshold(slo, alert["multiplier"])
    return "firing" if bad_ratio > threshold + 1e-12 else "inactive"


def render_prometheus_rule(alerts_doc: dict) -> str:
    """Render prometheus-backed alerts as a PrometheusRule manifest.

    PostgreSQL-backed alerts are excluded on purpose: Prometheus cannot run
    their SQL, and pretending otherwise would be a false coverage claim.
    """
    import yaml  # lazy import keeps the validator usable without PyYAML

    rules = []
    for alert in alerts_doc.get("alerts", []):
        if alert.get("backend") != "prometheus":
            continue
        rules.append(
            {
                "alert": alert["alertName"],
                "expr": alert["expr"],
                "for": "0s",
                "labels": {
                    "slo": alert["slo"],
                    "service": alert["service"],
                    "tier": alert["tier"],
                    "severity": alert["severity"],
                    "readiness": alert["readiness"],
                },
                "annotations": dict(alert["annotations"]),
            }
        )
    document = {
        "apiVersion": "monitoring.coreos.com/v1",
        "kind": "PrometheusRule",
        "metadata": {
            "name": "hnb-slo-burnrate",
            "labels": {"release": "hnb-observability"},
        },
        "spec": {"groups": [{"name": "hnb-slo-burnrate", "rules": rules}]},
    }
    return yaml.safe_dump(document, sort_keys=False, allow_unicode=True, width=4096)
