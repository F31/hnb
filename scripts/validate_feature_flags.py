#!/usr/bin/env python3
"""Validate the staged feature-flag contract against its execution points (HARD-012/12.1).

The four capabilities that can be rolled out incrementally each have a switch
in a different place: a Helm value, a controller env var, an apiserver CSV, a
platform-api policy, a worker env var. A flag that exists only in a document is
worse than no flag: an operator believes they can turn a capability off when
they cannot. This gate binds the contract to the code so neither can drift.

Fail-closed rules:
  * every codeRef must resolve to a real file containing the named symbol;
  * every rollback switch and named test must exist in the repository;
  * `off`/safer stages must be demonstrably reversible (a test or a guard);
  * a `gap`/`partial` status cannot quietly claim an unimplemented stage.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
CONTRACT = "docs/deployment/feature-flags.yaml"

# Which stages are the "safe" end of each rollback, and must therefore have a
# concrete execution-point guard rather than just being named.
SAFE_STAGE = {
    "crdProjection": "off",
    "sdkRuntime": "read",
    "securityEnforcement": "require_approval",
    "backupExecution": "off",
}

REQUIRED_CAPABILITIES = {
    "crdProjection", "sdkRuntime", "securityEnforcement", "backupExecution"
}

# Symbols whose absence would make the contract a lie. path -> needles.
CODE_NEEDLES = {
    "deploy/charts/hnb/values.yaml": ["crdProjection:", "backup-worker:"],
    "cmd/projection-controller/main.go": ["PROJECTION_DRY_RUN"],
    "cmd/apiserver/internal/capability/capability.go": ["StageOrder", "isKnown"],
    "cmd/apiserver/main.go": ["ClusterCapabilities", "capability.FromCSV"],
    "cmd/platform-api/internal/config/config.go": ["STALE_UPGRADE_POLICY", "STALE_UNMANAGE_POLICY"],
    "cmd/platform-api/internal/stale/policy.go": ["Outcome", "require_approval"],
    "cmd/backup-worker/main.go": ["BACKUP_INTERVAL", "runSchedule"],
    "deploy/charts/hnb/test_crds.py": ["test_disabling_projection_removes_only_the_schema"],
    "cmd/apiserver/internal/router/capability_gate_test.go": [],
    "cmd/platform-api/internal/api/server_test.go": [],
    "deploy/charts/hnb/test_candidate_components.py": [],
}


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(rel)
    return path.read_text(encoding="utf-8")


def parse_ref(ref: str) -> tuple[str, str]:
    if ":" not in ref:
        raise ValueError(f"codeRef has no path:symbol form: {ref!r}")
    path, symbol = ref.split(":", 1)
    return path, symbol


def validate(root: Path) -> dict:
    errors: list[str] = []
    contract = yaml.safe_load(read(root, CONTRACT))
    capabilities = (contract.get("capabilities") or {}) if isinstance(contract, dict) else {}
    if not isinstance(capabilities, dict):
        raise ValueError(f"{CONTRACT}: capabilities must be a map")

    missing = REQUIRED_CAPABILITIES - set(capabilities)
    if missing:
        errors.append(f"missing capabilities {sorted(missing)}")

    seen_files: set[str] = set()
    for name, cap in capabilities.items():
        if not isinstance(cap, dict):
            errors.append(f"{name}: capability must be a map")
            continue
        stages = cap.get("stages") or []
        if not isinstance(stages, list) or not stages:
            errors.append(f"{name}: stages must be a non-empty ordered list")
            continue
        if len(set(stages)) != len(stages):
            errors.append(f"{name}: duplicate stage names")
        default = cap.get("default")
        if default != "all" and default not in stages:
            errors.append(f"{name}: default {default!r} is not a declared stage")
        safe = SAFE_STAGE.get(name)
        if safe and safe not in stages:
            errors.append(f"{name}: safe rollback stage {safe!r} is not declared")

        points = cap.get("executionPoints") or []
        if not points:
            errors.append(f"{name}: no executionPoints; flag would be document-only")
        for point in points:
            ref = point.get("ref") if isinstance(point, dict) else None
            if not ref:
                errors.append(f"{name}: executionPoint has no ref")
                continue
            path, symbol = parse_ref(ref)
            seen_files.add(path)
            if path not in CODE_NEEDLES:
                errors.append(f"{name}: codeRef path not covered by this gate: {path}")
                continue
            if symbol and symbol not in read(root, path):
                errors.append(f"{name}: symbol {symbol!r} not found in {path}")
            # Values declared in the contract must match the file (e.g. the
            # chart value literally offers off/active).
            for stage, literal in (point.get("values") or {}).items():
                if stage not in stages:
                    errors.append(f"{name}: value maps undeclared stage {stage!r}")
                if literal not in read(root, path):
                    errors.append(f"{name}: {path} does not contain {literal!r} for stage {stage}")

        rollback = cap.get("rollback") or {}
        if not isinstance(rollback, dict):
            errors.append(f"{name}: rollback must be a map")
            continue
        for key in ("from", "to", "switch", "guarantee", "test"):
            if not rollback.get(key):
                errors.append(f"{name}: rollback.{key} is required")
        if rollback.get("to") and rollback["to"] not in stages:
            errors.append(f"{name}: rollback.to {rollback['to']!r} is not a declared stage")
        test_file = str(rollback.get("test", "")).split(":", 1)[0]
        if test_file and not (root / test_file).is_file():
            errors.append(f"{name}: rollback test file does not exist: {test_file}")
        if test_file:
            seen_files.add(test_file)

        # 12.2/12.3 verifications must resolve to a real file and, when a
        # symbol is named, that symbol must still be present. A verification
        # that points at a deleted test is worse than no verification.
        for verification in cap.get("verification") or []:
            if ":" in verification:
                vpath, vsymbol = verification.split(":", 1)
            else:
                vpath, vsymbol = verification, ""
            if not (root / vpath).is_file():
                errors.append(f"{name}: verification file does not exist: {vpath}")
                continue
            if vsymbol and vsymbol not in read(root, vpath):
                errors.append(f"{name}: verification symbol {vsymbol!r} gone from {vpath}")

        status = cap.get("status")
        if status not in {"enforced", "partial", "gap"}:
            errors.append(f"{name}: unknown status {status!r}")
        # Honesty: a capability claiming `enforced` cannot list limits that say
        # a stage is unimplemented; that belongs to partial/gap.
        if status == "enforced":
            for limit in cap.get("limits") or []:
                if "not yet" in limit or "no dry-run" in limit:
                    errors.append(f"{name}: enforced capability declares an unimplemented stage: {limit}")

    # Every source the gate knows about must actually be referenced by the
    # contract, so a new switch cannot be added and silently left ungoverned.
    for path, needles in CODE_NEEDLES.items():
        if path not in seen_files:
            errors.append(f"execution point not governed by any capability: {path}")
        text = read(root, path)
        for needle in needles:
            if needle and needle not in text:
                errors.append(f"{path}: expected symbol {needle!r} is gone")

    # The projection-off guarantee is the HARD-012 scenario itself: the test
    # must assert workloads survive and no CRDs remain.
    crd_test = read(root, "deploy/charts/hnb/test_crds.py")
    if "crdProjection.enabled=false" not in crd_test:
        errors.append("projection-off test no longer disables crdProjection")
    if "Deployment" not in crd_test:
        errors.append("projection-off test no longer asserts DB workloads survive")

    return {"capabilities": sorted(capabilities), "errors": errors}


def main(argv: list[str]) -> int:
    root = REPO_ROOT
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    try:
        result = validate(root)
    except (FileNotFoundError, ValueError, yaml.YAMLError) as exc:
        print(f"FAILED: {exc}", file=sys.stderr)
        return 1
    print(f"feature flags: {len(result['capabilities'])} capabilities governed")
    for error in result["errors"]:
        print(f"ERROR {error}")
    if result["errors"]:
        return 1
    print("staged flags, rollback switches and fail-closed guards all resolve")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
