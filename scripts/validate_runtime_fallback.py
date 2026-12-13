#!/usr/bin/env python3
"""Fail-closed verification of the HARD-012 runtime rollback paths (12.2 / 12.3).

Two guarantees are easy to claim in a feature-flag document and hard to keep in
code:

  12.2  With CRD projection disabled, the DB-only path still works. This is only
        true while the projection subsystem is a *read model*: it never writes
        PostgreSQL and no execution path consumes a projection CRD as a command.
        A single `INSERT INTO` or `CreateOperation` added to the controller would
        silently break the rollback guarantee while every rendering test stays
        green. So the gate scans the source, not the prose.

  12.3  Before enforcement is turned on, the stale-intent policy runs audit-first:
        all four outcomes (allow / require_approval / queued_offline / deny) are
        exercised over HTTP, and a deny writes a `permission_denied` audit row
        before the 403 is returned. Deleting one HTTP case or moving the audit
        call after the writeError would defeat the staged rollout.

The gate is deliberately static and cheap: it binds the two guarantees to stable
source needles and anti-bypass scans. It does NOT claim a live cluster drill;
that is recorded separately in the acceptance docs. A verification that points
at a deleted symbol is worse than no verification, so every needle must exist.

Run:  python3 scripts/validate_runtime_fallback.py [--root DIR] [--json]
Exit: 0 when every invariant holds, 1 otherwise (fail-closed).
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

# (id, task, description) for stable reason codes.
REASON = {
    "PROJ_NO_PG_WRITE_SQL": "12.2",
    "PROJ_NO_PG_EXEC": "12.2",
    "PROJ_NO_COMMAND_CREATION": "12.2",
    "PROJ_READ_MODEL_CONTRACT": "12.2",
    "PROJ_DISABLE_TEST_PRESENT": "12.2",
    "PROJ_DISABLE_TEST_ASSERTS_SCHEMA_ONLY": "12.2",
    "PROJ_DISABLE_TEST_ASSERTS_WORKLOAD_KEPT": "12.2",
    "NO_CRD_AS_COMMAND": "12.2",
    "STALE_FOUR_OUTCOMES_DECLARED": "12.3",
    "STALE_HTTP_FOUR_CASES": "12.3",
    "STALE_DENY_WRITES_NO_OPERATION": "12.3",
    "AUDIT_BEFORE_403_CALL_SITE": "12.3",
    "AUDIT_BEFORE_403_DENY_TEST": "12.3",
    "AUDIT_RECORD_SHAPE": "12.3",
    "FLAG_VERIFICATION_WIRED": "12.2/12.3",
}

# Directories that must never emit a PostgreSQL write while the projection is
# a read model. Test files are excluded (fixtures may legitimately build SQL).
PROJECTION_SRC = Path("cmd/projection-controller")
PROJECTION_GO = [
    p for p in PROJECTION_SRC.rglob("*.go")
    if "_test.go" not in p.name and "testdata" not in p.parts
]

# Write verbs that would turn the projection reader into a command writer.
PG_WRITE_SQL = re.compile(r"\b(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM|TRUNCATE|MERGE\s+INTO)\b", re.I)
PG_EXEC_CALL = re.compile(r"\.(?:Exec|ExecContext)\s*\(")
COMMAND_VERB = re.compile(
    r"\b(?:CreateOperation|ApproveIntent|ApproveOperation|CommitIntent|InsertAudit)\s*\(",
)

# A projection CRD consumed as a command would need the group hard-coded in one
# of the execution/API binaries. The projection controller owns the group; no
# other binary should name it as a literal it watches/creates.
CRD_GROUP = '"platform.hnb.io"'
COMMAND_BINARIES = [Path("cmd/platform-api"), Path("cmd/operation-worker"), Path("cmd/apiserver")]


def read(root: Path, rel: str | Path) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(str(rel))
    return path.read_text(encoding="utf-8")


def go_files(root: Path, directory: Path) -> list[Path]:
    base = root / directory
    if not base.is_dir():
        return []
    return [
        p for p in base.rglob("*.go")
        if "_test.go" not in p.name and "testdata" not in p.parts
    ]


def scan_sources(root: Path) -> tuple[dict, list[str]]:
    """Return {id: {ok, detail}} plus a list of reason codes that failed."""
    results: dict[str, dict] = {}
    failures: list[str] = []

    def check(cid: str, ok: bool, detail: str) -> None:
        results[cid] = {"ok": bool(ok), "detail": detail}
        if not ok:
            failures.append(cid)

    # ---- 12.2: the projection is a read model, and disabling it is safe ----
    write_hits: list[str] = []
    exec_hits: list[str] = []
    command_hits: list[str] = []
    for rel in go_files(root, PROJECTION_SRC):
        text = read(root, rel)
        for n, raw in enumerate(text.splitlines(), 1):
            # Strip a trailing // comment: prose like "create/update because
            # SSA is idempotent" must not be read as a SQL UPDATE.
            line = raw.split("//", 1)[0]
            if PG_WRITE_SQL.search(line):
                write_hits.append(f"{rel}:{n}")
            if PG_EXEC_CALL.search(line):
                exec_hits.append(f"{rel}:{n}")
            if COMMAND_VERB.search(line):
                command_hits.append(f"{rel}:{n}")
    check("PROJ_NO_PG_WRITE_SQL", not write_hits, "write SQL at " + ", ".join(write_hits) if write_hits else "none")
    check("PROJ_NO_PG_EXEC", not exec_hits, "Exec call at " + ", ".join(exec_hits) if exec_hits else "none")
    check("PROJ_NO_COMMAND_CREATION", not command_hits, "command verb at " + ", ".join(command_hits) if command_hits else "none")

    try:
        resource = read(root, PROJECTION_SRC / "internal/projection/resource.go")
        check(
            "PROJ_READ_MODEL_CONTRACT",
            "derived, never an instruction" in resource,
            "resource.go read-model contract present" if "derived, never an instruction" in resource
            else "read-model contract removed from resource.go",
        )
    except FileNotFoundError:
        check("PROJ_READ_MODEL_CONTRACT", False, "resource.go missing")

    crd_test = "deploy/charts/hnb/test_crds.py"
    try:
        chart = read(root, crd_test)
        check("PROJ_DISABLE_TEST_PRESENT", "test_disabling_projection_removes_only_the_schema" in chart,
              "disable test present" if "test_disabling_projection_removes_only_the_schema" in chart
              else "disable test renamed/removed")
        check("PROJ_DISABLE_TEST_ASSERTS_SCHEMA_ONLY", "self.assertEqual(self.crds(result), [])" in chart,
              "asserts no CRDs rendered" if "self.assertEqual(self.crds(result), [])" in chart
              else "schema-removal assertion gone")
        check("PROJ_DISABLE_TEST_ASSERTS_WORKLOAD_KEPT", "must not drop platform workloads" in chart,
              "asserts workloads kept" if "must not drop platform workloads" in chart
              else "workload-preservation assertion gone")
    except FileNotFoundError:
        for cid in ("PROJ_DISABLE_TEST_PRESENT", "PROJ_DISABLE_TEST_ASSERTS_SCHEMA_ONLY",
                    "PROJ_DISABLE_TEST_ASSERTS_WORKLOAD_KEPT"):
            check(cid, False, f"{crd_test} missing")

    crd_consumers: list[str] = []
    for directory in COMMAND_BINARIES:
        for rel in go_files(root, directory):
            if CRD_GROUP in read(root, rel):
                crd_consumers.append(str(rel))
    check("NO_CRD_AS_COMMAND", not crd_consumers,
          "CRD group consumed at " + ", ".join(crd_consumers) if crd_consumers
          else "no execution binary names the projection group")

    # ---- 12.3: audit-first stale policy, all four outcomes over HTTP ----
    try:
        policy = read(root, "cmd/platform-api/internal/stale/policy.go")
        outcomes = ["OutcomeAllow", "OutcomeRequireApproval", "OutcomeQueuedOffline", "OutcomeDeny"]
        # Count declarations, not bare string mentions: a constant can still be
        # referenced in validOutcome() after its declaration is removed.
        declared = set(re.findall(r"\b(Outcome\w+)\s+Outcome\s*=", policy))
        missing = [o for o in outcomes if o not in declared]
        check("STALE_FOUR_OUTCOMES_DECLARED", not missing,
              "four outcomes declared" if not missing else "missing declarations: " + ", ".join(missing))
    except FileNotFoundError:
        check("STALE_FOUR_OUTCOMES_DECLARED", False, "policy.go missing")

    try:
        srv_test = read(root, "cmd/platform-api/internal/api/server_test.go")
        check("STALE_HTTP_FOUR_CASES", "TestStalePolicyHTTPOutcomes" in srv_test
              and all(o in srv_test for o in ("allow", "require_approval", "queued_offline", "deny")),
              "HTTP outcome table present" if "TestStalePolicyHTTPOutcomes" in srv_test
              else "TestStalePolicyHTTPOutcomes removed")
        check("STALE_DENY_WRITES_NO_OPERATION", '{"deny", http.StatusConflict, "", 0}' in srv_test,
              "deny case asserts 0 operations" if '{"deny", http.StatusConflict, "", 0}' in srv_test
              else "deny no-operation assertion gone")
        check("AUDIT_BEFORE_403_DENY_TEST", 'EventType != "permission_denied"' in srv_test
              and 'len(denials) != 1' in srv_test,
              "deny audit-row assertion present" if 'EventType != "permission_denied"' in srv_test
              else "deny audit-row assertion gone")
    except FileNotFoundError:
        for cid in ("STALE_HTTP_FOUR_CASES", "STALE_DENY_WRITES_NO_OPERATION", "AUDIT_BEFORE_403_DENY_TEST"):
            check(cid, False, "server_test.go missing")

    try:
        srv = read(root, "cmd/platform-api/internal/api/server.go")
        # Both deny paths (permission-resolver failure and authorization denial)
        # must write the audit row immediately before returning 403. Count the
        # ordered sites: reversing or deleting either one drops the count and
        # fails shut. A bare string check would pass even if both were moved
        # after the response.
        ordered_sites = re.findall(
            r"s\.auditPermissionDenied\([^\n]*\)\s*\n\s*writeError\(w,\s*http\.StatusForbidden",
            srv,
        )
        check("AUDIT_BEFORE_403_CALL_SITE", len(ordered_sites) >= 2,
              f"{len(ordered_sites)} audit-before-403 sites (need >=2)")
        check("AUDIT_RECORD_SHAPE", 'EventType: "permission_denied"' in srv
              and 'Decision: "deny"' in srv,
              "audit record carries event type and deny decision"
              if 'EventType: "permission_denied"' in srv and 'Decision: "deny"' in srv
              else "audit record shape weakened")
    except FileNotFoundError:
        for cid in ("AUDIT_BEFORE_403_CALL_SITE", "AUDIT_RECORD_SHAPE"):
            check(cid, False, "server.go missing")

    # ---- the feature-flag contract must point at both verification paths ----
    try:
        flags = read(root, "docs/deployment/feature-flags.yaml")
        wired = (
            "test_disabling_projection_removes_only_the_schema" in flags
            and "TestStalePolicyHTTPOutcomes" in flags
        )
        check("FLAG_VERIFICATION_WIRED", wired,
              "both verification paths referenced" if wired
              else "feature-flags.yaml no longer points at the runtime verification")
    except FileNotFoundError:
        check("FLAG_VERIFICATION_WIRED", False, "feature-flags.yaml missing")

    return results, failures


def validate(root: Path) -> dict:
    results, failures = scan_sources(root)
    report = {
        "gate": "scripts/validate_runtime_fallback.py",
        "coherent": not failures,
        "checks": results,
        "failures": failures,
    }
    return report


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", default=str(REPO_ROOT))
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args(argv)
    root = Path(args.root).resolve()

    report = validate(root)
    if args.json:
        print(json.dumps(report, indent=2, sort_keys=True))
    else:
        for cid, res in report["checks"].items():
            mark = "PASS" if res["ok"] else "FAIL"
            print(f"[{mark}] {cid} (12.2/12.3) {res['detail']}")
        print(f"\ncoherent={report['coherent']} failures={len(report['failures'])}")
        if report["failures"]:
            print("failed invariants: " + ", ".join(report["failures"]))
    return 0 if report["coherent"] else 1


if __name__ == "__main__":
    sys.exit(main())
