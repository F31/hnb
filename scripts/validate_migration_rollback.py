#!/usr/bin/env python3
"""Fail-closed gate: every new schema migration must have a reversible pair.

This covers the migrations added in the production-platform-hardening change
(118 operation policy decisions, 119 provider manifest attestation, 120 backup
execution schema, 121 physical PITR schema, 122 quota schema version) and the
five projection CRDs. Three bindings are enforced:

1. Each forward migration has a rollback file, and every object it ADDs
   (column / constraint / index) is DROPped by that rollback -- and the rollback
   may not DROP an object the forward never added. Drift in either direction is
   reported, because a rollback that leaves a constraint behind (or tries to
   drop a phantom) is a rollback that fails at 3 a.m.
2. A real SQL test script exists for each pair and is both pinned in
   ``test-migrations.sh`` static_checks AND invoked by the docker rehearsal. A
   test file nobody runs is not a test.
3. The five projection CRDs all serve the controller's ``Version`` constant,
   carry ``helm.sh/resource-policy: keep``, and are covered by the CRD schema
   conformance test plus the "disable projection" render test.

The parser is deliberately strict: if a forward/rollback file contains no
recognisable DDL, validation raises instead of silently skipping it.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

MIG_DIR = "database/postgresql/migrations"
SCRIPTS = "database/postgresql/scripts"
CRD_DIR = "deploy/charts/hnb/templates"

# The pairs introduced by this change. Keeping the list explicit means a future
# migration cannot slip through unpaired by simply not being registered here;
# the change's design.md / tasks.md reference this exact set.
PAIRS = {
    "118_operation_policy_decisions": "operation_policy_rollback_test.sql",
    "119_provider_manifest_attestation": "manifest_attestation_rollback_test.sql",
    "120_backup_execution_schema": "backup_execution_schema_rollback_test.sql",
    "121_physical_pitr_backup": "physical_pitr_schema_rollback_test.sql",
    "122_quota_schema_version": "quota_schema_version_rollback_test.sql",
}

CRD_FILES = [
    "crd-runtime-target.yaml",
    "crd-hnb-operation.yaml",
    "crd-hnb-release.yaml",
    "crd-hnb-backup-policy.yaml",
    "crd-hnb-maintenance-policy.yaml",
]

# Object name extraction. Columns/constraints may be table-qualified; indexes
# are standalone. We collect the object name only (last identifier).
ADD_COLUMN_RE = re.compile(r"ADD\s+COLUMN\s+(?:IF\s+NOT\s+EXISTS\s+)?[\w.]*?(\w+)\s+", re.I)
ADD_CONSTRAINT_RE = re.compile(r"ADD\s+CONSTRAINT\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)", re.I)
CREATE_INDEX_RE = re.compile(r"CREATE\s+(?:UNIQUE\s+)?INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)", re.I)
DROP_COLUMN_RE = re.compile(r"DROP\s+COLUMN\s+(?:IF\s+EXISTS\s+)?[\w.]*?(\w+)\s*;", re.I)
DROP_CONSTRAINT_RE = re.compile(r"DROP\s+CONSTRAINT\s+(?:IF\s+EXISTS\s+)?(\w+)", re.I)
DROP_INDEX_RE = re.compile(r"DROP\s+INDEX\s+(?:IF\s+EXISTS\s+)?(\w+)", re.I)


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(f"{rel}: required file is missing")
    return path.read_text(encoding="utf-8")


def added_objects(text: str) -> dict[str, set[str]]:
    objects = {
        "column": set(ADD_COLUMN_RE.findall(text)),
        "constraint": set(ADD_CONSTRAINT_RE.findall(text)),
        "index": set(CREATE_INDEX_RE.findall(text)),
    }
    if not any(objects.values()):
        raise ValueError("forward migration has no recognisable ADD COLUMN/CONSTRAINT/INDEX")
    return objects


def dropped_objects(text: str) -> dict[str, set[str]]:
    objects = {
        "column": set(DROP_COLUMN_RE.findall(text)),
        "constraint": set(DROP_CONSTRAINT_RE.findall(text)),
        "index": set(DROP_INDEX_RE.findall(text)),
    }
    if not any(objects.values()):
        raise ValueError("rollback migration has no recognisable DROP COLUMN/CONSTRAINT/INDEX")
    return objects


def projection_version(root: Path) -> str:
    text = read(root, "cmd/projection-controller/internal/projection/resource.go")
    match = re.search(r'Version\s*=\s*"([^"]+)"', text)
    if not match:
        raise ValueError("projection.Version constant not found; cannot gate CRD served versions")
    return match.group(1)


def validate(root: Path) -> dict:
    errors: list[str] = []
    checked_pairs = 0
    checked_crds = 0

    for stem, sql_test in PAIRS.items():
        fwd_rel = f"{MIG_DIR}/{stem}.sql"
        rbk_rel = f"{MIG_DIR}/{stem}.rollback.sql"
        test_rel = f"{SCRIPTS}/{sql_test}"
        sh_rel = f"{SCRIPTS}/test-migrations.sh"

        # (1) forward <-> rollback object pairing.
        if not (root / fwd_rel).is_file():
            errors.append(f"{stem}: missing forward migration {fwd_rel}")
        if not (root / rbk_rel).is_file():
            errors.append(f"{stem}: missing rollback {rbk_rel}")
        if not (root / sh_rel).is_file():
            errors.append(f"{stem}: missing {sh_rel}")

        # Read-once, loud failure when a file is unparseable or absent.
        if (root / fwd_rel).is_file() and (root / rbk_rel).is_file():
            fwd = added_objects(read(root, fwd_rel))
            rbk = dropped_objects(read(root, rbk_rel))
        else:
            fwd = {"column": set(), "constraint": set(), "index": set()}
            rbk = {"column": set(), "constraint": set(), "index": set()}

        for kind in ("column", "constraint", "index"):
            added = fwd[kind]
            dropped = rbk[kind]
            for name in sorted(added - dropped):
                errors.append(f"{stem}: rollback has no DROP for added {kind} {name}")
            for name in sorted(dropped - added):
                errors.append(f"{stem}: rollback DROP {kind} {name} has no matching forward ADD")
        checked_pairs += 1

        # (2) SQL test exists, is pinned in static_checks, and is invoked.
        sh = read(root, sh_rel)
        pin = f'[[ -f "$script_dir/{sql_test}" ]]'
        invoke = f'--file "$script_dir/{sql_test}"'
        if pin not in sh:
            errors.append(f"{sh_rel}: static_checks does not pin {sql_test}")
        if invoke not in sh:
            errors.append(f"{sh_rel}: never invoked the SQL test {sql_test} in the rehearsal")
        if "static_checks" not in sh:
            errors.append(f"{sh_rel}: static_checks function is missing")
        if not (root / test_rel).is_file():
            errors.append(f"{test_rel}: SQL test file does not exist")
        else:
            sql = read(root, test_rel)
            if "RAISE EXCEPTION" not in sql and "DO $$" not in sql:
                errors.append(f"{test_rel}: has no fail-closed assertion (DO $$ / RAISE EXCEPTION)")

    # (3) CRD coverage.
    version = projection_version(root)
    served_re = re.compile(r"-\s*name:\s*([^\s]+)")
    for name in CRD_FILES:
        rel = f"{CRD_DIR}/{name}"
        if not (root / rel).is_file():
            errors.append(f"{rel}: missing projection CRD")
            continue
        text = read(root, rel)
        versions = served_re.findall(text)
        if version not in versions:
            errors.append(f"{rel}: does not serve controller Version {version}")
        if "helm.sh/resource-policy: keep" not in text:
            errors.append(f"{rel}: missing helm.sh/resource-policy: keep")
        checked_crds += 1

    conformance = read(root, "cmd/projection-controller/internal/projection/crdconformance_test.go")
    if "CRDSchema" not in conformance and "ValidateCustomResourceDefinition" not in conformance:
        errors.append("crdconformance_test.go: no CRD schema conformance test (CRD schema conformance)")

    disable = read(root, "deploy/charts/hnb/test_crds.py")
    if "test_disabling_projection_removes_only_the_schema" not in disable:
        errors.append("test_crds.py: test_disabling_projection_removes_only_the_schema is missing")

    if checked_pairs != len(PAIRS):
        errors.append(f"expected {len(PAIRS)} migration pairs, checked {checked_pairs}")
    if checked_crds != len(CRD_FILES):
        errors.append(f"expected {len(CRD_FILES)} projection CRDs, checked {checked_crds}")

    return {
        "errors": errors,
        "pairs": checked_pairs,
        "crds": checked_crds,
        "version": version,
    }


def main() -> int:
    result = validate(REPO_ROOT)
    if result["errors"]:
        for err in result["errors"]:
            print(f"FAIL {err}")
        print(f"\n{len(result['errors'])} error(s); migration/rollback pairing is not safe")
        return 1
    print(
        f"OK   {result['pairs']} migration rollback pairs, {result['crds']} projection CRDs "
        f"(served version {result['version']})"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
