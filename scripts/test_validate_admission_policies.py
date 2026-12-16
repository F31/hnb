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
    "pkg/tenantlabels/quotaprofile.go",
    "pkg/tenantlabels/quotaprofile_test.go",
    "cmd/kubernetes-provider/internal/provider/provider.go",
    "cmd/kubernetes-provider/internal/provider/tenant_labels_test.go",
    "pkg/network/tenant_namespace_labels.go",
    "pkg/network/tenant_namespace_labels_test.go",
    "cmd/apiserver/internal/application/tenant/service.go",
    "cmd/apiserver/internal/handler/tenant.go",
    "pkg/core/quota_units.go",
    "pkg/core/quota_declaration.go",
    "cmd/apiserver/internal/handler/quota_declaration.go",
    "cmd/apiserver/internal/handler/quota_declaration_test.go",
    "web/plugins/container/src/api/containerApi.ts",
    "web/plugins/container/src/pages/cluster-instance/Namespaces.vue",
    "database/postgresql/migrations/122_quota_schema_version.sql",
    ".github/workflows/ci.yml",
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
        self.assertEqual(result["checkCount"], 13)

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

    def test_quota_profile_assignment_removed_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaProfileAssigned: true", "quotaProfileAssigned: false")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_quota_profile_cluster_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaProfileClusterVerified: false",
                   "quotaProfileClusterVerified: true")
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
                   "if err := ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile); err != nil {",
                   "if false {")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_provider_label_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/kubernetes-provider/internal/provider/tenant_labels_test.go",
                   "func TestDesiredDeploymentInTenantNamespaceInjectsTenantLabel(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    # ---- quota-profile catalog and assignment ----------------------------
    def test_quota_profile_implicit_default_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   'QuotaProfileStandard = "standard"',
                   'QuotaProfileDefault = "standard"')
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_unknown_fallback_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   'return QuotaProfile{}, fmt.Errorf("%w: %q", ErrUnknownQuotaProfile, name)',
                   'return QuotaProfile{Name: QuotaProfileSmall}, nil')
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_merge_dropped_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels.go",
                   "tenantlabels.WithTenantNamespaceLabels(labels, tenantID, workspaceID, quotaProfile)",
                   "tenantlabels.WithNamespaceLabels(labels, tenantID, workspaceID)")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_check_after_update_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels.go",
                   'if _, err := tenantlabels.ResolveQuotaProfile(quotaProfile); err != nil {\n\t\treturn nil, fmt.Errorf("label namespace %s: %w", k8sNamespace, err)\n\t}',
                   "")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_checker_call_reverted_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/kubeovn_tenant.go",
                   "ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)",
                   "ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID)")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile_test.go",
                   "func TestResolveQuotaProfileRequiresCatalogEntry(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_profile_unapplied_boundary_removed_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.md",
                   "只在 fake dynamic client 单测中验证过，没有向任何真实集群 apply 或验证过该",
                   "已经在集群中 apply 全部 ResourceQuota")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_object_cluster_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaObjectClusterApplied: false",
                   "quotaObjectClusterApplied: true")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_quota_object_name_drift_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   'TenantQuotaName = "hnb-tenant-quota"',
                   'TenantQuotaName = "quota"')
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_render_hard_limits_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "HardLimits: profile.HardLimits,",
                   "HardLimits: nil,")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_ensure_call_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/cilium_tenant.go",
                   "if err := ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile); err != nil {\n\t\treturn err\n\t}",
                   "")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_ensure_overwrite_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels.go",
                   '\tif !tenantQuotaMatches(existing, desired, k8sNamespace) {',
                   '\tif _, err := client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Update(ctx, desiredQuota, metav1.UpdateOptions{}); err != nil {\n\t\treturn nil, false, err\n\t}\n\tif !tenantQuotaMatches(existing, desired, k8sNamespace) {')
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_extra_hard_key_check_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels.go",
                   "len(hard) != len(desired.HardLimits)",
                   "len(hard) < 0")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_ensure_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels_test.go",
                   "func TestApplyTenantIsolationIsIdempotentForMatchingQuota(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_preflight_order_rejected(self) -> None:
        self._fresh()
        # Move the namespace Update before the quota preflight (the old
        # write-then-check ordering that could leave a half-written label).
        self._edit("pkg/network/tenant_namespace_labels.go",
                   "\tnsObj, err := prepareTenantNamespaceLabels(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)",
                   "\tnsObj, err := prepareTenantNamespaceLabels(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)\n\tif err == nil { _, err = client.Resource(namespaceGVR).Update(ctx, nsObj, metav1.UpdateOptions{}) }")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_conflict_no_label_write_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels_test.go",
                   "func TestEnsureTenantNamespaceIsolationRejectsConflictingQuotaWithoutLabelWrite(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    # ---- quota unit model (TENANT-011 explicit units) --------------------
    def test_quota_unit_milli_to_core_conversion_drift_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "return cores * 1000, nil", "return cores, nil")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_memory_mib_conversion_drift_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "return gib * 1024, nil", "return gib, nil")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_zero_treated_as_not_allowed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "if cpuMillis > 0 && cpuMillis > limits.CPURequestsMillis {",
                   "if cpuMillis >= 0 && cpuMillis > limits.CPURequestsMillis {")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_negative_allowed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "if cpuMillis < 0 || memoryMiB < 0 {", "if false {")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_profile_not_resolved_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile.go",
                   "\tprofile, err := ResolveQuotaProfile(name)\n\tif err != nil {\n\t\treturn QuotaProfileLimits{}, err\n\t}",
                   "\tprofile, _ := quotaProfileCatalog[name]\n\tif profile == nil {\n\t\tprofile = quotaProfileCatalog[QuotaProfileLarge]\n\t}")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/tenantlabels/quotaprofile_test.go",
                   "func TestCheckCoreQuotaWithinProfileFailsClosed(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_wired_into_network_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/network/tenant_namespace_labels.go",
                   "func ensureTenantNamespaceIsolation(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) error {",
                   "func ensureTenantNamespaceIsolation(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) error {\n\t_ = tenantlabels.CheckCoreQuotaWithinProfile(quotaProfile, 1000, 1024)")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_wired_into_apiserver_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/application/tenant/service.go",
                   "func (s *Service) CreateNamespace(ctx context.Context, tenantID string, ns core.Namespace) error {",
                   "func (s *Service) CreateNamespace(ctx context.Context, tenantID string, ns core.Namespace) error {\n\t_ = core.Quota{}")
        p = self.root / "cmd/apiserver/internal/application/tenant/service.go"
        text = p.read_text(encoding="utf-8")
        p.write_text(text.replace("\t\"github.com/F31/hnb/pkg/core\"",
                                  "\t\"github.com/F31/hnb/pkg/core\"\n\t\"github.com/F31/hnb/pkg/tenantlabels\"", 1)
                                  .replace("_ = core.Quota{}", "_ = tenantlabels.CheckCoreQuotaWithinProfile", 1), encoding="utf-8")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_unwired_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaUnitCheckWired: true", "quotaUnitCheckWired: false")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_quota_unit_handler_wiring_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/handler/quota_declaration.go",
                   "tenantlabels.CheckCoreQuotaWithinProfile(", "tenantlabels.NoCheck(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_namespace_request_binding_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/handler/tenant.go",
                   "QuotaProfile string", "IgnoredProfile string", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_handler_test_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/handler/quota_declaration_test.go",
                   "func TestResolveNamespaceQuotaProfileRejectsUndeclaredAndUnknown(",
                   "func helperTestRemoved(")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_ui_profile_field_removed_rejected(self) -> None:
        self._fresh()
        self._edit("web/plugins/container/src/api/containerApi.ts",
                   "quota_profile?: ContainerQuotaProfile",
                   "ignoredProfile?: ContainerQuotaProfile", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

    def test_quota_unit_cluster_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaUnitClusterVerified: false", "quotaUnitClusterVerified: true")
        self._assert_fails("POLICY_LABEL_INJECTION_BOUND")

    def test_quota_unit_wired_doc_boundary_removed_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.md",
                   "该对照已接入 apiserver 的命名空间配额写入路径",
                   "该对照未接入 apiserver 的命名空间配额路径")
        self._assert_fails("POLICY_QUOTA_PROFILE_MODEL_BOUND")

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

    # ---- TENANT-011 schema-versioned quota persistence -------------------
    def test_quota_version_conversion_removed_rejected(self) -> None:
        self._fresh()
        self._edit("pkg/core/quota_units.go",
                   "func ConvertQuotaToTENANT011(", "func convertQuotaRemoved(")
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_declaration_unwired_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/handler/quota_declaration.go",
                   "core.ResolveQuotaDeclaration(", "core.SilentQuota(", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_silent_unmarshal_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/application/tenant/service.go",
                   "quota, err := decodeStoredQuota(quotaJSON, quotaVersion)\n\t\tif err != nil {",
                   "_ = json.Unmarshal(quotaJSON, &t.Quota)\n\t\tif false {")
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_canonical_write_validation_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/application/tenant/service.go",
                   "core.ValidateQuota(core.QuotaSchemaVersionTENANT011, quota)",
                   "json.Marshal(quota)", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_version_column_removed_rejected(self) -> None:
        self._fresh()
        self._edit("cmd/apiserver/internal/application/tenant/service.go",
                   "quota_schema_version", "quota_declared_version", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_migration_version_marker_removed_rejected(self) -> None:
        self._fresh()
        self._edit("database/postgresql/migrations/122_quota_schema_version.sql",
                   "quota_schema_version SMALLINT NOT NULL DEFAULT 1",
                   "quota_schema_version SMALLINT NOT NULL DEFAULT 2", all_occurrences=True)
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_schema_version_cluster_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaSchemaVersionClusterVerified: false",
                   "quotaSchemaVersionClusterVerified: true")
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_schema_version_versioned_read_claim_rejected(self) -> None:
        self._fresh()
        self._edit("docs/security/admission-policies.yaml",
                   "quotaSchemaVersionReadsVersioned: true",
                   "quotaSchemaVersionReadsVersioned: false")
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")

    def test_quota_schema_version_integration_step_removed_rejected(self) -> None:
        self._fresh()
        self._edit(".github/workflows/ci.yml",
                   "TestPostgresQuotaSchemaVersionReadWrite",
                   "RemovedQuotaIntegrationTest")
        self._assert_fails("POLICY_QUOTA_SCHEMA_VERSION_BOUND")


if __name__ == "__main__":
    unittest.main()
