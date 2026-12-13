#!/usr/bin/env python3
"""Validate that conformance renewal automation is wired end to end (HARD-011/11.5).

A conformance qualification can lapse silently unless three independently
editable pieces stay in agreement:

  * `internal/conformance/renewal.go` exposes the state metrics and the reason
    codes, and its sweeper must downgrade expired rows through the store;
  * `deploy/monitoring/hnb-alerts.yaml` must alert on exactly those states, with
    a severity and a runbook, or the metric has no operator-visible consequence;
  * `deploy/monitoring/hnb-servicemonitors.yaml` must scrape the process that
    exposes the metrics, otherwise the alert is a dead rule;
  * `main.go` must actually start the sweeper, and the store gate must fail
    closed, or the whole thing is dead code that reads like a control.

Every disagreement is an error. A source this validator cannot parse fails
loudly rather than being skipped.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

RENEWAL = "cmd/platform-api/internal/conformance/renewal.go"
MAIN = "cmd/platform-api/main.go"
STORE_CONFORMANCE = "cmd/platform-api/internal/store/conformance.go"
ALERTS = "deploy/monitoring/hnb-alerts.yaml"
SERVICEMONITORS = "deploy/monitoring/hnb-servicemonitors.yaml"

EXPECTED_STATES = {"current", "renewal_due", "expired", "drift"}
EXPECTED_ALERTS = {
    "HNBConformanceRenewalDue": ("renewal_due", "info"),
    "HNBConformanceExpired": ("expired", "warning"),
    "HNBConformanceIdentityDrift": ("drift", "critical"),
}
EXPECTED_REASONS = {
    "CONFORMANCE_RENEWAL_DUE",
    "CONFORMANCE_EXPIRED",
    "CONFORMANCE_IDENTITY_DRIFT",
}
METRIC = "hnb_conformance_state"


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(rel)
    return path.read_text(encoding="utf-8")


def require(match: object, rel: str, what: str):
    if match is None:
        raise ValueError(f"{rel}: cannot parse {what}")
    return match


def go_string_set(text: str, const_prefix: str) -> set[str]:
    """Collect string literals of Go constants whose name starts with prefix."""
    values: set[str] = set()
    for name, value in re.findall(r'(\w+)\s*=\s*"([^"]+)"', text):
        if name.startswith(const_prefix):
            values.add(value)
    return values


def parse_alerts(text: str) -> dict[str, dict[str, str]]:
    alerts: dict[str, dict[str, str]] = {}
    for block in re.findall(r"-\s+alert:\s*(\S+)([\s\S]*?)(?=\n\s*- alert:|\Z)", text):
        name, body = block
        expr = re.search(r"expr:\s*(.+)", body)
        severity = re.search(r"severity:\s*(\S+)", body)
        runbook = re.search(r"runbook_url:\s*(\S+)", body)
        alerts[name] = {
            "expr": expr.group(1).strip() if expr else "",
            "severity": severity.group(1) if severity else "",
            "runbook": runbook.group(1) if runbook else "",
        }
    return alerts


def validate(root: Path) -> dict:
    errors: list[str] = []
    renewal = read(root, RENEWAL)
    main = read(root, MAIN)
    store = read(root, STORE_CONFORMANCE)
    alerts_text = read(root, ALERTS)
    monitors = read(root, SERVICEMONITORS)

    # 1. The metric name must be doppelganger-free: alert exprs reference one
    #    gauge, exported from exactly one place with one spelling.
    if renewal.count(f'Name: "{METRIC}"') != 1:
        errors.append(f"{RENEWAL}: expected exactly one export of {METRIC}")
    if "promhttp.Handler()" not in read(root, "cmd/platform-api/internal/api/server.go"):
        errors.append("platform-api does not serve /metrics")

    # 2. State constants in Go are the authority; each expected state must be
    #    declared as a State* constant and covered by an alert or explicitly
    #    documented as the healthy baseline.
    states = go_string_set(renewal, "State")
    missing_states = EXPECTED_STATES - states
    if missing_states:
        errors.append(f"{RENEWAL}: missing state constants {sorted(missing_states)}")

    reasons = go_string_set(renewal, "Reason")
    missing_reasons = EXPECTED_REASONS - reasons
    if missing_reasons:
        errors.append(f"{RENEWAL}: missing reason codes {sorted(missing_reasons)}")

    alerts = parse_alerts(alerts_text)
    for name, (state, severity) in EXPECTED_ALERTS.items():
        rule = alerts.get(name)
        if rule is None:
            errors.append(f"{ALERTS}: missing alert {name}")
            continue
        if state not in rule["expr"] or METRIC not in rule["expr"]:
            errors.append(f"{ALERTS}: {name} expr must use {METRIC} with state={state}")
        if rule["severity"] != severity:
            errors.append(f"{ALERTS}: {name} severity {rule['severity']!r} != {severity!r}")
        if not rule["runbook"].startswith("/runbooks/"):
            errors.append(f"{ALERTS}: {name} has no runbook link")
    alert_states = set(re.findall(r'state="([a-z_]+)"', alerts_text))
    unexpected = alert_states - EXPECTED_STATES
    if unexpected:
        errors.append(f"{ALERTS}: alerts reference unknown states {sorted(unexpected)}")

    # 3. The process exporting the metric must be scraped. A typo in the
    #    selector silently turns every alert above into a dead rule.
    if "app.kubernetes.io/name: platform-api" not in monitors:
        errors.append(f"{SERVICEMONITORS}: no scrape target for platform-api")
    if "release: hnb-observability" not in monitors:
        errors.append(f"{SERVICEMONITORS}: selector release drifted")

    # 4. The sweeper must be started and must downgrade expired rows. A sweeper
    #    that only logs would leave conformance_level=production_ready in the DB.
    if "NewRenewer(" not in main or ".Run(renewalCtx)" not in main:
        errors.append(f"{MAIN}: conformance renewal sweeper is not started")
    if "r.store.ExpireConformance(ctx)" not in renewal:
        errors.append(f"{RENEWAL}: sweep does not call ExpireConformance")

    # 5. The store gate must fail closed. The old implementation returned nil
    #    on every branch, so a manufacturing-style audit of the source is the
    #    only way to catch a regression to that shape.
    gate = require(
        re.search(r"func \(s \*PGStore\) CheckProviderConformance\([\s\S]*?\n\}", store),
        STORE_CONFORMANCE,
        "CheckProviderConformance",
    ).group(0)
    if "ErrConformanceNotQualified" not in gate:
        errors.append(f"{STORE_CONFORMANCE}: CheckProviderConformance never rejects")
    if "ConformanceReportMatches(manifest)" not in gate:
        errors.append(f"{STORE_CONFORMANCE}: CheckProviderConformance ignores identity drift")

    return {
        "metric": METRIC,
        "states": sorted(states & EXPECTED_STATES),
        "alerts": sorted(name for name in alerts if name in EXPECTED_ALERTS),
        "errors": errors,
    }


def main(argv: list[str]) -> int:
    root = REPO_ROOT
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    try:
        result = validate(root)
    except (FileNotFoundError, ValueError) as exc:
        print(f"FAILED: {exc}", file=sys.stderr)
        return 1
    print(
        f"conformance alerting: {len(result['states'])} states, "
        f"{len(result['alerts'])} alerts on {result['metric']}"
    )
    for error in result["errors"]:
        print(f"ERROR {error}")
    if result["errors"]:
        return 1
    print("conformance expiry, renewal and drift are automated and alertable")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
