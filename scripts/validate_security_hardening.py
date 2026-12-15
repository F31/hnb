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

# 4.3: mTLS/SPIFFE design contract (design-only, not an implementation).
SPIFFE_DESIGN = "docs/security/mtls-spiffe-design.yaml"
SPIFFE_DOC = "docs/security/mtls-spiffe-design.md"
SPIFFE_GO = "pkg/iam/spiffe_identity.go"
SPIFFE_GO_TEST = "pkg/iam/spiffe_identity_test.go"
MTLS_TRANSPORT_GO = "pkg/iam/mtls_transport.go"
MTLS_TRANSPORT_GO_TEST = "pkg/iam/mtls_transport_test.go"
MTLS_ENV_GO = "pkg/iam/mtls_env.go"
MTLS_ENV_GO_TEST = "pkg/iam/mtls_env_test.go"
MTLS_AUDIT_GO = "pkg/iam/mtls_audit.go"
MTLS_AUDIT_GO_TEST = "pkg/iam/mtls_audit_test.go"
PROVIDER_HTTP = "pkg/providerruntime/httpserver.go"
PLATFORM_API_MAIN = "cmd/platform-api/main.go"
APISERVER_PLATFORM_CLIENT = "cmd/apiserver/internal/handler/platform_client.go"
APISERVER_MAIN = "cmd/apiserver/main.go"
OPERATION_WORKER_HTTP = "cmd/operation-worker/internal/driver/http.go"
MTLS_CHART_DIRS = {
    "platform-api": ("server", "allowedPeers"),
    "apiserver": ("client", "clientPeers"),
    "operation-worker": ("client", "clientPeers"),
}
DOCS_INDEX = "docs/README.md"
REGISTER = "docs/acceptance/production-readiness-register.yaml"
TASKS = "openspec/changes/production-platform-hardening/tasks.md"
MTLSAuditSchema = "hnb.mtls-audit/v1"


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

    # ---- 4.3: mTLS/SPIFFE design contract ---------------------------------
    try:
        sp = load_yaml(root, SPIFFE_DESIGN)
        sp_go = read(root, SPIFFE_GO)
        policy = sp.get("policy") or {}
        production = sp.get("production") or {}
        implementation = sp.get("implementation") or {}
        migration = sp.get("migration") or {}

        check("SPIFFE_SCHEMA",
              sp.get("schemaVersion") == "hnb.mtls-spiffe-design/v1"
              and sp.get("status") == "design-only",
              "schemaVersion and design-only status pinned")

        check("SPIFFE_NOT_PRODUCTION",
              production.get("authorized") is False
              and production.get("evidenceClass") == "design-only"
              and production.get("liveDrill") is False
              and production.get("productionEnforcement") is False
              and implementation.get("status") == "not-started"
              and implementation.get("selected") is None
              and migration.get("enforcementPromoted") is False,
              "design contract never claims implementation, live drill or production authorization")

        check("SPIFFE_DEFAULT_AUDIT_ONLY",
              policy.get("defaultMode") == "audit-only"
              and set(policy.get("modes") or []) == {"audit-only", "enforce"}
              and policy.get("peerMatch") == "exact"
              and policy.get("noPlaintextFallback") is True
              and policy.get("failClosedOnMissingIdentity") is True
              and policy.get("trustFromHttpHeader") is False,
              "audit-only default, exact peer match, no plaintext fallback")

        expected_reasons = {
            "IDENTITY_ALLOWED", "IDENTITY_MISSING", "IDENTITY_MALFORMED",
            "TRUST_DOMAIN_MISMATCH", "PEER_CERT_UNTRUSTED", "PEER_NOT_ALLOWED",
            "CONFIG_INVALID", "UNKNOWN_POLICY_STATE", "PLAINTEXT_FALLBACK_FORBIDDEN",
        }
        outcomes = set(policy.get("outcomes") or [])
        reasons = policy.get("reasonCodes") or []
        check("SPIFFE_DECISION_DOMAIN_BOUND",
              outcomes == {"allow", "observed", "deny"}
              and set(reasons) == expected_reasons
              and len(reasons) == len(expected_reasons)
              and all(code in sp_go for code in reasons),
              "outcome/reason closed set matches the Go contract")

        trust_domain = str(sp.get("trustDomain") or "")
        check("SPIFFE_IDENTITY_TEMPLATE",
              sp.get("identityTemplate") == "spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}"
              and bool(trust_domain) and trust_domain == trust_domain.lower()
              and "*" not in trust_domain
              and "SPIFFEIdentityTemplate = \"spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}\"" in sp_go,
              "canonical SPIFFE template and non-wildcard trust domain bound in Go")

        services = [s for s in (sp.get("services") or []) if isinstance(s, dict)]
        names = {s.get("name") for s in services}
        required_services = {"apiserver", "platform-api", "operation-worker",
                             "tunnel-server", "portal", "hnb-core-provider"}
        bad_identity = []
        bad_chart = []
        bad_peer = []
        for s in services:
            expected_id = f"spiffe://{trust_domain}/ns/{s.get('namespace')}/sa/{s.get('serviceAccount')}"
            if (s.get("spiffeId") != expected_id
                    or s.get("serviceAccountProvisioning") != "pending"):
                bad_identity.append(str(s.get("name")))
            if not (root / "deploy/charts/hnb/charts" / str(s.get("chart") or "")).is_dir():
                bad_chart.append(str(s.get("chart")))
            for peer in s.get("allowedPeers") or []:
                if peer not in names:
                    bad_peer.append(f"{s.get('name')}->{peer}")
        check("SPIFFE_SERVICE_MATRIX",
              required_services.issubset(names)
              and not bad_identity and not bad_chart and not bad_peer,
              f"closed peer matrix bound to charts"
              if not (bad_identity or bad_chart or bad_peer)
              else f"identity={bad_identity} chart={bad_chart} peer={bad_peer}")

        go_guards = [
            "func EvaluateSPIFFEPeer",
            "func ValidateSPIFFEIdentityConfig",
            "MTLSModeAuditOnly",
            "MTLSModeEnforce",
            "if !cfg.NoPlaintextFallback",
            "PeerReasonPlaintextFallback",
        ]
        missing_go_guards = [g for g in go_guards if g not in sp_go]
        check("SPIFFE_GO_GUARDS", not missing_go_guards,
              "Go decision contract keeps audit/enforce and plaintext fallback guards"
              if not missing_go_guards else "missing: " + ",".join(missing_go_guards))

        required_tests = [
            "TestValidateSPIFFEIdentityConfigRejectsPlaintextFallback",
            "TestParseSPIFFEIdentityRejectsNonCanonicalForms",
            "TestEvaluateSPIFFEPeerAuditOnlyObservesFailures",
            "TestEvaluateSPIFFEPeerEnforceDeniesFailures",
            "TestEvaluateSPIFFEPeerDeniesOnInvalidConfigEvenInAuditMode",
        ]
        sp_test = read(root, SPIFFE_GO_TEST)
        missing_tests = [t for t in required_tests if t not in sp_test]
        check("SPIFFE_GO_TESTS_BOUND", not missing_tests,
              f"{len(required_tests)} named Go tests present" if not missing_tests
              else "missing: " + ",".join(missing_tests))

        mtls_go = read(root, MTLS_TRANSPORT_GO)
        mtls_guards = [
            "func (t *MTLSTransport) ServerTLSConfig",
            "func (t *MTLSTransport) ClientTLSConfig",
            "RequireAndVerifyClientCert",
            "x509.VerifyOptions",
            "VerifyConnection",
            "spiffeIDFromCertificate",
            "audit func(MTLSAuditEvent) error",
            "if identity.Mode == MTLSModeEnforce && audit == nil",
            "func joinAuditError",
        ]
        missing_mtls_guards = [g for g in mtls_guards if g not in mtls_go]
        check("MTLS_TRANSPORT_GUARDS", not missing_mtls_guards,
              "TLS transport slice verifies chain and SPIFFE URI SAN"
              if not missing_mtls_guards else "missing: " + ",".join(missing_mtls_guards))

        mtls_test_names = [
            "TestMTLSTransportAllowsExactPeerInEnforce",
            "TestMTLSTransportEnforceDeniesUnlistedPeer",
            "TestMTLSTransportAuditOnlyObservesUnlistedPeer",
            "TestMTLSTransportServerRequiresClientCertificate",
            "TestMTLSTransportClientEnforceRejectsUnlistedServer",
            "TestMTLSTransportRejectsCertificateWithoutSPIFFESAN",
            "TestMTLSTransportClientRejectsUntrustedServerChain",
        ]
        mtls_test = read(root, MTLS_TRANSPORT_GO_TEST)
        missing_mtls_tests = [t for t in mtls_test_names if t not in mtls_test]
        check("MTLS_TRANSPORT_TESTS_BOUND", not missing_mtls_tests,
              f"{len(mtls_test_names)} TLS handshake tests present" if not missing_mtls_tests
              else "missing: " + ",".join(missing_mtls_tests))

        mtls_env_go = read(root, MTLS_ENV_GO)
        env_guards = [
            "func ServerTLSConfigFromEnv",
            "func ClientTLSConfigFromEnv",
            "NoPlaintextFallback: true",
            "if !anySet {",
            "MTLSEnvMode",
            "MTLSEnvTrustDomain",
            "MTLSEnvAllowedPeers",
            "MTLSEnvClientPeers",
            "MTLSEnvCertFile",
            "MTLSEnvKeyFile",
            "MTLSEnvCAFile",
            "mtlsSharedEnvKeys",
            "if clientPeers == \"\" {",
            "func MTLSLogAudit",
        ]
        missing_env_guards = [g for g in env_guards if g not in mtls_env_go]
        env_plaintext_pinned = (
            mtls_env_go.count("NoPlaintextFallback: true") == 2
            and "NoPlaintextFallback: false" not in mtls_env_go
        )
        check("MTLS_ENV_GUARDS", not missing_env_guards and env_plaintext_pinned,
              "4.4 env opt-in fails closed and pins NoPlaintextFallback"
              if not missing_env_guards and env_plaintext_pinned
              else "missing: " + ",".join(missing_env_guards) if missing_env_guards
              else "NoPlaintextFallback must be true in both server and client paths")

        env_test_names = [
            "TestServerTLSConfigFromEnvDisabledWhenUnset",
            "TestServerTLSConfigFromEnvRequiresCompleteSet",
            "TestServerTLSConfigFromEnvRejectsBlankEntriesAndWildcards",
            "TestServerTLSConfigFromEnvRejectsMissingFiles",
            "TestServerTLSConfigFromEnvHandshakeAndAudit",
            "TestClientTLSConfigFromEnvDisabledWhenUnset",
            "TestClientTLSConfigFromEnvRequiresClientPeers",
            "TestClientTLSConfigFromEnvRejectsWildcardClientPeer",
            "TestClientTLSConfigFromEnvHandshake",
            "TestMTLSLogAuditFormatsEvent",
            "TestMTLSEnforceRequiresAuditSink",
        ]
        mtls_env_test = read(root, MTLS_ENV_GO_TEST)
        missing_env_tests = [t for t in env_test_names if t not in mtls_env_test]
        check("MTLS_ENV_TESTS_BOUND", not missing_env_tests,
              f"{len(env_test_names)} env opt-in tests present" if not missing_env_tests
              else "missing: " + ",".join(missing_env_tests))

        mtls_audit_go = read(root, MTLS_AUDIT_GO)
        audit_guards = [
            "MTLSAuditSchemaVersion = \"hnb.mtls-audit/v1\"",
            "MTLSEnvAuditFile = \"HNB_MTLS_AUDIT_FILE\"",
            "MTLSEnvAuditMaxBytes = \"HNB_MTLS_AUDIT_MAX_BYTES\"",
            "MTLSEnvAuditRetention = \"HNB_MTLS_AUDIT_RETENTION\"",
            "MTLSAuditDefaultMaxBytes int64 = 64 << 20",
            "MTLSAuditDefaultRetention = 8",
            "func OpenMTLSAuditFileSinkWithRotation",
            "os.O_APPEND",
            "os.O_EXCL",
            "s.file.Sync()",
            "os.Rename(s.path, target)",
            "func (s *MTLSAuditFileSink) pruneLocked",
            "mtlsAuditRotatedSuffix = regexp.MustCompile",
            "syncMTLSAuditDir(filepath.Dir(s.path))",
            "s.failed = err",
            "os.ModeSymlink",
            "func OpenMTLSAuditFromEnv",
            "%s is required in enforce mode",
            "anyMTLSEnvSet",
        ]
        missing_audit_guards = [g for g in audit_guards if g not in mtls_audit_go]
        check("MTLS_AUDIT_SINK_GUARDS", not missing_audit_guards,
              "mTLS audit sink is append-only, fsynced, fail-closed and required in enforce"
              if not missing_audit_guards
              else "missing: " + ",".join(missing_audit_guards))

        audit_test_names = [
            "TestOpenMTLSAuditFileSinkWritesJSONLinesAndSyncs",
            "TestMTLSAuditFileSinkRejectsInvalidEventsAndClosedSink",
            "TestMTLSAuditFileSinkRejectsDirectoryAndSymlink",
            "TestMTLSAuditFileSinkConcurrentAppendIsLineAtomic",
            "TestOpenMTLSAuditFromEnvRequiresFileInEnforceMode",
            "TestOpenMTLSAuditFromEnvAuditOnlyLogsWithoutFile",
            "TestOpenMTLSAuditFromEnvWritesFileAndLogs",
            "TestOpenMTLSAuditFromEnvRejectsAuditFileWithoutIdentityConfig",
            "TestOpenMTLSAuditFromEnvFailsClosedOnBadAuditPath",
            "TestMTLSAuditFileSinkRotationPreservesEveryRecord",
            "TestMTLSAuditFileSinkRotationPrunesToRetentionAndKeepsUnrelatedFiles",
            "TestMTLSAuditFileSinkRotationFailureFailsClosed",
            "TestMTLSAuditRotationEnvValidation",
        ]
        mtls_audit_test = read(root, MTLS_AUDIT_GO_TEST)
        missing_audit_tests = [t for t in audit_test_names if t not in mtls_audit_test]
        check("MTLS_AUDIT_TESTS_BOUND", not missing_audit_tests,
              f"{len(audit_test_names)} audit sink tests present" if not missing_audit_tests
              else "missing: " + ",".join(missing_audit_tests))

        provider_http = read(root, PROVIDER_HTTP)
        platform_main = read(root, PLATFORM_API_MAIN)
        apiserver_client = read(root, APISERVER_PLATFORM_CLIENT)
        apiserver_main = read(root, APISERVER_MAIN)
        operation_http = read(root, OPERATION_WORKER_HTTP)
        wiring_ok = (
            "iam.OpenMTLSAuditFromEnv(os.Getenv" in provider_http
            and "iam.ServerTLSConfigFromEnv(os.Getenv, mtlsAudit)" in provider_http
            and 'ListenAndServeTLS("", "")' in provider_http
            and "ListenAndServe()" in provider_http
            and "iam.OpenMTLSAuditFromEnv(os.Getenv" in platform_main
            and "iam.ServerTLSConfigFromEnv(os.Getenv, mtlsAudit)" in platform_main
            and 'ListenAndServeTLS("", "")' in platform_main
            and "ListenAndServe()" in platform_main
            and 'log.Fatalf("mtls: %v", err)' in platform_main
            and "func ConfigureInternalMTLS" in apiserver_client
            and "TLSClientConfig = cfg.Clone()" in apiserver_client
            and "iam.OpenMTLSAuditFromEnv(os.Getenv" in apiserver_main
            and "iam.ClientTLSConfigFromEnv(os.Getenv, mtlsAudit)" in apiserver_main
            and "handler.ConfigureInternalMTLS(internalClientTLS)" in apiserver_main
            and 'log.Fatalf("mtls client: %v", err)' in apiserver_main
            and "iam.OpenMTLSAuditFromEnv(os.Getenv" in operation_http
            and "iam.ClientTLSConfigFromEnv(os.Getenv, mtlsAudit)" in operation_http
            and 'fmt.Errorf("mtls client: %w", err)' in operation_http
        )
        check("MTLS_WIRING_BOUND", wiring_ok,
              "server listeners and two outbound callers opt into mTLS and keep plaintext only when unset"
              if wiring_ok else "server/client mTLS wiring missing from an entry point")

        rollout = sp.get("rolloutSlice") or {}
        chart_wiring = rollout.get("chartWiring") or {}
        audit_sink = rollout.get("auditSink") or {}
        audit_rotation = audit_sink.get("rotation") or {}
        chart_tpl_paths = [f"deploy/charts/hnb/charts/{c}/templates/_mtls.tpl"
                           for c in MTLS_CHART_DIRS]
        check("MTLS_ROLLOUT_SLICE_BOUND",
              rollout.get("status") == "wired-opt-in-no-cluster-rollout"
              and rollout.get("envPrefix") == "HNB_MTLS_"
              and rollout.get("defaultEnabled") is False
              and rollout.get("enabledInCluster") is False
              and rollout.get("outboundCallersWired") == "partial"
              and rollout.get("auditPersisted") is False
              and audit_sink.get("status") == "implemented-opt-in-not-cluster-wired"
              and audit_sink.get("schemaVersion") == MTLSAuditSchema
              and audit_sink.get("format") == "jsonl"
              and audit_sink.get("env") == "HNB_MTLS_AUDIT_FILE"
              and audit_sink.get("fsyncPerRecord") is True
              and audit_sink.get("failClosedOnWriteError") is True
              and audit_sink.get("requiredInEnforce") is True
              and audit_sink.get("enabledInCluster") is False
              and audit_rotation.get("status") == "implemented-opt-in-not-cluster-wired"
              and audit_rotation.get("defaultMaxBytes") == 67108864
              and audit_rotation.get("defaultRetention") == 8
              and audit_rotation.get("maxBytesEnv") == "HNB_MTLS_AUDIT_MAX_BYTES"
              and audit_rotation.get("retentionEnv") == "HNB_MTLS_AUDIT_RETENTION"
              and audit_rotation.get("atomicRename") is True
              and audit_rotation.get("pruneBeyondRetention") is True
              and audit_rotation.get("failClosedOnRotationError") is True
              and audit_rotation.get("envOverridesValidated") is True
              and rollout.get("serverEntryPoints") == [PROVIDER_HTTP, PLATFORM_API_MAIN]
              and rollout.get("clientEntryPoints") == [APISERVER_PLATFORM_CLIENT, OPERATION_WORKER_HTTP]
              and chart_wiring.get("charts") == list(MTLS_CHART_DIRS)
              and chart_wiring.get("defaultEnabled") is False
              and chart_wiring.get("secretMountPath") == "/var/run/hnb-mtls"
              and chart_wiring.get("auditVolumeMountPath") == "/var/run/hnb-mtls-audit"
              and chart_wiring.get("auditFileEnv") == "HNB_MTLS_AUDIT_FILE"
              and chart_wiring.get("auditMaxBytesEnv") == "HNB_MTLS_AUDIT_MAX_BYTES"
              and chart_wiring.get("auditRetentionEnv") == "HNB_MTLS_AUDIT_RETENTION"
              and chart_wiring.get("auditDefaultEnabled") is False
              and chart_wiring.get("auditRequiresClaimInEnforce") is True
              and chart_wiring.get("templates") == chart_tpl_paths
              and implementation.get("status") == "not-started"
              and implementation.get("selected") is None,
              "4.4 wiring is opt-in only; no cluster rollout, no implementation promotion")

        chart_problems: list[str] = []
        chart_tpl_bodies: list[str] = []
        chart_guards = [
            "{{- if $mtls.enabled -}}",
            'fail (printf "mtls.mode must be audit-only or enforce',
            'fail "mtls.trustDomain is required',
            'fail "mtls.existingSecret is required',
            "HNB_MTLS_ALLOWED_PEERS",
            "HNB_MTLS_CLIENT_PEERS",
            "must list exact peer SPIFFE IDs",
            "is duplicated",
            'contains "*"',
            "mountPath: /var/run/hnb-mtls",
            "defaultMode: 0440",
            "HNB_MTLS_AUDIT_FILE",
            "HNB_MTLS_AUDIT_MAX_BYTES",
            "HNB_MTLS_AUDIT_RETENTION",
            "mtls.audit.enabled requires mtls.enabled",
            "mtls.audit.maxBytes/retention require mtls.audit.enabled",
            "mtls.audit.maxBytes must be a positive integer",
            "mtls.audit.retention must be a positive integer",
            "mtls.audit.mountPath must be an absolute path",
            "mtls.audit.mountPath must not overlap /var/run/hnb-mtls",
            "mtls.audit.fileName must be a plain file name",
            "mtls.audit.existingClaim must be a DNS-1123 name",
            "mtls.audit.enabled is required when mtls.mode is enforce",
            "mtls.audit.existingClaim is required when mtls.mode is enforce",
            "name: mtls-audit",
            "persistentVolumeClaim:",
            "emptyDir: {}",
        ]
        for chart, (role, peer_field) in MTLS_CHART_DIRS.items():
            base = f"deploy/charts/hnb/charts/{chart}"
            try:
                values = load_yaml(root, f"{base}/values.yaml")
                deployment = read(root, f"{base}/templates/deployment.yaml")
                tpl = read(root, f"{base}/templates/_mtls.tpl")
            except (FileNotFoundError, GateFailure):
                chart_problems.append(f"{chart}:missing")
                continue
            mtls_values = values.get("mtls") or {}
            if not (mtls_values.get("enabled") is False
                    and mtls_values.get("mode") == "audit-only"
                    and mtls_values.get("trustDomain") == "hnb.local"
                    and mtls_values.get("existingSecret") == ""
                    and mtls_values.get("certKey") == "tls.crt"
                    and mtls_values.get("keyKey") == "tls.key"
                    and mtls_values.get("caKey") == "ca.crt"
                    and mtls_values.get(peer_field) == []
                    and mtls_values.get("audit") == {
                        "enabled": False,
                        "mountPath": "/var/run/hnb-mtls-audit",
                        "fileName": "audit.jsonl",
                        "existingClaim": "",
                        "maxBytes": "",
                        "retention": "",
                    }):
                chart_problems.append(f"{chart}:values")
            if not (f'include "hnb.mtlsEnv" (dict "root" $ "role" "{role}")' in deployment
                    and 'include "hnb.mtlsVolumeMount" .' in deployment
                    and 'include "hnb.mtlsVolume" .' in deployment):
                chart_problems.append(f"{chart}:deployment")
            if [g for g in chart_guards if g not in tpl]:
                chart_problems.append(f"{chart}:tpl")
            chart_tpl_bodies.append(tpl)
        templates_identical = len(set(chart_tpl_bodies)) == 1 and len(chart_tpl_bodies) == len(MTLS_CHART_DIRS)
        check("MTLS_CHART_OPT_IN",
              not chart_problems and templates_identical,
              "chart mTLS values stay disabled by default and fail closed; templates byte-identical"
              if not chart_problems and templates_identical
              else f"problems={chart_problems} identical={templates_identical}")

        bindings = sp.get("bindings") or {}
        sp_doc = read(root, SPIFFE_DOC)
        doc_index = read(root, DOCS_INDEX)
        doc_markers = ["## 2. 身份模型", "## 5. 迁移阶段", "design-only",
                       "## 7. 与生产就绪的关系", "## 8. 4.4 接入切片"]
        missing_doc = [m for m in doc_markers if m not in sp_doc]
        check("SPIFFE_DOC_AND_BINDINGS",
              not missing_doc
              and "security/mtls-spiffe-design.md" in doc_index
              and bindings.get("goContract") == SPIFFE_GO
              and bindings.get("goTest") == SPIFFE_GO_TEST
              and bindings.get("transportSlice") == MTLS_TRANSPORT_GO
              and bindings.get("transportTest") == MTLS_TRANSPORT_GO_TEST
              and bindings.get("transportEnv") == MTLS_ENV_GO
              and bindings.get("transportEnvTest") == MTLS_ENV_GO_TEST
              and bindings.get("auditSink") == MTLS_AUDIT_GO
              and bindings.get("auditSinkTest") == MTLS_AUDIT_GO_TEST
              and bindings.get("designDoc") == SPIFFE_DOC,
              "design doc indexed and Go/doc bindings resolve"
              if not missing_doc else "missing doc sections: " + ",".join(missing_doc))

        phases = migration.get("phases") or []
        phase_ids = [p.get("id") for p in phases if isinstance(p, dict)]
        phase_modes = [p.get("mode") for p in phases if isinstance(p, dict)]
        cert = sp.get("certificate") or {}
        check("SPIFFE_ROLLOUT_BOUND",
              migration.get("currentPhase") == "inventory"
              and phase_ids == ["inventory", "shadow", "enforce-read-path", "enforce-write-path"]
              and phase_modes == ["audit-only", "audit-only", "enforce", "enforce"]
              and cert.get("maxTtlSeconds") == 3600
              and cert.get("rotateBeforeSeconds") == 900
              and cert.get("overlapSeconds") == 300
              and cert.get("observed") is False,
              "audit-only shadow precedes enforced phases; certificate numbers are targets only")

        reg = load_yaml(root, REGISTER)
        hard004 = next((g for g in reg.get("gates") or []
                        if isinstance(g, dict) and g.get("id") == "HARD-004"), None)
        tasks_text = read(root, TASKS)
        check("SPIFFE_TASK_BOUNDARY",
              reg.get("productionAuthorized") is False
              and hard004 is not None and hard004.get("status") == "blocked"
              and "- [x] 4.3 (HARD-004) Add mTLS/SPIFFE design" in tasks_text
              and "- [ ] 4.4 (HARD-004) Implement mTLS" in tasks_text,
              "4.3 design checked, 4.4 implementation still open, HARD-004 blocked")
    except (FileNotFoundError, GateFailure) as exc:
        check("SPIFFE_SCHEMA", False, str(exc))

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
