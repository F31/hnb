#!/usr/bin/env python3
"""Negative-control tests for validate_security_hardening.py (4.3 / 4.7 / 4.8).

Every test clones the relevant real files into a temp root, mutates ONE thing,
and asserts the gate fails that check. One positive test proves coherence.
Run: cd scripts && python3 -m unittest -v test_validate_security_hardening
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

import yaml

from validate_security_hardening import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "pkg/iam/agent_session_source.go",
    "pkg/iam/agent_session_source_test.go",
    "cmd/apiserver/internal/handler/agent_enrollment.go",
    "pkg/tunnel/client.go",
    "pkg/tunnel/client_test.go",
    "pkg/tunnel/server.go",
    "pkg/iam/key_manifest.go",
    "pkg/iam/key_manifest_test.go",
    "cmd/apiserver/internal/router/router.go",
    "docs/acceptance/reports/20261017-agent-session-rotation-revocation.md",
    "database/postgresql/migrations/025_runtime_intent_audit.sql",
    "cmd/platform-api/internal/api/server.go",
    "docs/security/threat-model.yaml",
    "docs/security/security-audit-evidence.yaml",
    "pkg/iam/spiffe_identity.go",
    "pkg/iam/spiffe_identity_test.go",
    "pkg/iam/mtls_transport.go",
    "pkg/iam/mtls_transport_test.go",
    "pkg/iam/mtls_env.go",
    "pkg/iam/mtls_env_test.go",
    "pkg/iam/mtls_audit.go",
    "pkg/iam/mtls_audit_test.go",
    "pkg/providerruntime/httpserver.go",
    "cmd/platform-api/main.go",
    "cmd/apiserver/internal/handler/platform_client.go",
    "cmd/apiserver/main.go",
    "cmd/operation-worker/internal/driver/http.go",
    "deploy/charts/hnb/charts/platform-api/values.yaml",
    "deploy/charts/hnb/charts/platform-api/templates/_mtls.tpl",
    "deploy/charts/hnb/charts/platform-api/templates/deployment.yaml",
    "deploy/charts/hnb/charts/apiserver/values.yaml",
    "deploy/charts/hnb/charts/apiserver/templates/_mtls.tpl",
    "deploy/charts/hnb/charts/apiserver/templates/deployment.yaml",
    "deploy/charts/hnb/charts/operation-worker/values.yaml",
    "deploy/charts/hnb/charts/operation-worker/templates/_mtls.tpl",
    "deploy/charts/hnb/charts/operation-worker/templates/deployment.yaml",
    "docs/security/mtls-spiffe-design.yaml",
    "docs/security/mtls-spiffe-design.md",
    "docs/README.md",
    "docs/acceptance/production-readiness-register.yaml",
    "openspec/changes/production-platform-hardening/tasks.md",
]

# The gate binds the design's chart names to real chart directories. Unit tests
# clone directory markers only; the real-tree gate run still checks the actual
# chart tree.
SPIFFE_CHART_DIRS = [
    "apiserver", "platform-api", "operation-worker",
    "tunnel-server", "portal", "hnb-core-provider",
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)
    for chart in SPIFFE_CHART_DIRS:
        (root / "deploy/charts/hnb/charts" / chart).mkdir(parents=True, exist_ok=True)


class SecurityHardeningTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _fresh(self) -> None:
        for child in list(self.root.iterdir()):
            shutil.rmtree(child) if child.is_dir() else child.unlink()
        clone_tree(self.root)

    def _edit(self, rel: str, old: str, new: str, *, all_occurrences: bool = False) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        count = text.count(old)
        p.write_text(text.replace(old, new) if all_occurrences
                     else text.replace(old, new, 1), encoding="utf-8")
        if all_occurrences:
            self.assertGreaterEqual(count, 1)

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"],
                      f"expected {code}, got {result['failures']}")

    # ---- positive control -------------------------------------------------
    def test_coherent_tree_passes(self) -> None:
        clone_tree(self.root)
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 44)

    # ---- 4.7 rotation -----------------------------------------------------
    def test_half_life_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/agent_session_source.go", "remaining / 2", "remaining")
        self._assert_fails("ROTATION_HALF_LIFE")

    def test_force_reenroll_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/agent_session_source.go", "ForceReenroll", "NoReenroll",
                   all_occurrences=True)
        self._assert_fails("FORCE_REENROLL")

    def test_rotation_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/agent_session_source_test.go",
                   "TestAgentSessionTokenSourceForceReenrollWithRotatedSecret",
                   "TestRemovedForceReenroll")
        self._assert_fails("ROTATION_TESTS_BOUND")

    # ---- 4.7 revocation ---------------------------------------------------
    def test_revoke_exact_match_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/tunnel/client.go",
                   "func (ts *TunnelServer) Revoke(tenantID, clusterID string)",
                   "func (ts *TunnelServer) RevokeAll()")
        self._assert_fails("REVOKE_EXACT_MATCH")

    def test_revoke_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/tunnel/client_test.go",
                   "TestTunnelRevokeClosesOnlyTheExactTenantConnection",
                   "TestRemovedRevokeScope")
        self._assert_fails("REVOKE_TEST_BOUND")

    def test_revoke_endpoint_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/apiserver/internal/router/router.go",
                   "DELETE /api/v1/resources/clusters/{id}/agent-session",
                   "DELETE /api/v1/resources/clusters/{id}/noop")
        self._assert_fails("REVOKE_ENDPOINT")

    def test_close_revoked_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/tunnel/server.go",
                   "func (ac *AgentConnection) CloseRevoked()",
                   "func (ac *AgentConnection) KeepOpen()")
        self._assert_fails("CLOSE_REVOKED")

    # ---- 4.7 key overlap --------------------------------------------------
    def test_key_overlap_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/key_manifest.go", "is outside its valid window",
                   "is now ignored", all_occurrences=True)
        self._assert_fails("KEY_OVERLAP_WINDOW")

    # ---- 4.8 audit trail --------------------------------------------------
    def test_audit_column_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("database/postgresql/migrations/025_runtime_intent_audit.sql",
                   "trace_id TEXT", "removed_trace TEXT")
        self._assert_fails("AUDIT_COLUMNS_PRESENT")

    def test_immutable_trigger_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("database/postgresql/migrations/025_runtime_intent_audit.sql",
                   "security_audit_events_immutable", "security_audit_events_mutable",
                   all_occurrences=True)
        self._assert_fails("AUDIT_IMMUTABLE_TRIGGER")

    def test_deny_reason_code_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/platform-api/internal/api/server.go",
                   'Decision: "deny", ReasonCode:', 'Decision: "deny", NoCode:',
                   all_occurrences=True)
        self._assert_fails("AUDIT_DENY_REASON_CODE")

    # ---- 4.8 review checklist ---------------------------------------------
    def test_threat_distribution_drift_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/security/security-audit-evidence.yaml"
        doc = yaml.safe_load(p.read_text(encoding="utf-8"))
        doc["threatModel"]["statusDistribution"]["gap"] = 0
        p.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
        self._assert_fails("THREAT_DISTRIBUTION_MATCH")

    def test_open_threat_promotion_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/security/security-audit-evidence.yaml"
        text = p.read_text(encoding="utf-8").replace(
            "- id: T-013\n      status: gap", "- id: T-013\n      status: enforced", 1)
        p.write_text(text, encoding="utf-8")
        self._assert_fails("OPEN_THREATS_HONEST")

    def test_false_approver_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/security-audit-evidence.yaml",
                   "approver: null", "approver: external-auditor")
        self._assert_fails("REVIEW_NOT_CERTIFIED")

    def test_false_external_audit_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/security-audit-evidence.yaml",
                   "externalAudit: false", "externalAudit: true")
        self._assert_fails("REVIEW_NOT_CERTIFIED")

    def test_drill_test_ref_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/security-audit-evidence.yaml",
                   "TestTunnelRevokeClosesOnlyTheExactTenantConnection",
                   "TestRemovedDrill")
        self._assert_fails("DRILL_TESTS_BOUND")

    def test_evidence_schema_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/security-audit-evidence.yaml",
                   "hnb.security-audit-evidence/v1", "hnb.security-audit-evidence/v2")
        self._assert_fails("EVIDENCE_SCHEMA")

    # ---- 4.3 mTLS/SPIFFE design -----------------------------------------
    def test_spiffe_schema_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "hnb.mtls-spiffe-design/v1", "hnb.mtls-spiffe-design/v2")
        self._assert_fails("SPIFFE_SCHEMA")

    def test_spiffe_false_production_claim_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "authorized: false", "authorized: true")
        self._assert_fails("SPIFFE_NOT_PRODUCTION")

    def test_spiffe_forced_enforce_default_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "defaultMode: audit-only", "defaultMode: enforce")
        self._assert_fails("SPIFFE_DEFAULT_AUDIT_ONLY")

    def test_spiffe_plaintext_fallback_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "noPlaintextFallback: true", "noPlaintextFallback: false")
        self._assert_fails("SPIFFE_DEFAULT_AUDIT_ONLY")

    def test_spiffe_wildcard_peer_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "allowedPeers: [apiserver]", "allowedPeers: ['*']")
        self._assert_fails("SPIFFE_SERVICE_MATRIX")

    def test_spiffe_go_plaintext_guard_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/spiffe_identity.go",
                   "if !cfg.NoPlaintextFallback {", "if false {")
        self._assert_fails("SPIFFE_GO_GUARDS")

    def test_spiffe_reason_code_removal_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/security/mtls-spiffe-design.yaml"
        doc = yaml.safe_load(p.read_text(encoding="utf-8"))
        doc["policy"]["reasonCodes"].remove("IDENTITY_MISSING")
        p.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
        self._assert_fails("SPIFFE_DECISION_DOMAIN_BOUND")

    def test_spiffe_identity_template_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}",
                   "spiffe://{trust_domain}/ns/{namespace}/{service_account}")
        self._assert_fails("SPIFFE_IDENTITY_TEMPLATE")

    def test_spiffe_doc_section_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.md",
                   "## 5. 迁移阶段（audit-only → enforce）",
                   "## 5. 迁移计划（audit-only → enforce）")
        self._assert_fails("SPIFFE_DOC_AND_BINDINGS")

    def test_spiffe_early_enforce_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/security/mtls-spiffe-design.yaml"
        doc = yaml.safe_load(p.read_text(encoding="utf-8"))
        doc["migration"]["phases"][1]["mode"] = "enforce"
        p.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
        self._assert_fails("SPIFFE_ROLLOUT_BOUND")

    def test_spiffe_implementation_task_promotion_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("openspec/changes/production-platform-hardening/tasks.md",
                   "- [ ] 4.4 (HARD-004) Implement mTLS",
                   "- [x] 4.4 (HARD-004) Implement mTLS")
        self._assert_fails("SPIFFE_TASK_BOUNDARY")

    # ---- 4.4 mTLS transport slice ----------------------------------------
    def test_mtls_transport_client_auth_downgrade_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_transport.go",
                   "RequireAndVerifyClientCert", "RequestClientCert")
        self._assert_fails("MTLS_TRANSPORT_GUARDS")

    def test_mtls_transport_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_transport_test.go",
                   "TestMTLSTransportAuditOnlyObservesUnlistedPeer",
                   "TestRemovedAuditOnlyPeer")
        self._assert_fails("MTLS_TRANSPORT_TESTS_BOUND")

    # ---- 4.4 env opt-in wiring -------------------------------------------
    def test_mtls_env_plaintext_enable_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_env.go",
                   "NoPlaintextFallback: true", "NoPlaintextFallback: false",
                   all_occurrences=True)
        self._assert_fails("MTLS_ENV_GUARDS")

    def test_mtls_env_opt_in_guard_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_env.go", "if !anySet {", "if false {")
        self._assert_fails("MTLS_ENV_GUARDS")

    def test_mtls_env_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_env_test.go",
                   "TestServerTLSConfigFromEnvHandshakeAndAudit",
                   "TestRemovedEnvHandshake")
        self._assert_fails("MTLS_ENV_TESTS_BOUND")

    def test_mtls_provider_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/providerruntime/httpserver.go",
                   "iam.ServerTLSConfigFromEnv(os.Getenv",
                   "iam.ServerTLSConfigFromEnv(nil")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_platform_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/platform-api/main.go",
                   'errCh <- server.ListenAndServeTLS("", "")',
                   "errCh <- server.ListenAndServe()")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_rollout_cluster_enable_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "enabledInCluster: false", "enabledInCluster: true")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")

    def test_mtls_client_peers_guard_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_env.go",
                   'if clientPeers == "" {', "if false {")
        self._assert_fails("MTLS_ENV_GUARDS")

    def test_mtls_apiserver_client_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/apiserver/main.go",
                   "handler.ConfigureInternalMTLS(internalClientTLS)",
                   "handler.ConfigureInternalMTLS(nil)")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_operation_worker_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/operation-worker/internal/driver/http.go",
                   "iam.ClientTLSConfigFromEnv(os.Getenv",
                   "iam.ClientTLSConfigFromEnv(nil")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_rollout_outbound_claim_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "outboundCallersWired: partial",
                   "outboundCallersWired: complete")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")

    # ---- 4.4 chart opt-in -------------------------------------------------
    def test_mtls_chart_default_enable_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/platform-api/values.yaml",
                   "mtls:\n  enabled: false", "mtls:\n  enabled: true")
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_peer_guard_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/apiserver/templates/_mtls.tpl",
                   'contains "*"', 'contains "!"')
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_volume_mount_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/platform-api/templates/deployment.yaml",
                   'include "hnb.mtlsVolumeMount" .',
                   'include "hnb.natsAccountMounts" .')
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_template_divergence_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/operation-worker/templates/_mtls.tpl",
                   "mountPath: /var/run/hnb-mtls", "mountPath: /var/run/hnb-mtls-alt")
        self._assert_fails("MTLS_CHART_OPT_IN")


    # ---- 4.4 audit sink ---------------------------------------------------
    def test_mtls_audit_sink_append_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "os.O_APPEND", "os.O_TRUNC",
                   all_occurrences=True)
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_sink_sync_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "s.file.Sync()", "nil",
                   all_occurrences=True)
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_enforce_file_requirement_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "%s is required in enforce mode",
                   "audit file is optional")
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_symlink_guard_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "os.ModeSymlink", "0",
                   all_occurrences=True)
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit_test.go",
                   "TestOpenMTLSAuditFileSinkWritesJSONLinesAndSyncs",
                   "TestRemovedAuditSink")
        self._assert_fails("MTLS_AUDIT_TESTS_BOUND")

    def test_mtls_transport_enforce_audit_guard_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_transport.go",
                   "if identity.Mode == MTLSModeEnforce && audit == nil {",
                   "if false {")
        self._assert_fails("MTLS_TRANSPORT_GUARDS")

    def test_mtls_transport_audit_error_join_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_transport.go",
                   "func joinAuditError(primary, auditErr error) error {",
                   "func removedAuditErrorJoin() error {")
        self._assert_fails("MTLS_TRANSPORT_GUARDS")

    def test_mtls_provider_audit_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/providerruntime/httpserver.go",
                   "iam.OpenMTLSAuditFromEnv(os.Getenv",
                   "iam.OpenMTLSAuditFromEnv(nil")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_platform_audit_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/platform-api/main.go",
                   "iam.ServerTLSConfigFromEnv(os.Getenv, mtlsAudit)",
                   "iam.ServerTLSConfigFromEnv(os.Getenv, nil)")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_apiserver_audit_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/apiserver/main.go",
                   "iam.OpenMTLSAuditFromEnv(os.Getenv",
                   "iam.OpenMTLSAuditFromEnv(nil")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_operation_worker_audit_wiring_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/operation-worker/internal/driver/http.go",
                   "iam.ClientTLSConfigFromEnv(os.Getenv, mtlsAudit)",
                   "iam.ClientTLSConfigFromEnv(os.Getenv, nil)")
        self._assert_fails("MTLS_WIRING_BOUND")

    def test_mtls_audit_sink_enforce_requirement_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "requiredInEnforce: true", "requiredInEnforce: false")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")

    def test_mtls_audit_sink_cluster_enable_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "fsyncPerRecord: true", "fsyncPerRecord: false")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")

    def test_mtls_chart_wiring_claim_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "charts: [platform-api, apiserver, operation-worker]",
                   "charts: [platform-api, apiserver, operation-worker, tunnel-server]")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")


    def test_mtls_chart_enforce_audit_guard_removed_rejected(self) -> None:
        clone_tree(self.root)
        for chart in ("platform-api", "apiserver", "operation-worker"):
            self._edit(f"deploy/charts/hnb/charts/{chart}/templates/_mtls.tpl",
                       'fail "mtls.audit.enabled is required when mtls.mode is enforce"',
                       'fail "enforce does not need audit"')
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_audit_env_removed_rejected(self) -> None:
        clone_tree(self.root)
        for chart in ("platform-api", "apiserver", "operation-worker"):
            self._edit(f"deploy/charts/hnb/charts/{chart}/templates/_mtls.tpl",
                       "- name: HNB_MTLS_AUDIT_FILE",
                       "- name: HNB_MTLS_AUDIT_OTHER")
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_audit_default_enable_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/platform-api/values.yaml",
                   "  audit:\n    enabled: false",
                   "  audit:\n    enabled: true")
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_audit_claim_requirement_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "auditRequiresClaimInEnforce: true",
                   "auditRequiresClaimInEnforce: false")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")


    def test_mtls_audit_rotation_fail_closed_claim_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/security/mtls-spiffe-design.yaml",
                   "failClosedOnRotationError: true",
                   "failClosedOnRotationError: false")
        self._assert_fails("MTLS_ROLLOUT_SLICE_BOUND")

    def test_mtls_audit_rotation_o_excl_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "os.O_EXCL", "0")
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_rotation_rename_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit.go", "os.Rename(s.path, target)",
                   "error(nil)")
        self._assert_fails("MTLS_AUDIT_SINK_GUARDS")

    def test_mtls_audit_rotation_test_removed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/mtls_audit_test.go",
                   "TestMTLSAuditFileSinkRotationFailureFailsClosed",
                   "TestRemovedRotationFailure")
        self._assert_fails("MTLS_AUDIT_TESTS_BOUND")

    def test_mtls_chart_audit_rotation_env_guard_removed_rejected(self) -> None:
        clone_tree(self.root)
        for chart in ("platform-api", "apiserver", "operation-worker"):
            self._edit(f"deploy/charts/hnb/charts/{chart}/templates/_mtls.tpl",
                       "- name: HNB_MTLS_AUDIT_MAX_BYTES",
                       "- name: HNB_MTLS_AUDIT_OTHER")
        self._assert_fails("MTLS_CHART_OPT_IN")

    def test_mtls_chart_audit_rotation_default_claimed_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/platform-api/values.yaml",
                   '    maxBytes: ""\n    retention: ""',
                   '    maxBytes: "1024"\n    retention: ""')
        self._assert_fails("MTLS_CHART_OPT_IN")


if __name__ == "__main__":
    unittest.main()
