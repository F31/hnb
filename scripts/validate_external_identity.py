#!/usr/bin/env python3
"""Fail-closed binding of the HARD-004 external-identity contract (task 4.1).

Task 4.1 adds a configuration + group/role mapping contract for the platform
CONSUMING an external IdP (OIDC/LDAP/SSO, Dex/Keycloak compatible). The Go
contract (pkg/iam/external_identity.go) is stdlib-only and never talks to a
network; this gate pins it to the functional config reference and the operator
doc so none of them can drift into an optimistic or false-production claim.

This is a TEST-LAYER consistency gate (Python); the runtime stays pure Go. It
does NOT contact an IdP, verify a token, or claim a live login (that is 4.2).
It also does not confuse this direction with deploy/rbac/oidc-config-reference,
where the platform is the issuer for the Kubernetes API server.

Run: python3 scripts/validate_external_identity.py [--root DIR] [--json]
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

CONTRACT = "pkg/iam/external_identity.go"
CONTRACT_TEST = "pkg/iam/external_identity_test.go"
CONFIG = "deploy/rbac/external-idp-contract.yaml"
DOC = "docs/deployment/external-identity.md"
DOC_INDEX = "docs/README.md"
PLATFORM_AS_ISSUER = "deploy/rbac/oidc-config-reference.yaml"

GO_IMPORT_RE = re.compile(r'"([a-zA-Z0-9_./-]+)"')

PROVIDER_KINDS = {"oidc", "ldap", "sso"}
ROLE_IDS = {
    "admin", "workspace-admin", "workspace-viewer",
    "cluster-admin", "cluster-viewer", "project-admin", "project-viewer",
}
SCOPES = {"global", "workspace", "cluster", "project"}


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

    src = read(root, CONTRACT)
    test = read(root, CONTRACT_TEST)

    # ---- closed sets ------------------------------------------------------
    m = re.search(r"const\s*\(\s*(.*?)\n\)", src, re.S)
    const_block = m.group(1) if m else ""
    for kind in PROVIDER_KINDS:
        check(f"KIND_{kind.upper()}",
              re.search(rf'Provider{kind.upper()}\s+ProviderKind\s*=\s*"{kind}"', src) is not None,
              f"provider kind {kind} is in the closed set")
    check("ALL_PROVIDER_KINDS",
          "AllProviderKinds = []ProviderKind{ProviderOIDC, ProviderLDAP, ProviderSSO}" in src
          and "isProviderKind" in src,
          "closed set enumerates all three kinds and is enforced")

    # ---- stdlib-only ------------------------------------------------------
    imports = set(GO_IMPORT_RE.findall(src))
    stdlib = {"errors", "fmt", "net/url", "sort", "strings"}
    external = [i for i in imports if i not in stdlib and "." in i.split("/")[0]]
    check("CONTRACT_STDLIB_ONLY", not external,
          f"Go contract imports only stdlib (external: {external})" if external
          else "Go contract has no external dependency")

    # ---- fail-closed validation ------------------------------------------
    check("REJECT_INLINE_SECRET",
          "if !schemeRef(c.ClientSecretRef)" in src and "return ErrInlineCredential" in src
          and "scheme:// pointer" in src,
          "inline credentials rejected by the active guard; scheme:// reference required")
    check("OIDC_HTTPS_REQUIRED",
          'kind == ProviderOIDC && u.Scheme != "https"' in src,
          "OIDC issuer must be https")
    check("REQUIRED_CLAIMS",
          all(x in src for x in ("SubjectClaim", "TenantClaim", "GroupsClaim")),
          "subject/tenant/groups claims are all required")
    check("SESSION_TTL_POSITIVE",
          "SessionTTLSeconds <= 0" in src,
          "non-positive session TTL is rejected")
    check("GROUP_MAPPING_FAIL_CLOSED",
          all(x in src for x in ("if len(c.Mappings) == 0", "if group == \"\" || group == \"*\"",
                                 "if seen[group]", "if !isRoleScope(m.Scope)",
                                 "return fmt.Errorf(\"%w: %q\", ErrUnknownRole, m.RoleID)",
                                 "if m.Scope == ScopeGlobal")),
          "empty/wildcard/duplicate/unknown-role/invalid-scope mapping guards active")
    check("DETERMINISTIC_RESOLVE",
          "sort.Slice(out" in src and "unmapped groups" in src.lower(),
          "Resolve is deterministic and deny-by-default")
    check("NEW_LOGIN_FAIL_CLOSED",
          "NewLoginAllowed" in src and "if !idpAvailable || !idpReachable" in src,
          "new logins denied when the IdP is unavailable or unreachable")
    check("NO_NETWORK_OR_SESSION",
          not any(x in src for x in ("net/http", "http.Get", "IssueToken", "jwt.")),
          "contract performs no network call and issues no token")

    # ---- named Go tests ---------------------------------------------------
    named = [
        "TestExternalIdentityConfigValid",
        "TestExternalIdentityRejectsInlineCredential",
        "TestExternalIdentityRejectsInsecureOIDCIssuer",
        "TestExternalIdentityRejectsUnknownKind",
        "TestExternalIdentityRejectsMissingClaim",
        "TestExternalIdentityRejectsEmptyMapping",
        "TestExternalIdentityRejectsDuplicateAndWildcardGroups",
        "TestExternalIdentityRejectsUnknownRoleAndInvalidScope",
        "TestExternalIdentityRejectsScopeMismatch",
        "TestExternalIdentityResolveIsDeterministicAndFailClosed",
        "TestExternalIdentityNewLoginFailsClosedWhenIdPUnavailable",
    ]
    missing = [t for t in named if f"func {t}(" not in test]
    check("CONTRACT_TESTS_BOUND", not missing,
          f"{len(named) - len(missing)}/{len(named)} tests present" if not missing
          else "missing: " + ",".join(missing))

    # ---- config reference (YAML) -----------------------------------------
    cfg = load_yaml(root, CONFIG)
    check("CONFIG_NOT_PRODUCTION",
          cfg.get("status") == "reference" and cfg.get("productionAuthorized") is False
          and isinstance(cfg.get("environment"), dict)
          and cfg["environment"].get("level") == "functional"
          and cfg["environment"].get("approvedForProduction") is False,
          "config is a functional reference, not production authorization")
    check("CONFIG_KINDS_PARITY",
          set(cfg.get("supportedProviderKinds") or []) == PROVIDER_KINDS,
          "config provider kinds match the Go closed set")
    check("CONFIG_ROLE_PARITY",
          set(cfg.get("knownRoleIds") or []) == ROLE_IDS,
          "config role ids match RBAC built-ins")
    check("CONFIG_SCOPES_PARITY",
          set(cfg.get("validScopes") or []) == SCOPES,
          "config scopes match the Go closed set")

    req = cfg.get("requirements") or {}
    check("CONFIG_FAIL_CLOSED_RULES",
          "scheme://" in str(req.get("clientSecret", ""))
          and str(req.get("oidcIssuer", "")).lower().startswith("https")
          and {"subject", "tenant", "groups"}.issubset(set(req.get("requiredClaims") or []))
          and "denied" in str(req.get("idpUnavailable", "")).lower(),
          "config states the same fail-closed rules as the Go contract")

    providers = cfg.get("providers") or []
    check("CONFIG_SAMPLE_PRESENT", len(providers) >= 1, "at least one functional sample provider")
    for p in providers:
        if not isinstance(p, dict):
            check("CONFIG_SAMPLE_SHAPE", False, "provider entry is not a mapping")
            continue
        ok = (
            p.get("kind") in PROVIDER_KINDS
            and str(p.get("clientSecretRef", "")).startswith(("vault://", "kms://", "secret://"))
            and isinstance(p.get("claims"), dict)
            and (p.get("sessionTTLSeconds") or 0) > 0
            and len(p.get("groupMappings") or []) >= 1
        )
        check(f"CONFIG_SAMPLE_{p.get('name', 'unnamed')}", ok,
              "sample provider satisfies the contract's fail-closed rules")
        for gm in p.get("groupMappings") or []:
            gm_ok = (
                gm.get("group") not in ("", "*")
                and gm.get("roleId") in ROLE_IDS
                and gm.get("scope") in SCOPES
                and (gm.get("scopeId") not in (None, "", "*") if gm.get("scope") != "global"
                     else gm.get("scopeId") in (None, ""))
            )
            check(f"CONFIG_MAPPING_{p.get('name', 'unnamed')}_{gm.get('group', '?')}", gm_ok,
                  "group mapping resolves to a known role with a valid scope")

    # ---- doc + direction separation --------------------------------------
    try:
        doc = read(root, DOC)
    except FileNotFoundError:
        doc = ""
    check("DOC_EXISTS", bool(doc), "operator doc present")
    check("DOC_BOUNDARY",
          all(x in doc for x in ("task 4.1", "not a live", "productionAuthorized=false",
                                 "task 4.2", "fail-closed")),
          "doc states contract boundary, 4.2 split and non-production status")
    check("DOC_DIRECTION",
          "external-idp-contract.yaml" in doc and "oidc-config-reference.yaml" in doc,
          "doc separates platform-consumes-IdP from platform-as-issuer")
    check("DOC_INDEXED", "deployment/external-identity.md" in read(root, DOC_INDEX),
          "doc is linked from the operator docs index")
    check("ISSUER_DIRECTION_PRESERVED",
          "kube-apiserver" in read(root, PLATFORM_AS_ISSUER),
          "the pre-existing platform-as-issuer reference is intact")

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
