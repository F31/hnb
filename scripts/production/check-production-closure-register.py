#!/usr/bin/env python3
"""Validate the production closure register against the OpenSpec requirement IDs."""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

import yaml

STATUSES = {"functional", "partial", "blocked", "done"}
LEVELS = {"lab", "functional", "production"}
REQUIRED = {"id", "capability", "status", "owner", "gate", "evidence", "blockers"}


def fail(message: str) -> int:
    print(f"FAIL: {message}", file=sys.stderr)
    return 1


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--register", default="docs/acceptance/production-closure-register.yaml")
    parser.add_argument("--spec", default="openspec/changes/close-production-lifecycle-gaps/specs/production-lifecycle-closure/spec.md")
    parser.add_argument("--root", default=".")
    args = parser.parse_args()

    root = Path(args.root).resolve()
    register_path = root / args.register
    spec_path = root / args.spec
    try:
        register = yaml.safe_load(register_path.read_text())
    except Exception as exc:
        return fail(f"cannot read register: {exc}")
    try:
        spec = spec_path.read_text()
    except Exception as exc:
        return fail(f"cannot read spec: {exc}")

    if register.get("schemaVersion") != "production-closure/v1":
        return fail("schemaVersion must be production-closure/v1")
    if register.get("change") != "close-production-lifecycle-gaps":
        return fail("change must be close-production-lifecycle-gaps")
    if not register.get("updatedAt"):
        return fail("updatedAt is required")

    spec_ids = set(re.findall(r"^### Requirement: \[(PLC-\d{3})\]", spec, re.MULTILINE))
    if not spec_ids:
        return fail("no PLC requirement IDs found in spec")
    entries = register.get("requirements")
    if not isinstance(entries, list):
        return fail("requirements must be a list")

    seen = set()
    errors = []
    for index, entry in enumerate(entries, 1):
        if not isinstance(entry, dict):
            errors.append(f"entry {index} must be a mapping")
            continue
        missing = REQUIRED - set(entry)
        if missing:
            errors.append(f"entry {index} missing fields: {sorted(missing)}")
            continue
        rid = entry["id"]
        if rid in seen:
            errors.append(f"duplicate requirement {rid}")
        seen.add(rid)
        if rid not in spec_ids:
            errors.append(f"unknown requirement {rid}")
        if entry["status"] not in STATUSES:
            errors.append(f"{rid}: invalid status {entry['status']}")
        if not entry["owner"]:
            errors.append(f"{rid}: owner is empty")
        if not entry["gate"]:
            errors.append(f"{rid}: gate is empty")
        if entry["status"] == "blocked" and not entry["blockers"]:
            errors.append(f"{rid}: blocked requires blockers")
        evidence = entry["evidence"]
        if not isinstance(evidence, list):
            errors.append(f"{rid}: evidence must be a list")
            evidence = []
        for item in evidence:
            if not isinstance(item, dict):
                errors.append(f"{rid}: evidence item must be a mapping")
                continue
            if item.get("level") not in LEVELS:
                errors.append(f"{rid}: invalid evidence level {item.get('level')}")
            report = item.get("report")
            if report and not (root / report).is_file():
                errors.append(f"{rid}: evidence report does not exist: {report}")
        if entry["status"] == "done":
            production = [e for e in evidence if isinstance(e, dict) and e.get("level") == "production" and e.get("report")]
            if not production:
                errors.append(f"{rid}: done requires production evidence with report")

    for rid in sorted(spec_ids - seen):
        errors.append(f"missing register entry for {rid}")

    if errors:
        for error in errors:
            print(f"FAIL: {error}", file=sys.stderr)
        return 1
    counts = {status: sum(1 for e in entries if e["status"] == status) for status in STATUSES}
    print(f"production closure register valid: {len(entries)} requirements; {counts}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
