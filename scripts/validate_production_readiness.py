#!/usr/bin/env python3
"""HARD-001 production readiness recomputation and archive gate.

This is the aggregation layer the production-platform-hardening change was
missing: 12 P0 hardening gates each have their own register, runbook or status
field, but nothing recomputed a single machine-readable `productionAuthorized`
from them, and nothing refused an archive that outran the evidence.

The gate is deliberately static. It never contacts a cluster, PostgreSQL,
NATS or a release registry. It grades a REGISTER against the real state
sources already in the tree and recomputes the verdict; a register that claims
more than its sources show fails closed.

 Checks (all fail closed)
  1. `production-closure/v1` style schema: schemaVersion, exactly HARD-001..012,
     a declared status, named blockers for every non-certified gate.
  2. Each gate's `checks` are re-observed from the real source file. The
     observed value must equal `observed`; otherwise SOURCE_DRIFT. A check's
     `certifiedWhen` is the value that must be observed before the gate may be
     certified. Because observed must equal `observed` AND certification needs
     `observed == certifiedWhen`, flipping a claim alone (FALSE_CERTIFICATION)
     and changing a source alone (SOURCE_DRIFT) are both rejected — the same
     bidirectional discipline used for capacity reason codes.
  3. A certified gate needs production evidence for every dimension: an
     existing report whose sha256 matches, `functionalTest: false`, and a
     non-empty scope. lab/functional reports, a missing or mismatched report,
     or an empty scope cannot certify a gate.
  4. Scoped acceptance: the certified matrix is the intersection of all gates'
     scopes. A promotion claim is certified only if every gate is certified
     and covers that exact os/arch/kubernetes/cni/backing cell; uncovered
     combinations stay blocked and an unearned certified claim is rejected.
  5. Archive is eligible only when productionAuthorized is true AND every
     promotion claim is certified. Declaring `certified` otherwise is a
     FALSE_ARCHIVE_CLAIM; declaring `blocked` while eligible is ARCHIVE_DRIFT.

Exit status
  0  register is coherent with its sources (it may honestly report blocked)
  1  incoherent register / drift / false certification
  2  unreadable register or arguments
With --require-authorized, exit 1 unless productionAuthorized is genuinely true.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path
from typing import Any

import yaml

DOCUMENT_SCHEMA = "hnb.production-readiness/v1"
REQUIREMENT_ID = "HARD-001"
CHANGE = "production-platform-hardening"
GATE_IDS = tuple(f"HARD-{n:03d}" for n in range(1, 13))
GATE_STATUSES = {"blocked", "partial", "certified"}
EVIDENCE_LEVELS = {"lab", "functional", "production"}
CLAIM_STATUSES = {"blocked", "certified"}
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")

# Every reason code this gate can emit. Kept as one vocabulary so a code cannot
# be emitted half-documented; the tests assert each one is actually produced.
REASON_CODES = frozenset(
    {
        "GATE_SET_INVALID",
        "GATE_STATUS_INVALID",
        "BLOCKER_MISSING",
        "CHECK_INVALID",
        "SOURCE_UNREADABLE",
        "SOURCE_DRIFT",
        "FALSE_CERTIFICATION",
        "EVIDENCE_MISSING",
        "EVIDENCE_NOT_PRODUCTION",
        "EVIDENCE_FUNCTIONAL_TEST",
        "EVIDENCE_REPORT_MISSING",
        "EVIDENCE_DIGEST_MISMATCH",
        "SCOPE_MISSING",
        "SCOPE_INVALID",
        "UNSCOPED_PROMOTION",
        "FALSE_PROMOTION_CLAIM",
        "ARCHIVE_DRIFT",
        "FALSE_ARCHIVE_CLAIM",
        "SCOPE_DIMENSION_MISSING",
        "EVIDENCE_SCHEMA_INVALID",
    }
)

SCOPE_KEYS = ("os", "arch", "kubernetes", "cni", "backing")
CHECK_KINDS = {"yaml_scalar", "yaml_count", "yaml_item", "yaml_map_field", "contains"}


class RegisterInvalid(ValueError):
    """The register is malformed; nothing in it can be graded."""


def repo_root(here: Path | None = None) -> Path:
    base = (here or Path(__file__).resolve().parent).resolve()
    for candidate in (base, *base.parents):
        if (candidate / "openspec").is_dir() and (candidate / "scripts").is_dir():
            return candidate
    raise RuntimeError(f"repository root not found from {base}")


def load_register(path: Path) -> dict[str, Any]:
    doc = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(doc, dict):
        raise RegisterInvalid(f"expected a mapping in {path}")
    return doc


def digest_of(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _walk(value: Any, dotted: str) -> Any:
    current = value
    for part in dotted.split("."):
        if not isinstance(current, dict) or part not in current:
            raise KeyError(dotted)
        current = current[part]
    return current


def _safe_walk(value: Any, dotted: str, default: Any = None) -> Any:
    try:
        return _walk(value, dotted)
    except (KeyError, TypeError):
        return default


def observe(check: dict[str, Any], root: Path) -> Any:
    """Re-derive one observation from its real source. Never trusts the register."""
    kind = check.get("kind")
    path = check.get("path")
    if kind not in CHECK_KINDS or not isinstance(path, str) or not path:
        raise RegisterInvalid(f"invalid check kind/path: {kind!r} {path!r}")
    target = root / path
    if not target.is_file():
        raise FileNotFoundError(path)
    raw = target.read_text(encoding="utf-8")
    if kind == "contains":
        text = check.get("text")
        if not isinstance(text, str) or not text:
            raise RegisterInvalid(f"{path}: contains check needs text")
        return text in raw
    # A runbook is a markdown file with a YAML front matter block. Parse only
    # that block so a prose change cannot alter an observation, and a source
    # that loses its front matter fails closed instead of silently passing.
    if raw.startswith("---"):
        parts = raw.split("---", 2)
        if len(parts) < 3:
            raise RegisterInvalid(f"{path}: unterminated front matter")
        doc = yaml.safe_load(parts[1])
    else:
        doc = yaml.safe_load(raw)
    if not isinstance(doc, dict):
        raise RegisterInvalid(f"{path}: expected a YAML mapping")
    if kind == "yaml_scalar":
        return _walk(doc, check["field"])
    if kind == "yaml_count":
        entries = _walk(doc, check["list"])
        if not isinstance(entries, list):
            raise RegisterInvalid(f"{path}: {check['list']} is not a list")
        field, value = check["field"], check["value"]
        return sum(
            1
            for entry in entries
            if isinstance(entry, dict) and _safe_walk(entry, field) == value
        )
    if kind == "yaml_item":
        entries = _walk(doc, check["list"])
        if not isinstance(entries, list):
            raise RegisterInvalid(f"{path}: {check['list']} is not a list")
        id_key, wanted, field = check["idKey"], check["id"], check["field"]
        for entry in entries:
            if isinstance(entry, dict) and entry.get(id_key) == wanted:
                return _walk(entry, field)
        raise RegisterInvalid(f"{path}: no entry with {id_key}={wanted!r}")
    if kind == "yaml_map_field":
        mapping = _walk(doc, check["map"])
        if not isinstance(mapping, dict) or check["key"] not in mapping:
            raise RegisterInvalid(f"{path}: no key {check['key']!r} in {check['map']}")
        return _walk(mapping[check["key"]], check["field"])
    raise RegisterInvalid(f"unhandled check kind {kind!r}")


def _same(a: Any, b: Any) -> bool:
    # bool is an int subclass in Python; True == 1 must not count as a match.
    if isinstance(a, bool) != isinstance(b, bool):
        return False
    return type(a) is type(b) and a == b


def _scope(doc: dict[str, Any], gate: dict[str, Any], errors: set[str], gid: str) -> set[str]:
    """Return the matrix cells a gate covers (empty unless a valid scope exists)."""
    scope = gate.get("scope") or {}
    if not isinstance(scope, dict):
        errors.add("SCOPE_INVALID")
        return set()
    missing = [key for key in SCOPE_KEYS if not scope.get(key)]
    if missing:
        errors.add("SCOPE_MISSING")
        return set()
    cells: set[str] = set()
    for os_name in scope["os"]:
        for arch in scope["arch"]:
            for k8s in scope["kubernetes"]:
                for cni in scope["cni"]:
                    for backing in scope["backing"]:
                        cells.add("|".join((str(os_name), str(arch), str(k8s), str(cni), str(backing))))
    return cells


def _evidence_ok(gate: dict[str, Any], root: Path, errors: set[str]) -> bool:
    records = gate.get("evidence") or []
    if not isinstance(records, list) or not records:
        errors.add("EVIDENCE_MISSING")
        return False
    ok = True
    for item in records:
        if not isinstance(item, dict):
            errors.add("EVIDENCE_SCHEMA_INVALID")
            ok = False
            continue
        if item.get("level") != "production":
            errors.add("EVIDENCE_NOT_PRODUCTION")
            ok = False
        if item.get("functionalTest") is not False:
            errors.add("EVIDENCE_FUNCTIONAL_TEST")
            ok = False
        report = item.get("report")
        if not isinstance(report, str) or not report or not (root / report).is_file():
            errors.add("EVIDENCE_REPORT_MISSING")
            ok = False
            continue
        expected = item.get("digest")
        if not isinstance(expected, str) or not DIGEST_RE.match(expected) or digest_of(root / report) != expected:
            errors.add("EVIDENCE_DIGEST_MISMATCH")
            ok = False
    return ok


def evaluate(doc: dict[str, Any], root: Path) -> dict[str, Any]:
    """Recompute the readiness verdict. A blocked verdict is an honest outcome."""
    errors: set[str] = set()
    blockers: list[str] = []

    if doc.get("schemaVersion") != DOCUMENT_SCHEMA:
        raise RegisterInvalid(f"schemaVersion must be {DOCUMENT_SCHEMA}")
    if doc.get("requirementId") != REQUIREMENT_ID:
        raise RegisterInvalid(f"requirementId must be {REQUIREMENT_ID}")
    if doc.get("change") != CHANGE:
        raise RegisterInvalid(f"change must be {CHANGE}")
    if not isinstance(doc.get("productionAuthorized"), bool):
        raise RegisterInvalid("productionAuthorized must be a boolean")
    archive = doc.get("archive")
    if not isinstance(archive, dict) or archive.get("status") not in CLAIM_STATUSES:
        raise RegisterInvalid("archive.status must be blocked|certified")

    gates = doc.get("gates")
    if not isinstance(gates, list):
        raise RegisterInvalid("gates must be a list")
    by_id = {gate.get("id"): gate for gate in gates if isinstance(gate, dict)}
    if tuple(sorted(by_id)) != GATE_IDS or len(gates) != len(GATE_IDS):
        errors.add("GATE_SET_INVALID")

    gate_results: dict[str, dict[str, Any]] = {}
    all_scopes: list[set[str]] = []
    for gid in GATE_IDS:
        gate = by_id.get(gid)
        if gate is None:
            gate_results[gid] = {"status": "missing", "reasons": ["GATE_SET_INVALID"]}
            continue
        status = gate.get("status")
        if status not in GATE_STATUSES:
            errors.add("GATE_STATUS_INVALID")
            gate_results[gid] = {"status": str(status), "reasons": ["GATE_STATUS_INVALID"]}
            continue
        reasons: list[str] = []
        if status != "certified":
            claimed = gate.get("blockers")
            if not isinstance(claimed, list) or not claimed or not all(
                isinstance(item, str) and item.strip() for item in claimed
            ):
                errors.add("BLOCKER_MISSING")
                reasons.append("BLOCKER_MISSING")
            blockers.append(f"{gid}: {status}")

        observed_ok = True
        checks = gate.get("checks") or []
        if not isinstance(checks, list) or not checks:
            errors.add("CHECK_INVALID")
            observed_ok = False
        for check in checks:
            if not isinstance(check, dict) or "observed" not in check or "certifiedWhen" not in check:
                errors.add("CHECK_INVALID")
                observed_ok = False
                continue
            try:
                observed = observe(check, root)
            except (FileNotFoundError, OSError, yaml.YAMLError, RegisterInvalid, KeyError, TypeError):
                errors.add("SOURCE_UNREADABLE")
                observed_ok = False
                continue
            if not _same(observed, check["observed"]):
                errors.add("SOURCE_DRIFT")
                observed_ok = False
            if status == "certified" and not _same(observed, check["certifiedWhen"]):
                errors.add("FALSE_CERTIFICATION")
                observed_ok = False

        evidence_ok = True
        scope_ok = True
        if status == "certified":
            evidence_ok = _evidence_ok(gate, root, errors)
            cells = _scope(doc, gate, errors, gid)
            if not cells:
                scope_ok = False
            else:
                all_scopes.append(cells)
        gate_results[gid] = {
            "status": status,
            "observedOk": observed_ok,
            "evidenceOk": evidence_ok,
            "scopeOk": scope_ok,
            "reasons": sorted(reasons),
        }

    certified = all(
        gate_results[gid]["status"] == "certified"
        and gate_results[gid].get("observedOk")
        and gate_results[gid].get("evidenceOk")
        and gate_results[gid].get("scopeOk")
        for gid in GATE_IDS
    )
    computed_authorized = certified and not errors and len(all_scopes) == len(GATE_IDS)

    # Certified matrix = intersection of every gate's scope. Uncovered cells
    # are not inferred from another gate or another profile.
    certified_matrix: set[str] = set.intersection(*all_scopes) if len(all_scopes) == len(GATE_IDS) else set()

    claims = doc.get("promotionClaims")
    claims = claims if isinstance(claims, list) else []
    claim_results: list[dict[str, Any]] = []
    claims_all_certified = bool(claims)
    for claim in claims:
        if not isinstance(claim, dict):
            errors.add("FALSE_PROMOTION_CLAIM")
            continue
        cells = set()
        for key in SCOPE_KEYS:
            value = claim.get(key)
            if not isinstance(value, str) or not value:
                errors.add("SCOPE_DIMENSION_MISSING")
        if not errors.intersection({"SCOPE_DIMENSION_MISSING"}):
            cells = {"|".join(str(claim[key]) for key in SCOPE_KEYS)}
        covered = computed_authorized and bool(cells) and cells <= certified_matrix
        declared = claim.get("status")
        result = {"name": claim.get("name"), "status": "certified" if covered else "blocked"}
        if declared == "certified" and not covered:
            errors.add("FALSE_PROMOTION_CLAIM")
            # A promotion claim is only certifiable for a cell covered by every
            # gate. Claiming a cell outside that intersection is an unscoped
            # promotion even when the platform as a whole is authorized.
            errors.add("UNSCOPED_PROMOTION")
            result["reasons"] = ["UNSCOPED_PROMOTION"]
        if declared not in CLAIM_STATUSES:
            errors.add("FALSE_PROMOTION_CLAIM")
        if not covered:
            claims_all_certified = False
        claim_results.append(result)

    archive_eligible = computed_authorized and claims_all_certified and not errors
    computed_archive = "certified" if archive_eligible else "blocked"
    declared_archive = archive["status"]
    if declared_archive == "certified" and not archive_eligible:
        errors.add("FALSE_ARCHIVE_CLAIM")
    if declared_archive == "blocked" and archive_eligible:
        errors.add("ARCHIVE_DRIFT")
    if doc["productionAuthorized"] and not computed_authorized:
        errors.add("FALSE_CERTIFICATION")

    return {
        "schemaVersion": "production-readiness-check/v1",
        "requirementId": REQUIREMENT_ID,
        "change": CHANGE,
        "coherent": not errors,
        "productionAuthorized": computed_authorized,
        "archiveStatus": computed_archive,
        "certifiedMatrix": sorted(certified_matrix),
        "gates": gate_results,
        "promotionClaims": claim_results,
        "blockers": blockers,
        "reasonCodes": sorted(errors & REASON_CODES),
    }


def render(result: dict[str, Any], doc: dict[str, Any]) -> str:
    verdict = "AUTHORIZED" if result["productionAuthorized"] else "BLOCKED"
    lines = [
        "# HARD-001 production readiness gate",
        "",
        f"Register: `{doc.get('change')}` / `{doc.get('schemaVersion')}`",
        f"**productionAuthorized: {verdict}**",
        f"**Archive: {result['archiveStatus'].upper()}**",
        "",
        "A BLOCKED verdict is not a code failure. It records that no complete set",
        "of scoped production evidence exists for the 12 P0 hardening gates.",
        "",
        "| Gate | Status | Observed | Evidence | Scope |",
        "| --- | --- | --- | --- | --- |",
    ]
    for gid, gate in result["gates"].items():
        lines.append(
            f"| {gid} | {gate['status']} | "
            f"{'ok' if gate.get('observedOk') else 'no'} | "
            f"{'ok' if gate.get('evidenceOk') else 'no'} | "
            f"{'ok' if gate.get('scopeOk') else 'no'} |"
        )
    lines += ["", "## Blockers", ""]
    lines += [f"- {blocker}" for blocker in result["blockers"]] or ["- none"]
    lines += ["", "## Promotion claims", ""]
    lines += [
        f"- {claim['name']}: {claim['status']}"
        + (f" ({', '.join(claim['reasons'])})" if claim.get("reasons") else "")
        for claim in result["promotionClaims"]
    ] or ["- none declared"]
    if result["reasonCodes"]:
        lines += ["", "## Coherence errors", ""]
        lines += [f"- {code}" for code in result["reasonCodes"]]
    lines += [
        "",
        "This is a static aggregation of registers already in the tree. It does",
        "not install, fail over, restore or certify anything, and it never turns",
        "a lab or functional report into production evidence.",
        "",
    ]
    return "\n".join(lines)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="Recompute HARD-001 production readiness")
    parser.add_argument("--register", type=Path, default=None)
    parser.add_argument("--root", type=Path, default=None)
    parser.add_argument("--report", type=Path, help="write a markdown gate report")
    parser.add_argument("--require-authorized", action="store_true")
    parser.add_argument("--json", action="store_true", help="print the verdict as JSON")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    root = (args.root or repo_root()).resolve()
    register = args.register or root / "docs" / "acceptance" / "production-readiness-register.yaml"
    try:
        doc = load_register(register)
        result = evaluate(doc, root)
    except (RegisterInvalid, OSError, yaml.YAMLError) as exc:
        print(f"INVALID: {exc}", file=sys.stderr)
        return 2
    if args.report:
        args.report.write_text(render(result, doc), encoding="utf-8")
    if args.json:
        print(json.dumps(result, sort_keys=True))
    else:
        print(render(result, doc), end="")
    if not result["coherent"]:
        return 1
    if args.require_authorized and not result["productionAuthorized"]:
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
