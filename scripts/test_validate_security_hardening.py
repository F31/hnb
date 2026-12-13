#!/usr/bin/env python3
"""Negative-control tests for validate_security_hardening.py (4.7 / 4.8).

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
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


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
        self.assertEqual(result["checkCount"], 24)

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


if __name__ == "__main__":
    unittest.main()
