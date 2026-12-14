#!/usr/bin/env python3
"""Negative-control tests for validate_external_identity.py (HARD-004 / 4.1).

Every test copies the relevant files into a temp root, mutates ONE thing, and
asserts the gate fails the corresponding check. Positive test proves a coherent
tree passes. The runtime contract stays pure Go; this is test-layer only.

Run: cd scripts && python3 -m unittest -v test_validate_external_identity
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_external_identity import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "pkg/iam/external_identity.go",
    "pkg/iam/external_identity_test.go",
    "deploy/rbac/external-idp-contract.yaml",
    "deploy/rbac/oidc-config-reference.yaml",
    "docs/deployment/external-identity.md",
    "docs/README.md",
]

CONTRACT = "pkg/iam/external_identity.go"
CONTRACT_TEST = "pkg/iam/external_identity_test.go"
CONFIG = "deploy/rbac/external-idp-contract.yaml"
DOC = "docs/deployment/external-identity.md"


class ExternalIdentityGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        for rel in FILES:
            dst = self.root / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(SOURCE / rel, dst)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _edit(self, rel: str, old: str, new: str, count: int = 1) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        path.write_text(text.replace(old, new, count), encoding="utf-8")

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"], f"expected {code}, got {result['failures']}")

    # ---- positive control -------------------------------------------------
    def test_coherent_tree_passes(self) -> None:
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 28)

    # ---- closed sets ------------------------------------------------------
    def test_kind_removed_rejected(self) -> None:
        self._edit(CONTRACT, 'ProviderSSO  ProviderKind = "sso"', 'ProviderSSO  ProviderKind = "saml"')
        self._assert_fails("KIND_SSO")

    def test_kind_set_shrunk_rejected(self) -> None:
        self._edit(CONTRACT, "[]ProviderKind{ProviderOIDC, ProviderLDAP, ProviderSSO}",
                   "[]ProviderKind{ProviderOIDC, ProviderLDAP}")
        self._assert_fails("ALL_PROVIDER_KINDS")

    # ---- stdlib-only ------------------------------------------------------
    def test_external_dependency_rejected(self) -> None:
        self._edit(CONTRACT, '\t"strings"\n)', '\t"strings"\n\t"github.com/F31/hnb/pkg/iam"\n)')
        self._assert_fails("CONTRACT_STDLIB_ONLY")

    # ---- fail-closed guards -----------------------------------------------
    def test_inline_secret_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, "if !schemeRef(c.ClientSecretRef) {", "if false {")
        self._assert_fails("REJECT_INLINE_SECRET")

    def test_oidc_https_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, 'kind == ProviderOIDC && u.Scheme != "https"', "false")
        self._assert_fails("OIDC_HTTPS_REQUIRED")

    def test_ttl_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, "if c.SessionTTLSeconds <= 0 {", "if false {")
        self._assert_fails("SESSION_TTL_POSITIVE")

    def test_duplicate_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, "if seen[group] {", "if false {")
        self._assert_fails("GROUP_MAPPING_FAIL_CLOSED")

    def test_new_login_guard_removed_rejected(self) -> None:
        self._edit(CONTRACT, "if !idpAvailable || !idpReachable {", "if false {")
        self._assert_fails("NEW_LOGIN_FAIL_CLOSED")

    # ---- named tests ------------------------------------------------------
    def test_named_test_removed_rejected(self) -> None:
        self._edit(CONTRACT_TEST, "func TestExternalIdentityRejectsInlineCredential(",
                   "func TestInlineCredential(")
        self._assert_fails("CONTRACT_TESTS_BOUND")

    # ---- config parity ----------------------------------------------------
    def test_config_kind_drift_rejected(self) -> None:
        self._edit(CONFIG, "  - oidc\n  - ldap\n  - sso\n", "  - oidc\n  - ldap\n", count=1)
        self._assert_fails("CONFIG_KINDS_PARITY")

    def test_config_role_drift_rejected(self) -> None:
        self._edit(CONFIG, "  - cluster-viewer\n  - project-admin", "  - cluster-viewer\n  - project-editor", count=1)
        self._assert_fails("CONFIG_ROLE_PARITY")

    def test_config_production_claim_rejected(self) -> None:
        # The comment also mentions productionAuthorized; replace the real field.
        self._edit(CONFIG, "status: reference\nproductionAuthorized: false",
                   "status: reference\nproductionAuthorized: true")
        self._assert_fails("CONFIG_NOT_PRODUCTION")

    def test_config_inline_secret_rejected(self) -> None:
        self._edit(CONFIG, "clientSecretRef: vault://hnb/idp/console-secret",
                   "clientSecretRef: plaintext-password")
        self._assert_fails("CONFIG_SAMPLE_dex-lab")

    def test_config_wildcard_mapping_rejected(self) -> None:
        self._edit(CONFIG, "        scopeId: p1", "        scopeId: '*'")
        self._assert_fails("CONFIG_MAPPING_dex-lab_proj-team")

    # ---- doc boundary -----------------------------------------------------
    def test_doc_missing_rejected(self) -> None:
        (self.root / DOC).unlink()
        self._assert_fails("DOC_EXISTS")

    def test_doc_boundary_removed_rejected(self) -> None:
        self._edit(DOC, "not a live IdP integration", "a live IdP integration")
        self._assert_fails("DOC_BOUNDARY")

    def test_doc_index_removed_rejected(self) -> None:
        self._edit("docs/README.md", "- [External identity contract](deployment/external-identity.md)",
                   "- [Removed]")
        self._assert_fails("DOC_INDEXED")


if __name__ == "__main__":
    unittest.main()
