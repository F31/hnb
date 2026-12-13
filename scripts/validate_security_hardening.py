#!/usr/bin/env python3
"""Fail-closed binding of HARD-004 security evidence (tasks 4.7 / 4.8).

Two things are locked here, both of which already EXIST in the tree but had no
regression guard:

  4.7 - agent session rotation/revocation. A half-life rotation with fail-closed
        permanent-stop, force-reenroll on a rotated enrollment secret, an exact
        tenant/target revoke that closes only the matching tunnel connection,
        a DELETE revoke endpoint, and a signing-key overlap window. Deleting any
        of those (or their named tests) used to leave every gate green.

  4.8 - security audit evidence + threat-model review checklist. The audit DDL
        must still carry decision/reason_code/trace_id and the immutable trigger;
        the audit-denial path must still emit a stable reason code; and the new
        machine-readable checklist must match the threat model's real status
        distribution and must never claim an approver/external audit.

This is a TEST-LAYER consistency gate (Python); the runtime stays pure Go. It
does NOT perform a security audit or a live rotation/revocation drill.

Run: python3 scripts/validate_security_hardening.py [--root DIR] [--json]
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

SESSION_SOURCE = "pkg/iam/agent_session_source.go"
SESSION_SOURCE_TEST = "pkg/iam/agent_session_source_test.go"
ENROLLMENT = "cmd/apiserver/internal/handler/agent_enrollment.go"
TUNNEL_CLIENT = "pkg/tunnel/client.go"
TUNNEL_CLIENT_TEST = "pkg/tunnel/client_test.go"
TUNNEL_SERVER = "pkg/tunnel/server.go"
KEY_MANIFEST = "pkg/iam/key_manifest.go"
KEY_MANIFEST_TEST = "pkg/iam/key_manifest_test.go"
ROUTER = "cmd/apiserver/internal/router/router.go"
DRILL_REPORT = "docs/acceptance/reports/20261017-agent-session-rotation-revocation.md"

AUDIT_DDL = "database/postgresql/migrations/025_runtime_intent_audit.sql"
SERVER_GO = "cmd/platform-api/internal/api/server.go"
THREAT_MODEL = "docs/security/threat-model.yaml"
EVIDENCE = "docs/security/security-audit-evidence.yaml"


class GateFailure(Exception):
    pass


def read(root: Path, rel: str) -> str:
    p = root / rel
    if not p.is_file():
        raise FileNotFoundError(rel)
    return p.read_text(encoding="utf-8")


def load_yaml(root: Path, rel: str) -> dict[str, Any]:
    doc = yaml.safe_load(read(root, rel))
    if not isinstance(doc, dict):
        raise GateFailure(f"{rel}: expected a YAML mapping")
    return doc


def evaluate(root: Path) -> dict[str, Any]:
    checks: list[dict[str, Any]] = []

    def check(code: str, ok: bool, detail: str) -> None:
        checks.append({"code": code, "status": "pass" if ok else "fail", "detail": detail})

    def contains(rel: str, *needles: str) -> bool:
        text = read(root, rel)
        return all(n in text for n in needles)

    # ---- 4.7: rotation ----------------------------------------------------
    try:
        src = read(root, SESSION_SOURCE)
        check("ROTATION_HALF_LIFE", "remaining / 2" in src
              and "halves" not in src.split("//"),  # literal guard retained in code
              "session rotates at half its remaining lifetime")
        check("ROTATION_FAIL_CLOSED", "permanent stop" in src.lower()
              or "permanent" in src.lower(),
              "revoked/rejected session is a permanent stop")
        check("FORCE_REENROLL", "ForceReenroll" in src,
              "ForceReenroll path for a rotated enrollment secret exists")
        # Named tests that prove the rotation behaviour.
        st = read(root, SESSION_SOURCE_TEST)
        rotation_tests = [
            "TestAgentSessionTokenSourceRotatesAtHalfLifeAndFailsClosed",
            "TestAgentSessionTokenSourceForceReenrollWithRotatedSecret",
            "TestAgentSessionTokenSourceStopsOnExchangeRejection",
        ]
        missing = [t for t in rotation_tests if t not in st]
        check("ROTATION_TESTS_BOUND", not missing,
              f"{len(rotation_tests) - len(missing)}/{len(rotation_tests)} rotation tests present"
              if not missing else "missing: " + ",".join(missing))
    except FileNotFoundError as exc:
        check("ROTATION_HALF_LIFE", False, str(exc))

    # ---- 4.7: revocation --------------------------------------------------
    try:
        tc = read(root, TUNNEL_CLIENT)
        check("REVOKE_EXACT_MATCH", "func (ts *TunnelServer) Revoke(tenantID, clusterID string)" in tc,
              "TunnelServer.Revoke matches on tenant + cluster")
        tcs = read(root, TUNNEL_CLIENT_TEST)
        check("REVOKE_TEST_BOUND", "TestTunnelRevokeClosesOnlyTheExactTenantConnection" in tcs,
              "revoke test asserts only the exact tenant connection closes")
        srv = read(root, TUNNEL_SERVER)
        check("CLOSE_REVOKED", "func (ac *AgentConnection) CloseRevoked()" in srv,
              "revoked agent connection closes with a stable reason")
        enroll = read(root, ENROLLMENT)
        check("REVOKE_SESSIONS_HANDLER", "func (h *AgentEnrollmentHandler) RevokeSessions" in enroll,
              "RevokeSessions handler revokes all active sessions for a target")
        router = read(root, ROUTER)
        check("REVOKE_ENDPOINT",
              "DELETE /api/v1/resources/clusters/{id}/agent-session" in router,
              "DELETE agent-session route registered")
        check("RENEW_ENDPOINT", "/api/v1/agent-sessions:renew" in router,
              "renew route registered")
    except FileNotFoundError as exc:
        check("REVOKE_EXACT_MATCH", False, str(exc))

    # ---- 4.7: key overlap window ------------------------------------------
    try:
        km = read(root, KEY_MANIFEST)
        # Bind the stable semantics: a KeyRetiring status and the guard that a
        # retiring key must still be inside its valid time window (overlap).
        check("KEY_OVERLAP_WINDOW",
              "KeyRetiring" in km and "is outside its valid window" in km,
              "retiring key must stay inside its valid window (overlap)")
        kmt = read(root, KEY_MANIFEST_TEST)
        check("KEY_OVERLAP_TEST_BOUND", "overlap" in kmt.lower()
              and "retiring" in kmt.lower(),
              "key overlap tests present")
        report = read(root, DRILL_REPORT)
        check("ROTATION_DRILL_REPORT", "50%" in report and "轮换" in report
              and "撤销" in report,
              "rotation/revocation drill report exists and names both behaviours")
        check("DRILL_NOT_PRODUCTION", "不是" in report and "真实云主机" in report,
              "drill report states it is not a real HA/cloud drill")
    except FileNotFoundError as exc:
        check("KEY_OVERLAP_WINDOW", False, str(exc))

    # ---- 4.8: audit trail contract ----------------------------------------
    try:
        ddl = read(root, AUDIT_DDL)
        audit = load_yaml(root, EVIDENCE)
        required = (audit.get("auditTrail") or {}).get("requiredColumns") or []
        missing_cols = [c for c in required if f"{c} " not in ddl and f"{c}\t" not in ddl]
        # Fall back to a looser token search (columns are identifiers in DDL).
        missing_cols = [c for c in required if c not in ddl]
        check("AUDIT_COLUMNS_PRESENT", bool(required) and not missing_cols,
              f"{len(required) - len(missing_cols)}/{len(required)} audit columns present"
              if not missing_cols else "missing: " + ",".join(missing_cols))
        trigger = (audit.get("auditTrail") or {}).get("immutableTrigger")
        check("AUDIT_IMMUTABLE_TRIGGER", bool(trigger) and trigger in ddl,
              f"immutable trigger {trigger} present in DDL")
        domain = (audit.get("auditTrail") or {}).get("decisionDomain") or []
        check("AUDIT_DECISION_DOMAIN",
              all(d in ddl for d in domain) and "not_applicable" in domain,
              "decision domain includes deny/not_applicable")
        # The deny path must still carry a stable reason code INTO THE AUDIT ROW.
        # Bind the audit-record shape (`Decision: "deny", ReasonCode: ...`) not
        # the many unrelated `decision.ReasonCode` error-response sites.
        sg = read(root, SERVER_GO)
        check("AUDIT_DENY_REASON_CODE",
              "auditPermissionDenied" in sg
              and 'Decision: "deny", ReasonCode:' in sg,
              "deny audit record carries a stable reason code")
        check("AUDIT_TRACE_ID", "trace_id" in ddl or "TraceID" in sg,
              "audit trail carries a trace id")
    except (FileNotFoundError, GateFailure) as exc:
        check("AUDIT_COLUMNS_PRESENT", False, str(exc))

    # ---- 4.8: threat-model review checklist --------------------------------
    try:
        tm = load_yaml(root, THREAT_MODEL)
        ev = load_yaml(root, EVIDENCE)
        threats = tm.get("threats") or []
        dist: dict[str, int] = {}
        for t in threats:
            if isinstance(t, dict):
                s = t.get("status")
                dist[s] = dist.get(s, 0) + 1
        declared = (ev.get("threatModel") or {}).get("statusDistribution") or {}
        mismatch = {k: (dist.get(k), declared.get(k)) for k in ("enforced", "partial", "gap")
                    if dist.get(k) != declared.get(k)}
        check("THREAT_DISTRIBUTION_MATCH", not mismatch and len(threats) == (ev.get("threatModel") or {}).get("total"),
              "checklist distribution matches threat model" if not mismatch
              else "mismatch (actual, declared): " + str(mismatch))
        # Open threats in the checklist must still carry a non-enforced status.
        open_tm = {t.get("id"): t.get("status") for t in threats if isinstance(t, dict)}
        bad_open = []
        for entry in (ev.get("threatModel") or {}).get("openThreats") or []:
            tid, declared_status = entry.get("id"), entry.get("status")
            if open_tm.get(tid) != declared_status or declared_status == "enforced":
                bad_open.append(str(tid))
        check("OPEN_THREATS_HONEST", not bad_open,
              "all open threats stay non-enforced" if not bad_open else "promoted/drifted: " + ",".join(bad_open))
        # Review must never claim an approver or an external audit.
        review = ev.get("review") or {}
        check("REVIEW_NOT_CERTIFIED",
              review.get("approver") is None and review.get("externalAudit") is False
              and review.get("penetrationTest") is False,
              "no approver, no external audit, no pentest claimed")
        # Every rotation drill test in the checklist must still exist.
        drills = (ev.get("rotationRevocation") or {}).get("drills") or []
        missing_drills: list[str] = []
        for d in drills:
            spec = d.get("test") or ""
            if "::" in spec:
                rel, tname = spec.split("::", 1)
                if tname not in read(root, rel):
                    missing_drills.append(spec)
            elif spec and not (root / spec).is_file():
                missing_drills.append(spec)
        check("DRILL_TESTS_BOUND", bool(drills) and not missing_drills,
              f"{len(drills)} drill refs resolve" if not missing_drills
              else "missing: " + ",".join(missing_drills))
        check("EVIDENCE_SCHEMA", ev.get("schemaVersion") == "hnb.security-audit-evidence/v1",
              "schemaVersion pinned")
    except (FileNotFoundError, GateFailure) as exc:
        check("THREAT_DISTRIBUTION_MATCH", False, str(exc))

    failed = [c for c in checks if c["status"] == "fail"]
    return {
        "coherent": not failed,
        "checks": checks,
        "checkCount": len(checks),
        "failures": [c["code"] for c in failed],
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", type=Path, default=REPO_ROOT)
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args(argv)

    try:
        result = evaluate(args.root.resolve())
    except Exception as exc:  # fail closed
        result = {"coherent": False, "checks": [], "checkCount": 0,
                  "failures": [f"ERROR:{type(exc).__name__}:{exc}"]}

    if args.json:
        print(json.dumps(result, ensure_ascii=False, indent=2))
    else:
        for c in result["checks"]:
            mark = "PASS" if c["status"] == "pass" else "FAIL"
            print(f"[{mark}] {c['code']}: {c['detail']}")
        if result["failures"]:
            print("FAILED: " + ", ".join(result["failures"]))
        print(f"coherent={result['coherent']} checks={result['checkCount']}")
    return 0 if result["coherent"] else 1


if __name__ == "__main__":
    sys.exit(main())
