#!/usr/bin/env python3
"""Bind HARD-001's Go readiness gate to the CLI call sites and the register (1.1/1.4).

The Go `pkg/core/readiness` package is the single computation of
`productionAuthorized`. Three ways it can silently rot, all caught here:

  1. hnbctl install/upgrade go back to deriving the flag from `!functionalTest`
     (the exact bug that made a real install claim production authorization
     while every P0 gate was blocked). The old expression must be gone and the
     readiness verdict must be the assigned value.
  2. The Go `CurrentHardeningGates()` status snapshot drifts from the machine-
     readable register (e.g. someone marks a gate certified in Go but not in
     the register, or vice versa). The two must agree gate-by-gate.
  3. A stable reason code is emitted/renamed without being in the closed
     vocabulary that downstream consumers (Portal, tests) match on.

This is a TEST-TLAYER consistency gate (Python), not a runtime dependency: the
runtime is pure Go. Run: python3 scripts/validate_readiness_wiring.py [--root DIR]
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

READINESS_GO = "pkg/core/readiness/readiness.go"
RUN_GO = "cmd/hnbctl/internal/cli/run.go"
UPGRADE_GO = "cmd/hnbctl/internal/cli/profile_lifecycle.go"
REGISTER = "docs/acceptance/production-readiness-register.yaml"

# The exact false-true expressions that must not reappear at the assignment of
# productionAuthorized. Kept as regexes so whitespace/comment edits don't hide
# a regression.
FORBIDDEN_AUTHZ = [
    # install plan map: the original `"productionAuthorized": !opts.functionalTest && executed`
    re.compile(r"\"productionAuthorized\"\s*:\s*!\s*opts\.functionalTest"),
    re.compile(r"\"productionAuthorized\"\s*:\s*!\s*"),
    # upgrade printf: original `... applied=%v functionalTest=%v productionAuthorized=%v ... !functionalTest,`
    re.compile(r"productionAuthorized=%v[^\n]*!\s*functionalTest\s*,"),
    re.compile(r"!\s*functionalTest\s*,\s*rollback"),
]


def read(root: Path, rel: str) -> str:
    p = root / rel
    if not p.is_file():
        raise FileNotFoundError(rel)
    return p.read_text(encoding="utf-8")


def parse_go_status_map(text: str) -> dict[str, str]:
    """Extract the statuses literal inside CurrentHardeningGates()."""
    m = re.search(r"func CurrentHardeningGates\(\)[\s\S]*?statuses\s*:=\s*map\[string\]string\{([\s\S]*?)\}", text)
    if not m:
        raise ValueError("CurrentHardeningGates status map not found")
    out: dict[str, str] = {}
    for key, value in re.findall(r'"(HARD-\d+)"\s*:\s*"(certified|partial|blocked)"', m.group(1)):
        out[key] = value
    return out


def parse_register_statuses(text: str) -> dict[str, str]:
    doc = yaml.safe_load(text)
    out: dict[str, str] = {}
    for gate in doc.get("gates") or []:
        if not isinstance(gate, dict):
            continue
        gid, status = gate.get("id"), gate.get("status")
        if isinstance(gid, str) and gid.startswith("HARD-") and status in {"certified", "partial", "blocked"}:
            out[gid] = status
    return out


def parse_go_reason_codes(text: str) -> set[str]:
    """Reason codes declared as `ReasonX = "..."` constants."""
    codes = set(re.findall(r'Reason\w+\s*=\s*"([A-Z][A-Z0-9_]+)"', text))
    # Also include codes in the closed-vocabulary slice that are only used via
    # constants (dedup handles overlap).
    return codes


def scan(root: Path) -> tuple[dict, list[str]]:
    results: dict[str, dict] = {}
    failures: list[str] = []

    def check(cid: str, ok: bool, detail: str) -> None:
        results[cid] = {"ok": bool(ok), "detail": detail}
        if not ok:
            failures.append(cid)

    # (1) CLI call sites must use the Go verdict, not functionalTest inversion.
    try:
        run = read(root, RUN_GO)
        upgrade = read(root, UPGRADE_GO)
        for label, text in (("install", run), ("upgrade", upgrade)):
            hits = []
            for rx in FORBIDDEN_AUTHZ:
                for m in rx.finditer(text):
                    hits.append(m.group(0)[:60])
            check(f"CLI_{label.upper()}_NO_FUNCTIONAL_INVERSION", not hits,
                  "forbidden false-true expression present: " + "; ".join(hits) if hits
                  else "no !functionalTest authorization inversion")
            uses_verdict = (
                "readiness.CurrentReadiness" in text
                and "ProductionAuthorized" in text
            )
            check(f"CLI_{label.upper()}_USES_GO_VERDICT", uses_verdict,
                  "uses core readiness verdict" if uses_verdict
                  else "does not use readiness.CurrentReadiness().ProductionAuthorized")
    except FileNotFoundError as exc:
        for cid in ("CLI_INSTALL_NO_FUNCTIONAL_INVERSION", "CLI_INSTALL_USES_GO_VERDICT",
                    "CLI_UPGRADE_NO_FUNCTIONAL_INVERSION", "CLI_UPGRADE_USES_GO_VERDICT"):
            check(cid, False, f"source missing: {exc}")

    # (2) Go status snapshot must equal the register gate-by-gate, both ways.
    try:
        go_text = read(root, READINESS_GO)
        reg_text = read(root, REGISTER)
        go_map = parse_go_status_map(go_text)
        reg_map = parse_register_statuses(reg_text)
        check("GO_STATUS_MAP_PARSED", bool(go_map), f"{len(go_map)} gates in Go snapshot")
        missing_in_go = sorted(set(reg_map) - set(go_map))
        extra_in_go = sorted(set(go_map) - set(reg_map))
        drift = sorted(g for g in set(go_map) & set(reg_map) if go_map[g] != reg_map[g])
        agree = not missing_in_go and not extra_in_go and not drift and len(go_map) == 12
        check("GO_STATUS_MATCHES_REGISTER", agree,
              f"missing_in_go={missing_in_go} extra_in_go={extra_in_go} drift={drift} go_count={len(go_map)}"
              if not agree else "12 gates, statuses identical to register")
    except (FileNotFoundError, ValueError) as exc:
        for cid in ("GO_STATUS_MAP_PARSED", "GO_STATUS_MATCHES_REGISTER"):
            check(cid, False, str(exc))

    # (3) reason-code vocabulary: declared constants == closed-slice members.
    try:
        codes = parse_go_reason_codes(go_text)
        check("REASON_CODES_DECLARED", len(codes) >= 10,
              f"{len(codes)} reason codes declared")
        # ReasonProductionEvidence is a valid tier but is never a blocker; it
        # lives in the vocabulary for consumers. The AllReasonCodes slice lists
        # constant identifiers, so resolve each identifier to its literal and
        # check the closed set matches the declared constants exactly.
        const_map = dict(re.findall(r'(Reason\w+)\s*=\s*"([A-Z][A-Z0-9_]+)"', go_text))
        slice_block = re.search(r"var AllReasonCodes = \[\]string\{([\s\S]*?)\}", go_text)
        slice_ids = set(re.findall(r'\b(Reason\w+)\b', slice_block.group(1))) if slice_block else set()
        unresolved = sorted(i for i in slice_ids if i not in const_map)
        slice_values = {const_map[i] for i in slice_ids if i in const_map}
        undeclared = sorted(slice_values - codes)
        ok = not unresolved and not undeclared and slice_values == codes
        check("REASON_CODE_VOCABULARY_CLOSED", ok,
              f"unresolved={unresolved} undeclared={undeclared} slice={len(slice_values)} consts={len(codes)}"
              if not ok else f"{len(slice_values)} codes, slice == declared constants")
    except (FileNotFoundError, ValueError, NameError) as exc:
        for cid in ("REASON_CODES_DECLARED", "REASON_CODE_VOCABULARY_CLOSED"):
            check(cid, False, str(exc))

    return results, failures


def validate(root: Path) -> dict:
    results, failures = scan(root)
    return {
        "gate": "scripts/validate_readiness_wiring.py",
        "coherent": not failures,
        "checks": results,
        "failures": failures,
    }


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
            print(f"[{'PASS' if res['ok'] else 'FAIL'}] {cid} {res['detail']}")
        print(f"\ncoherent={report['coherent']} failures={len(report['failures'])}")
        if report["failures"]:
            print("failed: " + ", ".join(report["failures"]))
    return 0 if report["coherent"] else 1


if __name__ == "__main__":
    sys.exit(main())
