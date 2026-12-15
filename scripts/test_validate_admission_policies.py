#!/usr/bin/env python3
"""Negative-control tests for validate_admission_policies.py (HARD-004 / 4.5).

Every test clones the relevant real files into a temp root, mutates ONE thing,
and asserts the gate fails the corresponding check. One positive test proves
coherence.

Run: cd scripts && python3 -m unittest -v test_validate_admission_policies
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_admission_policies import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "deploy/policies/kyverno/image-source.yaml",
    "deploy/policies/kyverno/tenant-namespace.yaml",
    "deploy/policies/kyverno/require-pdb.yaml",
    "deploy/policies/kyverno/tenant-quota.yaml",
    "deploy/policies/opa/image-source.yaml",
    "deploy/policies/opa/tenant-namespace.yaml",
    "deploy/policies/opa/require-pdb.yaml",
    "deploy/policies/opa/tenant-quota.yaml",
    "deploy/policies/opa/sync-config.yaml",
    "docs/security/admission-policies.yaml",
    "docs/security/admission-policies.md",
    "docs/README.md",
    "docs/acceptance/production-readiness-register.yaml",
    "openspec/changes/production-platform-hardening/tasks.md",
    "pkg/tenantlabels/labels.go",
    "pkg/tenantlabels/labels_test.go",
    "cmd/kubernetes-provider/internal/provider/provider.go",
    "cmd/kubernetes-provider/internal/provider/tenant_labels_test.go",
    "pkg/network/tenant_namespace_labels.go",
    "pkg/network/kubeovn_tenant.go",
    "pkg/network/cilium_tenant.go",
    "pkg/network/calico_tenant.go",
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


class AdmissionPolicyGateTests(unittest.TestCase):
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
        p.write_text(text.replace(old, new) if all_occurrences
                     else text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"],
                      f"expected {code}, got {result['failures']}")

    def test_coherent_tree_passes(self) -> None:
        self._fresh()
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 11)

    # ---- contract / non-application boundary -----------------------------
    def test_policy_enforce_promotion_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/image-source.yaml",
                   "validationFailureAction: Audit",
                   "validationFailureAction: Enforce")
        self._assert_fails("POLICY_STRUCTURE_FAIL_CLOSED")

    def test_contract_cluster_applied_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "clusterApplied: false", "clusterApplied: true")
        self._assert_fails("POLICY_CONTRACT_SCHEMA")

    def test_contract_controller_deployed_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "controllerDeployed: false", "controllerDeployed: true")
        self._assert_fails("POLICY_CONTRACT_SCHEMA")

    def test_contract_enforcement_promoted_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "enforcementPromoted: false", "enforcementPromoted: true")
        self._assert_fails("POLICY_CONTRACT_SCHEMA")

    def test_contract_opa_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "opaGatekeeperEquivalents: authored-not-applied",
                   "opaGatekeeperEquivalents: authored")
        self._assert_fails("POLICY_CONTRACT_SCHEMA")

    def test_contract_opa_enforcement_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "enforcementAction: dryrun", "enforcementAction: deny")
        self._assert_fails("POLICY_OPA_EQUIVALENTS_BOUND")

    # ---- domain guards ---------------------------------------------------
    def test_image_digest_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/image-source.yaml",
                   '"registry.hnb.local/*@sha256:*"',
                   '"registry.hnb.local/*"', all_occurrences=True)
        self._assert_fails("POLICY_IMAGE_SOURCE_GUARD")

    def test_tenant_label_guard_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/tenant-namespace.yaml",
                   'hnb.cloud/tenant-id: "?*"', 'hnb.cloud/tenant-id: "*"')
        self._assert_fails("POLICY_TENANT_NAMESPACE_GUARD")

    def test_tenant_placement_regex_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/tenant-namespace.yaml",
                   'value: "^t-[a-z0-9-]+-w-[a-z0-9-]+$"', 'value: ".*"')
        self._assert_fails("POLICY_TENANT_NAMESPACE_GUARD")

    def test_pdb_replica_threshold_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/require-pdb.yaml",
                   "value: 2", "value: 0")
        self._assert_fails("POLICY_PDB_GUARD")

    def test_pdb_operator_flipped_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/require-pdb.yaml",
                   "operator: AnyNotIn", "operator: AnyIn")
        self._assert_fails("POLICY_PDB_GUARD")

    def test_quota_hard_key_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/tenant-quota.yaml",
                   'limits.memory: "?*"', 'limits.memory: "*"')
        self._assert_fails("POLICY_QUOTA_GUARD")

    def test_quota_profile_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/tenant-quota.yaml",
                   'hnb.cloud/quota-profile: "?*"', 'hnb.cloud/quota-profile: "*"')
        self._assert_fails("POLICY_QUOTA_GUARD")


    # ---- OPA Gatekeeper equivalents --------------------------------------
    def test_opa_constraint_deny_promotion_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/image-source.yaml",
                   "enforcementAction: dryrun", "enforcementAction: deny")
        self._assert_fails("POLICY_OPA_EQUIVALENTS_BOUND")

    def test_opa_template_target_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/tenant-namespace.yaml",
                   "target: admission.k8s.gatekeeper.sh",
                   "target: admission.example.invalid")
        self._assert_fails("POLICY_OPA_EQUIVALENTS_BOUND")

    def test_opa_rego_violation_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/tenant-quota.yaml",
                   'violation[{"msg": msg}]', "audit_result[msg]", all_occurrences=True)
        self._assert_fails("POLICY_OPA_EQUIVALENTS_BOUND")

    def test_opa_image_digest_pattern_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/image-source.yaml",
                   'digestPattern: "^.+@sha256:[0-9a-f]{64}$"',
                   'digestPattern: "^.+$"')
        self._assert_fails("POLICY_OPA_DOMAIN_GUARDS")

    def test_opa_tenant_pattern_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/tenant-namespace.yaml",
                   'namespacePattern: "^t-[a-z0-9-]+-w-[a-z0-9-]+$"',
                   'namespacePattern: ".*"')
        self._assert_fails("POLICY_OPA_DOMAIN_GUARDS")

    def test_opa_pdb_threshold_weakened_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/require-pdb.yaml",
                   "replicas >= input.parameters.minReplicas",
                   "replicas >= 0")
        self._assert_fails("POLICY_OPA_DOMAIN_GUARDS")

    def test_opa_quota_hard_guard_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/tenant-quota.yaml",
                   "not nonempty(hard[key])", "false")
        self._assert_fails("POLICY_OPA_DOMAIN_GUARDS")

    def test_opa_sync_config_pdb_removed_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/opa/sync-config.yaml",
                   'kind: "PodDisruptionBudget"', 'kind: "ConfigMap"')
        self._assert_fails("POLICY_OPA_EQUIVALENTS_BOUND")

    # ---- tenant label injection wiring -----------------------------------
    def test_label_injection_cluster_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "clusterVerified: false", "clusterVerified: true")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_quota_profile_assignment_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaProfileAssigned: false", "quotaProfileAssigned: true")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_tenant_label_constant_drift_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/labels.go",
                   'LabelTenantID = "hnb.cloud/tenant-id"',
                   'LabelTenantID = "hnb.cloud/tenant"')
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_provider_label_injection_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/kubernetes-provider/internal/provider/provider.go",
                   "if tenantlabels.IsTenantNamespace(namespace) {", "if false {")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_network_namespace_label_call_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/cilium_tenant.go",
                   "if err := ensureTenantNamespaceLabels(ctx, client, k8sNamespace, tenantID, workspaceID); err != nil {",
                   "if false {")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_provider_label_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/kubernetes-provider/internal/provider/tenant_labels_test.go",
                   "func TestDesiredDeploymentInTenantNamespaceInjectsTenantLabel(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    # ---- bindings / task / docs ------------------------------------------
    def test_policy_name_drift_rejected(self) -> None:
        self._fresh()
        self._edit("deploy/policies/kyverno/image-source.yaml",
                   "name: hnb-image-source", "name: hnb-image-source-v2")
        self._assert_fails("POLICY_DOMAINS_BOUND")

    def test_domain_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "  - id: quota", "  - id: quota-removed")
        self._assert_fails("POLICY_DOMAINS_BOUND")

    def test_task_promotion_rejected(self) -> None:
        self._fresh()
        self._edit("openspec/changes/production-platform-hardening/tasks.md",
                   "- [ ] 4.5 (HARD-004)", "- [x] 4.5 (HARD-004)")
        self._assert_fails("POLICY_TASK_AND_DOC_BOUNDARY")

    def test_register_blocker_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/acceptance/production-readiness-register.yaml",
                   "4.5 admission policies authored in Audit mode",
                   "4.5 admission policies enforced in cluster")
        self._assert_fails("POLICY_TASK_AND_DOC_BOUNDARY")

    def test_doc_index_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/README.md",
                   "security/admission-policies.md",
                   "security/admission-policies-removed.md")
        self._assert_fails("POLICY_TASK_AND_DOC_BOUNDARY")

    def test_doc_section_removal_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.md",
                   "## 3. 上线前仍需完成", "## 3. 已完成")
        self._assert_fails("POLICY_TASK_AND_DOC_BOUNDARY")


if __name__ == "__main__":
    unittest.main()
