#!/usr/bin/env python3
"""Validate the deployment-unit catalog against chart values and repository paths."""
import pathlib
import sys
import yaml

ROOT = pathlib.Path(__file__).resolve().parents[1]
CATALOG = ROOT / "deploy/component-units.yaml"
CHARTS = ROOT / "deploy/charts/hnb/charts"
VALUES = ROOT / "deploy/charts/hnb/values.yaml"


def main():
    catalog = yaml.safe_load(CATALOG.read_text())
    values = yaml.safe_load(VALUES.read_text())
    units = catalog.get("units", [])
    errors = []
    ids = set()
    chart_ids = set()
    for unit in units:
        uid = unit.get("id")
        if not uid or uid in ids:
            errors.append(f"invalid or duplicate unit id: {uid}")
            continue
        ids.add(uid)
        if unit.get("kind") not in {"control-plane", "target-agent", "provider", "deprecated-provider", "infrastructure", "tool", "optional-extension", "worker"}:
            errors.append(f"{uid}: invalid kind")
        if unit.get("status") not in {"active", "deprecated"}:
            errors.append(f"{uid}: invalid status")
        if unit.get("chart"):
            if unit["chart"] in chart_ids:
                errors.append(f"{uid}: chart {unit['chart']} assigned more than once")
            chart_ids.add(unit["chart"])
            if not (CHARTS / unit["chart"]).is_dir():
                errors.append(f"{uid}: missing chart {unit['chart']}")
            entry = values.get(unit["chart"], {})
            if unit["status"] == "deprecated" and entry.get("enabled") is not False:
                errors.append(f"{uid}: deprecated chart must be disabled by default")
        if unit.get("binary") and not (ROOT / unit["binary"]).is_dir():
            errors.append(f"{uid}: missing binary directory {unit['binary']}")
        if unit["status"] == "deprecated" and not unit.get("supersededBy"):
            errors.append(f"{uid}: deprecated unit needs supersededBy")
    for chart in CHARTS.iterdir():
        if chart.is_dir() and chart.name not in chart_ids:
            errors.append(f"chart not catalogued: {chart.name}")
    network = next((u for u in units if u.get("id") == "hnb-core-provider"), None)
    if not network or not network.get("drivers"):
        errors.append("hnb-core-provider must declare network drivers")
    roles_by_id = {u.get("id"): u for u in units}
    grouped = set()
    for group in catalog.get("groups", []):
        if group.get("status") not in {"planned", "active", "deprecated"}:
            errors.append(f"{group.get('id')}: invalid group status")
        for role in group.get("roles", []):
            if role not in roles_by_id:
                errors.append(f"{group.get('id')}: unknown role {role}")
            if role in grouped:
                errors.append(f"{role}: assigned to more than one group")
            grouped.add(role)
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"component units: {len(units)} units, {len(chart_ids)} charts, catalog consistent")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
