#!/usr/bin/env python3
"""Fail-closed binding of HARD-002 HA-safe defaults (tasks 2.1-2.5).

The implementation for 2.1-2.5 already exists in this tree (PDBs, topology
spread + priority classes, a 3-replica Alertmanager overlay, enrollment-based
agent session replacing the host-cluster static token, and the profile-gate
fail-closed guards). None of it was locked against regression: deleting a PDB
component from availability.yaml, dropping the 3rd Alertmanager replica, or
reintroducing a static-token mint path would leave every existing test green.

This gate binds those guarantees to their real sources so a regression fails
shut. It is a TEST-LAYER consistency gate (Python): the runtime stays pure Go.

  2.1 - PDBs cover the six named components and the chart test asserts them.
  2.2 - topology spread + priority classes are emitted for T0/T1 workloads.
  2.3 - lite-ha renders 3 Alertmanager replicas and notification dedup is tested.
  2.4 - no host-cluster static token mint/consume path; enrollment + renewable
        session path exists and the tenant credential source forbids fallback.
  2.5 - the single-point inventory is complete and every gateRef/componentRef
        in it resolves to a real chart component or profile-gate guard.

Run: python3 scripts/validate_ha_hardening.py [--root DIR] [--json]
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

AVAILABILITY = "deploy/charts/hnb/templates/availability.yaml"
PROFILE_GATE = "deploy/charts/hnb/templates/profile-gate.yaml"
LITE_HA = "deploy/charts/hnb/overlays/lite-ha.yaml"
TEST_PROFILES = "deploy/charts/hnb/test_profiles.py"
TEST_CANDIDATES = "deploy/charts/hnb/test_candidate_components.py"
APISERVER_DEPLOY = "deploy/charts/hnb/charts/apiserver/templates/deployment.yaml"
VALUES = "deploy/charts/hnb/values.yaml"
DRILL_EVIDENCE = "deploy/monitoring/drill_evidence.py"
TENANT_TOKEN_SOURCE = "pkg/iam/tenant_token_source.go"
AGENT_ENROLLMENT = "cmd/apiserver/internal/handler/agent_enrollment.go"
SERVICE_RENEWAL_DOC = "docs/deployment/service-credential-renewal.md"
AGENT_ONBOARDING = "cmd/apiserver/internal/handler/agent_onboarding.go"
INVENTORY = "docs/acceptance/ha-single-point-inventory.yaml"

# The six components HARD-002 task 2.1 names explicitly.
PDB_REQUIRED = [
    "apiserver", "platform-api", "operation-worker",
    "portal", "tunnel-server", "alert-manager",
]

# Fail-closed guards in profile-gate.yaml that must exist (task 2.5 + backings).
GATE_GUARDS = [
    "HA_CONTROL_NODES_INSUFFICIENT",
    "HA_BUNDLED_NOT_HA",
    "IN_CLUSTER_HA_UNCONFIGURED",
    "EXTERNAL_BACKING_MISCONFIGURED",
    "MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT",
    "STARTUP_REQUIRED_COMPONENT_MISSING",
]

# Static-token patterns that must NOT appear as a mint/consume path in Go.
# The enrollment-minted hnb-cluster-agent-token is a renewable session and is
# deliberately excluded (it carries issuer/audience + key-manifest rotation).
STATIC_TOKEN_FORBIDDEN = [
    re.compile(r"host[-_ ]?cluster[-_ ]?static[-_ ]?token", re.IGNORECASE),
    re.compile(r"HNB_HOST_CLUSTER_TOKEN"),
    re.compile(r"staticTokenFile"),
]

EVIDENCE_STATES = {"not-drilled", "functional-drill", "blocked"}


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


def availability_components(text: str) -> list[str]:
    m = re.search(r'\$components\s*:=\s*list\s+([^\n]+)', text)
    if not m:
        raise GateFailure("availability.yaml: component list not found")
    return re.findall(r'"([a-z0-9-]+)"', m.group(1))


def go_source_files(root: Path, base: str) -> list[Path]:
    d = root / base
    if not d.is_dir():
        return []
    return [p for p in d.rglob("*.go") if "_test.go" not in p.name]


def evaluate(root: Path) -> dict[str, Any]:
    checks: list[dict[str, Any]] = []

    def check(code: str, ok: bool, detail: str) -> None:
        checks.append({"code": code, "status": "pass" if ok else "fail", "detail": detail})

    # ---- 2.1: PDB coverage -------------------------------------------------
    try:
        avail = read(root, AVAILABILITY)
        comps = availability_components(avail)
        missing = [c for c in PDB_REQUIRED if c not in comps]
        check("PDB_COMPONENTS_PRESENT", not missing,
              "all six PDB components listed" if not missing else "missing: " + ",".join(missing))
        check("PDB_MAX_UNAVAILABLE_ONE", "maxUnavailable: 1" in avail,
              "PDB maxUnavailable=1 drain-safe budget")
        check("PDB_REPLICATED_ONLY", "if ge $replicas 2" in avail,
              "PDBs emitted only for replicated components")
        tp = read(root, TEST_PROFILES)
        pdb_test_names = ("test_ha_profiles_emit_pdbs_for_replicated_components",
                          "test_ha_pdb_quorum_and_drain_math")
        have = [n for n in pdb_test_names if n in tp]
        check("PDB_TESTS_BOUND", len(have) == len(pdb_test_names),
              f"{len(have)}/{len(pdb_test_names)} PDB chart tests present")
        for c in PDB_REQUIRED:
            check(f"PDB_TEST_NAMES_{c}", f'"{c}"' in tp,
                  f"chart test asserts PDB for {c}")
    except (FileNotFoundError, GateFailure) as exc:
        check("PDB_COMPONENTS_PRESENT", False, str(exc))

    # ---- 2.2: topology spread + priority classes ---------------------------
    try:
        dep = read(root, APISERVER_DEPLOY)
        check("TOPOLOGY_SPREAD_EMITTED", "topologySpreadConstraints:" in dep,
              "apiserver emits topologySpreadConstraints")
        check("PRIORITY_CLASS_EMITTED", "priorityClassName:" in dep,
              "apiserver emits priorityClassName")
        tc = read(root, TEST_CANDIDATES)
        check("SCHEDULING_TEST_BOUND",
              "test_" in tc and "priorityClassName" in tc and "topologySpreadConstraints" in tc,
              "candidate test binds priority class + topology spread")
        vals = read(root, VALUES)
        check("SCHEDULING_CONFIG_PRESENT",
              "createPriorityClasses:" in vals and "zoneTopologyKey:" in vals,
              "scheduling knobs (critical class + zone key) present in values")
    except FileNotFoundError as exc:
        check("TOPOLOGY_SPREAD_EMITTED", False, str(exc))

    # ---- 2.3: Alertmanager 3 replicas + notification dedup -----------------
    try:
        ha = load_yaml(root, LITE_HA)
        am = ha.get("alert-manager") or {}
        replicas = int(am.get("replicaCount", 0) or 0)
        check("ALERTMANAGER_THREE_REPLICAS", replicas >= 3,
              f"lite-ha alert-manager replicaCount={replicas}")
        de = read(root, DRILL_EVIDENCE)
        check("NOTIFICATION_DEDUP_TESTED",
              "idempotencyKey" in de and "is reused across cycles" in de,
              "drill evidence rejects reused idempotencyKey/eventId")
    except (FileNotFoundError, GateFailure) as exc:
        check("ALERTMANAGER_THREE_REPLICAS", False, str(exc))

    # ---- 2.4: no static host-cluster token; enrollment path exists ---------
    try:
        token_src = read(root, TENANT_TOKEN_SOURCE)
        check("TENANT_SOURCE_NO_STATIC_FALLBACK",
              "never falls back to a shared static token" in token_src,
              "tenant credential source documents no static fallback")
        enrollment = read(root, AGENT_ENROLLMENT)
        check("ENROLLMENT_SESSION_PATH",
              "renewable Agent sessions" in enrollment and "ConsumeEnrollmentCredential" in enrollment,
              "single-use enrollment exchanged for renewable session")
        renewal_doc = read(root, SERVICE_RENEWAL_DOC)
        check("SERVICE_RENEWAL_DOCUMENTED",
              "HTTPCredentialIssuer" in renewal_doc and "renew" in renewal_doc.lower(),
              "credential renewal design present")
        # Scan all non-test Go for a reintroduced static token mint/consume.
        hits: list[str] = []
        for p in go_source_files(root, "pkg") + go_source_files(root, "cmd"):
            text = p.read_text(encoding="utf-8")
            for pat in STATIC_TOKEN_FORBIDDEN:
                if pat.search(text):
                    hits.append(str(p.relative_to(root)))
        check("NO_STATIC_TOKEN_PATH", not hits,
              "no static-token mint/consume path" if not hits else "hits: " + ",".join(sorted(set(hits))))
        # The onboarding token must be enrolled/renewable, not a shipped constant.
        onboarding = read(root, AGENT_ONBOARDING)
        check("ONBOARDING_MINTS_SESSION",
              "AgentTunnelTokenSigner" in onboarding and "Onboard" in onboarding,
              "agent onboarding mints a signed session via enrollment handler")
    except FileNotFoundError as exc:
        check("TENANT_SOURCE_NO_STATIC_FALLBACK", False, str(exc))

    # ---- 2.5: single-point inventory complete + guards resolve -------------
    try:
        inv = load_yaml(root, INVENTORY)
        check("INVENTORY_SCHEMA", inv.get("schemaVersion") == "hnb.ha-single-points/v1",
              "schemaVersion pinned")
        sps = inv.get("singlePoints")
        if not isinstance(sps, list) or not sps:
            check("INVENTORY_ENTRIES", False, "singlePoints missing or empty")
        else:
            ids = {s.get("id") for s in sps if isinstance(s, dict)}
            required_ids = {"postgresql-plane", "nats-jetstream", "alertmanager-delivery",
                            "provider-availability", "harbor-registry"}
            check("INVENTORY_ENTRIES", required_ids.issubset(ids),
                  "all five single points inventoried" if required_ids.issubset(ids)
                  else "missing: " + ",".join(sorted(required_ids - ids)))
            # Every evidence.state must be in the closed, honest vocabulary.
            bad_states = [s.get("id") for s in sps
                          if isinstance(s, dict)
                          and (s.get("evidence") or {}).get("state") not in EVIDENCE_STATES]
            check("INVENTORY_EVIDENCE_HONEST", not bad_states,
                  "all evidence states in closed vocabulary" if not bad_states
                  else "bad states: " + ",".join(str(x) for x in bad_states))
            # Every gateRef must exist verbatim in profile-gate.yaml.
            pg = read(root, PROFILE_GATE)
            refs = {r for s in sps if isinstance(s, dict) for r in (s.get("gateRefs") or [])}
            unresolved = sorted(r for r in refs if r not in pg)
            check("INVENTORY_GATE_REFS_RESOLVE", not unresolved and bool(refs),
                  f"{len(refs)} gate refs resolve" if not unresolved and refs
                  else "unresolved: " + ",".join(unresolved))
        # Every mitigation componentRef must be a real chart component dir.
        # harbor is the sole exception: it is externally managed (backing:external)
        # and has no component chart in this repository.
        components_dir = root / "deploy/charts/hnb/charts"
        bad_refs: list[str] = []
        refs_seen: list[str] = []
        for s in sps or []:
            if not isinstance(s, dict):
                continue
            mit = s.get("mitigation") or {}
            cref = mit.get("componentRef")
            if not cref:
                bad_refs.append("<missing componentRef>")
                continue
            refs_seen.append(str(cref))
            if cref == "harbor":
                # external backing is the documented resolution for Harbor.
                if mit.get("backing") != "external":
                    bad_refs.append(f"{cref} (not external-backed)")
                continue
            if not (components_dir / str(cref)).is_dir():
                bad_refs.append(str(cref))
        check("INVENTORY_COMPONENT_REFS_RESOLVE", not bad_refs and len(refs_seen) >= 5,
              f"{len(refs_seen)} component refs resolve" if not bad_refs and len(refs_seen) >= 5
              else "unresolved: " + ",".join(bad_refs))
        # Profile-gate guards all present.
        missing_guards = [g for g in GATE_GUARDS if g not in pg]
        check("PROFILE_GATE_GUARDS_PRESENT", not missing_guards,
              "all fail-closed guards present" if not missing_guards else "missing: " + ",".join(missing_guards))
    except (FileNotFoundError, GateFailure) as exc:
        check("INVENTORY_SCHEMA", False, str(exc))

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
    except Exception as exc:  # fail closed on any unexpected error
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
