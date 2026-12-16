#!/usr/bin/env python3
"""Fail-closed binding of HARD-004 admission policy bundle (task 4.5).

The bundle is Kyverno ClusterPolicies for four domains: image source,
tenant namespace, PDB and quota. They are AUTHORED ONLY: no Kyverno controller
is deployed, no policy is applied to a cluster and no admission request has
been exercised. This gate locks the machine contract to the policy files,
keeps every policy in Audit mode, and refuses any attempt to promote the
bundle to enforcement by editing the contract, a policy or the task list.

This is a TEST-LAYER consistency gate (Python); the runtime stays pure Go. It
does not run Kyverno, evaluate Rego, or talk to a Kubernetes API server.

Run: python3 scripts/validate_admission_policies.py [--root DIR] [--json]
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

CONTRACT = "docs/security/admission-policies.yaml"
DOC = "docs/security/admission-policies.md"
DOC_INDEX = "docs/README.md"
REGISTER = "docs/acceptance/production-readiness-register.yaml"
TASKS = "openspec/changes/production-platform-hardening/tasks.md"

DOMAIN_ORDER = ["image-source", "tenant-namespace", "pdb", "quota"]
REQUIRED_TENANT_LABELS = [
    "hnb.cloud/tenant-id",
    "hnb.cloud/workspace-id",
    "hnb.cloud/quota-profile",
]
CRITICAL_COMPONENTS = [
    "platform-api", "apiserver", "operation-worker", "tunnel-server", "hnb-core-provider",
]
QUOTA_HARD_KEYS = [
    "pods", "requests.cpu", "requests.memory", "limits.cpu", "limits.memory",
]
TASK_MARKER = "HARD-004/4.5"

TENANTLABELS_GO = "pkg/tenantlabels/labels.go"
TENANTLABELS_TEST = "pkg/tenantlabels/labels_test.go"
TENANTLABELS_PROFILE = "pkg/tenantlabels/quotaprofile.go"
TENANTLABELS_PROFILE_TEST = "pkg/tenantlabels/quotaprofile_test.go"
PROVIDER_GO = "cmd/kubernetes-provider/internal/provider/provider.go"
PROVIDER_TEST = "cmd/kubernetes-provider/internal/provider/tenant_labels_test.go"
NETWORK_HELPER = "pkg/network/tenant_namespace_labels.go"
NETWORK_TEST = "pkg/network/tenant_namespace_labels_test.go"
TENANT_SERVICE = "cmd/apiserver/internal/application/tenant/service.go"
TENANT_HANDLER = "cmd/apiserver/internal/handler/tenant.go"
QUOTA_UNITS_GO = "pkg/core/quota_units.go"
QUOTA_DECL_GO = "pkg/core/quota_declaration.go"
QUOTA_APISERVER_GO = "cmd/apiserver/internal/handler/quota_declaration.go"
QUOTA_APISERVER_TEST = "cmd/apiserver/internal/handler/quota_declaration_test.go"
QUOTA_UI_API = "web/plugins/container/src/api/containerApi.ts"
QUOTA_UI_PAGE = "web/plugins/container/src/pages/cluster-instance/Namespaces.vue"
QUOTA_MIGRATION_SQL = "database/postgresql/migrations/122_quota_schema_version.sql"
CI_WORKFLOW = ".github/workflows/ci.yml"
NETWORK_CHECKERS = [
    "pkg/network/kubeovn_tenant.go",
    "pkg/network/cilium_tenant.go",
    "pkg/network/calico_tenant.go",
]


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


def load_yaml_docs(root: Path, rel: str) -> list[dict[str, Any]]:
    docs = [d for d in yaml.safe_load_all(read(root, rel)) if isinstance(d, dict)]
    return docs


def rule_names(policy: dict[str, Any]) -> list[str]:
    return [r.get("name") for r in ((policy.get("spec") or {}).get("rules") or [])
            if isinstance(r, dict)]


def evaluate(root: Path) -> dict[str, Any]:
    checks: list[dict[str, Any]] = []

    def check(code: str, ok: bool, detail: str) -> None:
        checks.append({"code": code, "status": "pass" if ok else "fail", "detail": detail})

    try:
        contract = load_yaml(root, CONTRACT)
    except (FileNotFoundError, GateFailure, yaml.YAMLError) as exc:
        check("POLICY_CONTRACT_SCHEMA", False, str(exc))
        failed = checks
        return {"coherent": False, "checks": checks, "checkCount": len(checks),
                "failures": [c["code"] for c in failed]}

    engine = contract.get("engine") or {}
    defaults = contract.get("defaults") or {}
    rollout = contract.get("rollout") or {}
    production = contract.get("production") or {}
    check("POLICY_CONTRACT_SCHEMA",
          contract.get("schemaVersion") == "hnb.admission-policies/v1"
          and contract.get("status") == "authored-not-applied"
          and contract.get("task") == TASK_MARKER
          and engine.get("name") == "kyverno"
          and engine.get("apiVersion") == "kyverno.io/v1"
          and engine.get("kind") == "ClusterPolicy"
          and engine.get("opaGatekeeperEquivalents") == "authored-not-applied"
          and engine.get("controllerDeployed") is False
          and engine.get("clusterApplied") is False
          and engine.get("liveAdmissionTested") is False
          and defaults.get("validationFailureAction") == "Audit"
          and defaults.get("background") is True
          and defaults.get("enforcementPromoted") is False
          and defaults.get("registryAllowlist") == ["registry.hnb.local/"]
          and defaults.get("tenantNamespaceNamePattern") == "^t-[a-z0-9-]+-w-[a-z0-9-]+$"
          and defaults.get("requiredTenantLabels") == REQUIRED_TENANT_LABELS
          and defaults.get("criticalPDBComponents") == CRITICAL_COMPONENTS
          and defaults.get("tenantQuotaHardKeys") == QUOTA_HARD_KEYS
          and rollout.get("currentPhase") == "authored"
          and rollout.get("enforcementPromoted") is False
          and production.get("authorized") is False
          and production.get("evidenceClass") == "authored-not-applied"
          and production.get("enforcement") is False
          and production.get("liveDrill") is False,
          "contract pins Audit default, authored-not-applied status and non-production boundary")

    domains = [d for d in (contract.get("domains") or []) if isinstance(d, dict)]
    domain_ids = [d.get("id") for d in domains]
    policies: dict[str, dict[str, Any]] = {}
    domain_problems: list[str] = []
    if domain_ids != DOMAIN_ORDER:
        domain_problems.append(f"domains={domain_ids}")
    for d in domains:
        rel = d.get("policyFile")
        try:
            policy = load_yaml(root, str(rel))
        except (FileNotFoundError, GateFailure, yaml.YAMLError):
            domain_problems.append(f"{d.get('id')}:missing-file")
            continue
        policies[str(d.get("id"))] = policy
        meta = policy.get("metadata") or {}
        annotations = meta.get("annotations") or {}
        if (meta.get("name") != d.get("policyName")
                or rule_names(policy) != list(d.get("rules") or [])
                or not annotations.get("policies.kyverno.io/title")
                or not annotations.get("policies.kyverno.io/category")
                or not annotations.get("policies.kyverno.io/severity")
                or annotations.get("hnb.cloud/task") != TASK_MARKER):
            domain_problems.append(f"{d.get('id')}:binding")
    check("POLICY_DOMAINS_BOUND",
          not domain_problems and len(policies) == len(DOMAIN_ORDER),
          "four domains bound to Kyverno ClusterPolicies and rule names"
          if not domain_problems else "; ".join(domain_problems))

    structure_problems: list[str] = []
    raw_text_compliant = True
    for dom_id, policy in policies.items():
        spec = policy.get("spec") or {}
        if policy.get("apiVersion") != "kyverno.io/v1" or policy.get("kind") != "ClusterPolicy":
            structure_problems.append(f"{dom_id}:apiVersion-kind")
        if spec.get("validationFailureAction") != "Audit":
            structure_problems.append(f"{dom_id}:not-audit")
        if spec.get("background") is not True:
            structure_problems.append(f"{dom_id}:background")
        rules = rule_names(policy)
        if not rules:
            structure_problems.append(f"{dom_id}:no-rules")
        for r in spec.get("rules") or []:
            if not isinstance(r, dict):
                structure_problems.append(f"{dom_id}:rule-shape")
                continue
            match = r.get("match") or {}
            resources = ((match.get("any") or [{}])[0] or {}).get("resources") or {}
            validate = r.get("validate") or {}
            if not resources.get("kinds") or not validate.get("message"):
                structure_problems.append(f"{dom_id}:{r.get('name')}:match-message")
            if not (validate.get("pattern") or validate.get("deny")):
                structure_problems.append(f"{dom_id}:{r.get('name')}:validate-body")
    for dom_id, d in zip(domain_ids, domains):
        rel = d.get("policyFile")
        if rel and (root / str(rel)).is_file():
            text = read(root, str(rel))
            if "validationFailureAction: Enforce" in text or "validationFailureAction: enforce" in text:
                raw_text_compliant = False
    check("POLICY_STRUCTURE_FAIL_CLOSED",
          not structure_problems and raw_text_compliant,
          "every policy is Audit-only, background-scanned, with match/message/validate"
          if not structure_problems and raw_text_compliant
          else f"problems={structure_problems} enforce-text={not raw_text_compliant}")

    # ---- domain-specific guards -------------------------------------------
    def rule_by_name(policy: dict[str, Any] | None, name: str) -> dict[str, Any]:
        if not isinstance(policy, dict):
            return {}
        for r in (policy.get("spec") or {}).get("rules") or []:
            if isinstance(r, dict) and r.get("name") == name:
                return r
        return {}

    def first_resource(rule: dict[str, Any]) -> dict[str, Any]:
        match = rule.get("match") or {}
        any_list = match.get("any") or []
        return ((any_list[0] if any_list else {}) or {}).get("resources") or {}

    image_rule = rule_by_name(policies.get("image-source"), "require-allowlisted-registry-and-digest")
    image_pattern = ((image_rule.get("validate") or {}).get("pattern") or {}).get("spec") or {}
    image_containers = (image_pattern.get("containers") or [{}])[0] or {}
    image_expected = "registry.hnb.local/*@sha256:*"
    image_ok = (
        first_resource(image_rule).get("kinds") == ["Pod"]
        and image_containers.get("image") == image_expected
        and ((image_pattern.get("=(initContainers)") or [{}])[0] or {}).get("image") == image_expected
        and ((image_pattern.get("=(ephemeralContainers)") or [{}])[0] or {}).get("image") == image_expected
    )
    check("POLICY_IMAGE_SOURCE_GUARD", image_ok,
          "image policy requires allowlisted registry and @sha256: digest for all container lists"
          if image_ok else "image source guard missing or wider than allowlist+digest")

    tn_labels = rule_by_name(policies.get("tenant-namespace"), "require-tenant-and-workspace-labels")
    tn_labels_pattern = (((tn_labels.get("validate") or {}).get("pattern") or {})
                         .get("metadata") or {}).get("labels") or {}
    tn_place = rule_by_name(policies.get("tenant-namespace"), "tenant-workloads-stay-in-tenant-namespaces")
    tn_conditions = (((tn_place.get("validate") or {}).get("deny") or {}).get("conditions") or {}).get("all") or []
    tn_cond_ok = (
        len(tn_conditions) == 2
        and 'hnb.cloud/tenant-id' in str(tn_conditions[0].get("key"))
        and tn_conditions[0].get("operator") == "NotEquals"
        and tn_conditions[1].get("operator") == "NotMatches"
        and tn_conditions[1].get("value") == "^t-[a-z0-9-]+-w-[a-z0-9-]+$"
    )
    tn_ok = (
        first_resource(tn_labels).get("kinds") == ["Namespace"]
        and first_resource(tn_labels).get("names") == ["t-*-w-*"]
        and tn_labels_pattern.get("hnb.cloud/tenant-id") == "?*"
        and tn_labels_pattern.get("hnb.cloud/workspace-id") == "?*"
        and first_resource(tn_place).get("kinds") == ["Pod"]
        and tn_cond_ok
    )
    check("POLICY_TENANT_NAMESPACE_GUARD", tn_ok,
          "tenant namespace policy requires tenant/workspace labels and blocks tenant workloads outside tenant namespaces"
          if tn_ok else "tenant namespace labels or placement guard missing")

    pdb_rule = rule_by_name(policies.get("pdb"), "require-pdb-for-replicated-critical-deployments")
    pdb_resource = first_resource(pdb_rule)
    pdb_pre = (((pdb_rule.get("preconditions") or {}).get("all") or [{}])[0]) or {}
    pdb_ctx = (pdb_rule.get("context") or [{}])[0] or {}
    pdb_api = pdb_ctx.get("apiCall") or {}
    pdb_deny = ((((pdb_rule.get("validate") or {}).get("deny") or {}).get("conditions") or {})
                .get("all") or [{}])[0] or {}
    pdb_ok = (
        pdb_resource.get("kinds") == ["Deployment"]
        and pdb_resource.get("namespaces") == ["hnb-system"]
        and pdb_resource.get("names") == CRITICAL_COMPONENTS
        and pdb_pre.get("operator") == "GreaterThanOrEquals"
        and pdb_pre.get("value") == 2
        and "/apis/policy/v1/namespaces/" in str(pdb_api.get("urlPath"))
        and "poddisruptionbudgets" in str(pdb_api.get("urlPath"))
        and pdb_api.get("jmesPath") == "items[].metadata.name"
        and pdb_deny.get("operator") == "AnyNotIn"
        and "pdbNames" in str(pdb_deny.get("value"))
    )
    check("POLICY_PDB_GUARD", pdb_ok,
          "PDB policy requires a same-named PDB only for replicated critical hnb-system Deployments"
          if pdb_ok else "PDB precondition, apiCall or deny guard missing")

    quota_limits = rule_by_name(policies.get("quota"), "require-core-hard-limits-on-tenant-quota")
    quota_hard = ((((quota_limits.get("validate") or {}).get("pattern") or {})
                   .get("spec") or {}).get("hard") or {})
    quota_profile = rule_by_name(policies.get("quota"), "require-quota-profile-on-tenant-namespace")
    quota_profile_labels = ((((quota_profile.get("validate") or {}).get("pattern") or {})
                             .get("metadata") or {}).get("labels") or {})
    quota_ok = (
        first_resource(quota_limits).get("kinds") == ["ResourceQuota"]
        and all(quota_hard.get(k) == "?*" for k in QUOTA_HARD_KEYS)
        and first_resource(quota_profile).get("kinds") == ["Namespace"]
        and first_resource(quota_profile).get("names") == ["t-*-w-*"]
        and quota_profile_labels.get("hnb.cloud/quota-profile") == "?*"
    )
    check("POLICY_QUOTA_GUARD", quota_ok,
          "quota policy requires core hard limits and a tenant quota profile label"
          if quota_ok else "quota hard-limit keys or quota-profile guard missing")

    # ---- OPA Gatekeeper equivalents (same four domains, dryrun only) -------
    opa = contract.get("opaGatekeeper") or {}
    opa_domains = [d for d in (opa.get("domains") or []) if isinstance(d, dict)]
    opa_problems: list[str] = []
    if [d.get("id") for d in opa_domains] != DOMAIN_ORDER:
        opa_problems.append(f"domains={[d.get('id') for d in opa_domains]}")
    if (opa.get("status") != "authored-not-applied"
            or opa.get("templateApiVersion") != "templates.gatekeeper.sh/v1"
            or opa.get("constraintApiVersion") != "constraints.gatekeeper.sh/v1beta1"
            or opa.get("target") != "admission.k8s.gatekeeper.sh"
            or opa.get("enforcementAction") != "dryrun"
            or opa.get("controllerDeployed") is not False
            or opa.get("clusterApplied") is not False
            or opa.get("liveAdmissionTested") is not False):
        opa_problems.append("engine-boundary")
    opa_policies: dict[str, tuple[dict[str, Any], dict[str, Any], str]] = {}
    for d in opa_domains:
        rel = d.get("policyFile")
        try:
            docs = load_yaml_docs(root, str(rel))
        except (FileNotFoundError, GateFailure, yaml.YAMLError):
            opa_problems.append(f"{d.get('id')}:missing-file")
            continue
        if len(docs) != 2:
            opa_problems.append(f"{d.get('id')}:expected-template+constraint")
            continue
        tpl, con = docs
        tpl_meta = tpl.get("metadata") or {}
        con_meta = con.get("metadata") or {}
        tpl_spec = tpl.get("spec") or {}
        targets = tpl_spec.get("targets") or [{}]
        target = (targets[0] or {}) if isinstance(targets[0], dict) else {}
        rego = str(target.get("rego") or "")
        names = ((tpl_spec.get("crd") or {}).get("spec") or {}).get("names") or {}
        con_spec = con.get("spec") or {}
        if (tpl.get("apiVersion") != "templates.gatekeeper.sh/v1"
                or tpl.get("kind") != "ConstraintTemplate"
                or tpl_meta.get("name") != d.get("templateName")
                or names.get("kind") != d.get("constraintKind")
                or (tpl_meta.get("annotations") or {}).get("hnb.cloud/task") != TASK_MARKER):
            opa_problems.append(f"{d.get('id')}:template-binding")
        if (target.get("target") != "admission.k8s.gatekeeper.sh"
                or "package " not in rego
                or 'violation[{"msg": msg}]' not in rego):
            opa_problems.append(f"{d.get('id')}:target-or-rego")
        if (con.get("apiVersion") != "constraints.gatekeeper.sh/v1beta1"
                or con.get("kind") != d.get("constraintKind")
                or con_meta.get("name") != d.get("constraintName")
                or (con_meta.get("annotations") or {}).get("hnb.cloud/task") != TASK_MARKER
                or con_spec.get("enforcementAction") != "dryrun"
                or not ((con_spec.get("match") or {}).get("kinds"))):
            opa_problems.append(f"{d.get('id')}:constraint-binding")
        if d.get("id") == "pdb":
            sync_docs = []
            try:
                sync_docs = load_yaml_docs(root, str(opa.get("syncConfig")))
            except (FileNotFoundError, GateFailure, yaml.YAMLError):
                opa_problems.append("sync-config:missing")
            if len(sync_docs) != 1:
                opa_problems.append("sync-config:shape")
            else:
                cfg = sync_docs[0]
                entries = (((cfg.get("spec") or {}).get("sync") or {})
                           .get("syncOnly") or [])
                if (cfg.get("apiVersion") != "config.gatekeeper.sh/v1alpha1"
                        or cfg.get("kind") != "Config"
                        or (cfg.get("metadata") or {}).get("namespace") != "gatekeeper-system"
                        or (cfg.get("metadata") or {}).get("annotations", {}).get("hnb.cloud/task") != TASK_MARKER
                        or {"group": "policy", "version": "v1",
                            "kind": "PodDisruptionBudget"} not in entries):
                    opa_problems.append("sync-config:content")
        opa_policies[str(d.get("id"))] = (tpl, con, rego)
    raw_opa_enforce = []
    for d in opa_domains:
        rel = d.get("policyFile")
        if rel and (root / str(rel)).is_file():
            text = read(root, str(rel))
            if "enforcementAction: deny" in text or "enforcementAction: warn" in text:
                raw_opa_enforce.append(str(d.get("id")))
    check("POLICY_OPA_EQUIVALENTS_BOUND",
          not opa_problems and not raw_opa_enforce and len(opa_policies) == len(DOMAIN_ORDER),
          "four OPA Gatekeeper equivalents bound to ConstraintTemplates and dryrun Constraints"
          if not opa_problems and not raw_opa_enforce else f"problems={opa_problems} enforce={raw_opa_enforce}")

    opa_guard_problems: list[str] = []
    def opa_entry(dom: str) -> tuple[dict[str, Any], dict[str, Any], str]:
        return opa_policies.get(dom, ({}, {}, ""))

    def expect(ok: bool, label: str) -> None:
        if not ok:
            opa_guard_problems.append(label)

    _, _img_con, img_rego = opa_entry("image-source")
    img_params = (_img_con.get("spec") or {}).get("parameters") or {}
    expect(img_params.get("registryAllowlist") == ["registry.hnb.local/"], "image:registry")
    expect(img_params.get("digestPattern") == "^.+@sha256:[0-9a-f]{64}$", "image:digest-pattern")
    expect('["containers", "initContainers", "ephemeralContainers"]' in img_rego, "image:container-lists")
    expect("startswith(image, prefix)" in img_rego
           and "regex.match(input.parameters.digestPattern, image)" in img_rego,
           "image:rego-guards")

    _, _tn_con, tn_rego = opa_entry("tenant-namespace")
    tn_params = (_tn_con.get("spec") or {}).get("parameters") or {}
    expect(tn_params.get("namespacePattern") == "^t-[a-z0-9-]+-w-[a-z0-9-]+$", "tenant:pattern")
    expect('not nonempty(labels["hnb.cloud/tenant-id"])' in tn_rego
           and 'not nonempty(labels["hnb.cloud/workspace-id"])' in tn_rego,
           "tenant:labels")
    expect("not regex.match(input.parameters.namespacePattern, input.review.namespace)" in tn_rego,
           "tenant:placement")

    _, _pdb_con, pdb_rego = opa_entry("pdb")
    pdb_params = (_pdb_con.get("spec") or {}).get("parameters") or {}
    expect(pdb_params.get("namespace") == "hnb-system", "pdb:namespace")
    expect(pdb_params.get("components") == CRITICAL_COMPONENTS, "pdb:components")
    expect(pdb_params.get("minReplicas") == 2, "pdb:min-replicas")
    expect('object.get(input.review.object.spec, "replicas", 1)' in pdb_rego
           and "replicas >= input.parameters.minReplicas" in pdb_rego,
           "pdb:rego-threshold")
    expect('not data.inventory.namespace[input.review.namespace]["policy/v1"]["PodDisruptionBudget"][name]' in pdb_rego,
           "pdb:rego-inventory")

    _, _q_con, q_rego = opa_entry("quota")
    q_params = (_q_con.get("spec") or {}).get("parameters") or {}
    expect(q_params.get("hardKeys") == QUOTA_HARD_KEYS, "quota:hard-keys")
    expect(q_params.get("namespacePattern") == "^t-[a-z0-9-]+-w-[a-z0-9-]+$", "quota:pattern")
    expect('input.review.object.kind == "ResourceQuota"' in q_rego
           and "key := input.parameters.hardKeys[_]" in q_rego
           and "not nonempty(hard[key])" in q_rego,
           "quota:rego-hard")
    expect('not nonempty(labels["hnb.cloud/quota-profile"])' in q_rego,
           "quota:rego-profile")
    check("POLICY_OPA_DOMAIN_GUARDS",
          not opa_guard_problems,
          "OPA domain guards pin registry+digest, tenant labels/placement, PDB threshold/inventory and quota hard keys/profile"
          if not opa_guard_problems else "problems=" + ",".join(opa_guard_problems))

    # ---- tenant label injection code paths (partial, not cluster-verified) --
    li = contract.get("labelInjection") or {}
    label_problems: list[str] = []
    expected_li = {
        "status": "partial-code-not-cluster-verified",
        "package": "pkg/tenantlabels",
        "namespaceLabels": ["hnb.cloud/tenant-id", "hnb.cloud/workspace-id", "hnb.cloud/quota-profile"],
        "workloadLabels": ["hnb.cloud/tenant-id"],
        "quotaProfileLabel": "assigned-from-closed-catalog",
        "quotaProfileProfiles": ["small", "standard", "large"],
        "quotaProfileModel": TENANTLABELS_PROFILE,
        "wiredPaths": [PROVIDER_GO, NETWORK_HELPER],
        "clusterVerified": False,
        "quotaProfileAssigned": True,
        "quotaProfileClusterVerified": False,
        "quotaObjectName": "hnb-tenant-quota",
        "quotaObjectRenderer": "tenantlabels.RenderTenantQuota",
        "quotaObjectRendered": True,
        "quotaObjectClusterApplied": False,
        "quotaObjectClusterVerified": False,
        "quotaUnitModel": TENANTLABELS_PROFILE,
        "quotaUnitModelUnits": ["cpu-millicores", "memory-mib"],
        "quotaUnitCheck": "tenantlabels.CheckCoreQuotaWithinProfile",
        "quotaUnitCheckAvailable": True,
        "quotaUnitCheckWired": True,
        "quotaUnitCheckDeclaredOnly": True,
        "quotaUnitCheckPath": QUOTA_APISERVER_GO,
        "quotaUnitClusterVerified": False,
    }
    for key, want in expected_li.items():
        if li.get(key) != want:
            label_problems.append(f"contract:{key}")
    try:
        labels_go = read(root, TENANTLABELS_GO)
        labels_test = read(root, TENANTLABELS_TEST)
        profile_go = read(root, TENANTLABELS_PROFILE)
        profile_test = read(root, TENANTLABELS_PROFILE_TEST)
        provider_go = read(root, PROVIDER_GO)
        provider_test = read(root, PROVIDER_TEST)
        network_helper = read(root, NETWORK_HELPER)
        network_test = read(root, NETWORK_TEST)
        checkers = {p: read(root, p) for p in NETWORK_CHECKERS}
        label_doc = read(root, DOC)
    except FileNotFoundError as exc:
        label_problems.append(f"missing:{exc}")
    else:
        for needle in [
            'LabelTenantID = "hnb.cloud/tenant-id"',
            'LabelWorkspaceID = "hnb.cloud/workspace-id"',
            'LabelQuotaProfile = "hnb.cloud/quota-profile"',
            'regexp.MustCompile(`^t-[a-z0-9-]+-w-[a-z0-9-]+$`)',
            "func IsTenantNamespace(",
            "func WithWorkloadLabels(",
            "func WithNamespaceLabels(",
            "ErrConflictingLabel",
        ]:
            if needle not in labels_go:
                label_problems.append(f"tenantlabels-go:{needle}")
        for needle in [
            "func TestIsTenantNamespaceMatchesPolicyPattern",
            "func TestWithWorkloadLabelsRejectsConflictingTenant",
            "func TestWithNamespaceLabelsRequiresTenantAndWorkspace",
        ]:
            if needle not in labels_test:
                label_problems.append(f"tenantlabels-test:{needle}")
        for needle in [
            'QuotaProfileSmall = "small"',
            'QuotaProfileStandard = "standard"',
            'QuotaProfileLarge = "large"',
            'QuotaHardPods           = "pods"',
            'QuotaHardRequestsCPU    = "requests.cpu"',
            'QuotaHardRequestsMemory = "requests.memory"',
            'QuotaHardLimitsCPU      = "limits.cpu"',
            'QuotaHardLimitsMemory   = "limits.memory"',
            "ErrUnknownQuotaProfile = errors.New(",
            "func QuotaProfileNames(",
            "func ResolveQuotaProfile(",
            "func WithQuotaProfile(",
            "func WithTenantNamespaceLabels(",
            "quotaProfileCatalog = map[string]map[string]string{",
        ]:
            if needle not in profile_go:
                label_problems.append(f"tenantlabels-profile-go:{needle}")
        for needle in [
            "func TestQuotaProfileCatalogIsClosedAndSorted",
            "func TestResolveQuotaProfileRequiresCatalogEntry",
            "func TestResolveQuotaProfileReturnsCopy",
            "func TestWithQuotaProfileValidatesAndRejectsConflicts",
            "func TestWithTenantNamespaceLabelsRequiresAllThreeValues",
        ]:
            if needle not in profile_test:
                label_problems.append(f"tenantlabels-profile-test:{needle}")
        for needle in [
            '"github.com/F31/hnb/pkg/tenantlabels"',
            "tenantlabels.IsTenantNamespace(namespace)",
            "tenantlabels.WithWorkloadLabels(labels, execution.TenantID)",
            "tenantlabels.WithWorkloadLabels(templateLabels, execution.TenantID)",
        ]:
            if needle not in provider_go:
                label_problems.append(f"provider:{needle}")
        for needle in [
            "TestDesiredDeploymentInTenantNamespaceInjectsTenantLabel",
            "TestDesiredDeploymentInPlatformNamespaceDoesNotInjectTenantLabel",
            "TestDesiredDeploymentRejectsInvalidTenantIDInTenantNamespace",
        ]:
            if needle not in provider_test:
                label_problems.append(f"provider-test:{needle}")
        for needle in [
            '"github.com/F31/hnb/pkg/tenantlabels"',
            "func prepareTenantNamespaceLabels(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) (*unstructured.Unstructured, error) {",
            "tenantlabels.ResolveQuotaProfile(quotaProfile)",
            "func ensureTenantNamespaceIsolation(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) error {",
            "tenantlabels.WithTenantNamespaceLabels(labels, tenantID, workspaceID, quotaProfile)",
        ]:
            if needle not in network_helper:
                label_problems.append(f"network-helper:{needle}")
        for needle in [
            "TestApplyTenantIsolationLabelsNamespaceWithPolicyIdentity",
            "TestApplyTenantIsolationRejectsConflictingNamespaceLabel",
            "TestApplyTenantIsolationFailsClosedWhenNamespaceMissing",
            "TestApplyTenantIsolationRejectsEmptyQuotaProfileBeforeUpdate",
            "TestApplyTenantIsolationRejectsUnknownQuotaProfile",
            "TestApplyTenantIsolationRejectsConflictingQuotaProfile",
            "TestEnsureTenantNamespaceIsolationRejectsConflictingQuotaWithoutLabelWrite",
        ]:
            if needle not in network_test:
                label_problems.append(f"network-test:{needle}")
        for path, text in checkers.items():
            if "ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)" not in text:
                label_problems.append(f"network-caller:{Path(path).name}")
            if "k8sNamespace, tenantID, workspaceID, quotaProfile string) error" not in text:
                label_problems.append(f"network-checker-signature:{Path(path).name}")
        for needle in ["pkg/tenantlabels", "quota-profile", "small", "standard", "large",
                       "没有隐式默认档", "只在 fake dynamic client 单测中验证过，没有向任何真实集群 apply 或验证过该"]:
            if needle not in label_doc:
                label_problems.append(f"doc:{needle}")
    check("POLICY_LABEL_INJECTION_BOUND",
          not label_problems,
          "tenant label contract, provider/network wiring and tests bound; quota-profile model assigned but cluster-unverified"
          if not label_problems else f"problems={label_problems}")

    # ---- quota-profile closed catalog and assignment path -------------------
    profile_problems: list[str] = []
    try:
        profile_go = read(root, TENANTLABELS_PROFILE)
        profile_test = read(root, TENANTLABELS_PROFILE_TEST)
        network_helper = read(root, NETWORK_HELPER)
        network_test = read(root, NETWORK_TEST)
        checkers = {p: read(root, p) for p in NETWORK_CHECKERS}
        profile_doc = read(root, DOC)
        profile_contract = load_yaml(root, CONTRACT)
    except (FileNotFoundError, GateFailure, yaml.YAMLError) as exc:
        profile_problems.append(f"missing:{exc}")
    else:
        li2 = profile_contract.get("labelInjection") or {}
        expected_catalog = {
            "quotaProfileLabel": "assigned-from-closed-catalog",
            "quotaProfileProfiles": ["small", "standard", "large"],
            "quotaProfileModel": TENANTLABELS_PROFILE,
            "quotaProfileAssigned": True,
            "quotaProfileClusterVerified": False,
            "quotaObjectName": "hnb-tenant-quota",
            "quotaObjectRenderer": "tenantlabels.RenderTenantQuota",
            "quotaObjectRendered": True,
            "quotaObjectClusterApplied": False,
            "quotaObjectClusterVerified": False,
            "quotaUnitModel": TENANTLABELS_PROFILE,
            "quotaUnitModelUnits": ["cpu-millicores", "memory-mib"],
            "quotaUnitCheck": "tenantlabels.CheckCoreQuotaWithinProfile",
            "quotaUnitCheckAvailable": True,
            "quotaUnitCheckWired": True,
            "quotaUnitCheckDeclaredOnly": True,
            "quotaUnitCheckPath": QUOTA_APISERVER_GO,
            "quotaUnitClusterVerified": False,
        }
        for key, want in expected_catalog.items():
            if li2.get(key) != want:
                profile_problems.append(f"contract:{key}")
        # Catalog constants, hard keys and profile table must stay closed-set.
        for needle in [
            'QuotaProfileSmall = "small"',
            'QuotaProfileStandard = "standard"',
            'QuotaProfileLarge = "large"',
            "quotaProfileCatalog = map[string]map[string]string{",
            "func QuotaProfileNames() []string {",
            "func ResolveQuotaProfile(name string) (QuotaProfile, error) {",
            'return QuotaProfile{}, fmt.Errorf("%w: %q", ErrUnknownQuotaProfile, name)',
            "func WithQuotaProfile(base map[string]string, profile string) (map[string]string, error) {",
            "func WithTenantNamespaceLabels(base map[string]string, tenantID, workspaceID, quotaProfile string) (map[string]string, error) {",
            "if _, err := ResolveQuotaProfile(profile); err != nil {",
            "return WithQuotaProfile(withIdentity, quotaProfile)",
        ]:
            if needle not in profile_go:
                profile_problems.append(f"profile-go:{needle}")
        for key in [k for k in QUOTA_HARD_KEYS]:
            if f'"{key}"' not in profile_go:
                profile_problems.append(f"profile-hard-key:{key}")
        # No implicit default profile: there must be no fallback constant or
        # default when the caller passes an empty name.
        for forbidden in [
            "quotaProfileDefault",
            'defaultQuotaProfile',
            'QuotaProfileDefault',
            'if profile == "" {',
            'if name == "" {',
            'if name == "" ||',
        ]:
            if forbidden in profile_go:
                profile_problems.append(f"profile-implicit-default:{forbidden}")
        # Assignment path: both read-only preflights (namespace labels + quota
        # render/match, the latter also resolving the closed profile) must run
        # and both writes (namespace Update, quota Create) must come after them.
        reject_branch = profile_go.count("ErrUnknownQuotaProfile")
        if reject_branch < 2:
            profile_problems.append("profile-reject-count")
        label_prep = network_helper.find("prepareTenantNamespaceLabels(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)")
        quota_prep = network_helper.find("prepareTenantQuota(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)")
        ns_update = network_helper.find("client.Resource(namespaceGVR).Update(")
        quota_create = network_helper.find("client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Create(")
        if quota_create >= 0 and "client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Update(" in network_helper:
            profile_problems.append("quota-ensure-overwrites-existing")
        if min(label_prep, quota_prep, ns_update, quota_create) < 0:
            profile_problems.append("network-preflight-order-missing")
        elif not (label_prep < quota_prep < ns_update < quota_create):
            profile_problems.append("network-preflight-order")
        if "tenantlabels.WithTenantNamespaceLabels(labels, tenantID, workspaceID, quotaProfile)" not in network_helper:
            profile_problems.append("network-merge-missing")
        for path, text in checkers.items():
            if "ensureTenantNamespaceIsolation(ctx, client, k8sNamespace, tenantID, workspaceID, quotaProfile)" not in text:
                profile_problems.append(f"checker-call:{Path(path).name}")
            if "ApplyTenantIsolation(ctx context.Context, target *RuntimeTarget, k8sNamespace, tenantID, workspaceID, quotaProfile string) error" not in text:
                profile_problems.append(f"checker-signature:{Path(path).name}")
        for needle in [
            "func TestQuotaProfileCatalogIsClosedAndSorted(",
            "func TestResolveQuotaProfileRequiresCatalogEntry(",
            "func TestResolveQuotaProfileReturnsCopy(",
            "func TestWithQuotaProfileValidatesAndRejectsConflicts(",
            "func TestWithTenantNamespaceLabelsRequiresAllThreeValues(",
            "func TestRenderTenantQuotaMatchesClosedProfile(",
            "func TestRenderTenantQuotaRequiresValidIdentityAndProfile(",
        ]:
            if needle not in profile_test:
                profile_problems.append(f"profile-test:{needle}")
        for needle in [
            "TestApplyTenantIsolationRejectsEmptyQuotaProfileBeforeUpdate",
            "TestApplyTenantIsolationRejectsUnknownQuotaProfile",
            "TestApplyTenantIsolationRejectsConflictingQuotaProfile",
            "TestApplyTenantIsolationCreatesTenantQuotaFromProfile",
            "TestApplyTenantIsolationIsIdempotentForMatchingQuota",
            "TestApplyTenantIsolationRejectsConflictingExistingQuota",
            "TestApplyTenantIsolationRejectsQuotaWithMutatedHardLimit",
            "TestApplyTenantIsolationRejectsQuotaWithExtraHardKey",
            "TestEnsureTenantNamespaceIsolationRejectsEmptyProfileWithoutWrites",
            "TestEnsureTenantNamespaceIsolationRejectsConflictingQuotaWithoutLabelWrite",
            "TestEnsureTenantNamespaceIsolationNoResourceQuotaUpdate",
        ]:
            if needle not in network_test:
                profile_problems.append(f"network-test:{needle}")
        # Rendered ResourceQuota: deterministic name, renderer and ensure path
        # must exist, and existing objects must never be overwritten.
        for needle in [
            'TenantQuotaName = "hnb-tenant-quota"',
            "tenantlabels.ResolveQuotaProfile(quotaProfile)",
            "func RenderTenantQuota(tenantID, workspaceID, quotaProfile string) (TenantQuota, error) {",
            "HardLimits: profile.HardLimits,",
            "func prepareTenantQuota(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) (*unstructured.Unstructured, bool, error) {",
            "func ensureTenantNamespaceIsolation(ctx context.Context, client dynamic.Interface, k8sNamespace, tenantID, workspaceID, quotaProfile string) error {",
            '"name":      desired.Name,',
            '"spec": map[string]any{"hard": hard},',
            "apierrors.IsNotFound(err)",
            "client.Resource(resourceQuotaGVR).Namespace(k8sNamespace).Create(ctx, desiredQuota, metav1.CreateOptions{})",
            "tenantlabels.ErrConflictingLabel)",
            "func tenantQuotaMatches(existing *unstructured.Unstructured, desired tenantlabels.TenantQuota, k8sNamespace string) bool {",
            'unstructured.NestedStringMap(existing.Object, "spec", "hard")',
            "len(existingLabels) != len(desired.Labels)",
            "len(hard) != len(desired.HardLimits)",
        ]:
            if needle not in profile_go and needle not in network_helper:
                profile_problems.append(f"quota-ensure:{needle}")
        # Unit-explicit profile limits: the mapping must convert closed-catalog
        # values into TENANT-011 storage units (CPU millicores, memory MiB) and
        # the check must stay unit-explicit, fail closed and never treat 0 as
        # "not allowed" or an unknown profile as unlimited.
        for needle in [
            "type QuotaProfileLimits struct {",
            "CPURequestsMillis int64",
            "MemoryRequestsMiB int64",
            'var ErrQuotaExceedsProfile = errors.New("tenantlabels: quota exceeds assigned profile")',
            "func ResolveQuotaProfileLimits(name string) (QuotaProfileLimits, error) {",
            "func CheckCoreQuotaWithinProfile(quotaProfile string, cpuMillis, memoryMiB int64) error {",
            "return cores * 1000, nil",
            "return gib * 1024, nil",
            "if cpuMillis > 0 && cpuMillis > limits.CPURequestsMillis {",
            "if memoryMiB > 0 && memoryMiB > limits.MemoryRequestsMiB {",
            "if cpuMillis < 0 || memoryMiB < 0 {",
            "if err != nil || cores <= 0 {",
            "if err != nil || gib <= 0 {",
        ]:
            if needle not in profile_go:
                profile_problems.append(f"quota-unit:{needle}")
        if "ErrUnknownQuotaProfile" not in profile_go.split("func CheckCoreQuotaWithinProfile")[0].rsplit("func ResolveQuotaProfileLimits", 1)[-1] \
                or "profile, err := ResolveQuotaProfile(name)" not in profile_go.split("func CheckCoreQuotaWithinProfile")[0].rsplit("func ResolveQuotaProfileLimits", 1)[-1]:
            profile_problems.append("quota-unit-profile-not-resolved")
        # The tenantlabels quota-profile check stays out of the network
        # isolation helper and the storage layer; it is wired only into the
        # apiserver namespace handler, where an explicit declaration is
        # required and checked before the write. It is still not an admission
        # controller and has no cluster evidence.
        if "CheckCoreQuotaWithinProfile" in network_helper:
            profile_problems.append("quota-unit-wired-into-network")
        try:
            tenant_service = read(root, TENANT_SERVICE)
            tenant_handler = read(root, TENANT_HANDLER)
            apiserver_decl = read(root, QUOTA_APISERVER_GO)
            apiserver_decl_test = read(root, QUOTA_APISERVER_TEST)
            quota_ui_api = read(root, QUOTA_UI_API)
            quota_ui_page = read(root, QUOTA_UI_PAGE)
        except FileNotFoundError as exc:
            profile_problems.append("missing:" + str(exc))
        else:
            if "CheckCoreQuotaWithinProfile" in tenant_service or "pkg/tenantlabels" in tenant_service:
                profile_problems.append("quota-unit-wired-into-apiserver-repository")
            for needle in [
                "func resolveNamespaceQuotaProfile(",
                "tenantlabels.CheckCoreQuotaWithinProfile(",
                "tenantlabels.WithQuotaProfile(",
                "quota_profile is required when a namespace quota is provided",
                "quota_profile",
            ]:
                if needle not in apiserver_decl:
                    profile_problems.append(f"quota-unit-handler:{needle}")
            if tenant_handler.count("resolveNamespaceQuotaProfile(w, ") < 3:
                profile_problems.append("quota-unit-handler-not-wired-to-all-namespace-writes")
            if tenant_handler.count("QuotaProfile string") < 3 or tenant_handler.count("resolveNamespaceQuotaProfile(w, ") < 3:
                profile_problems.append("quota-unit-namespace-request-not-bound")
            for needle in [
                "func TestResolveNamespaceQuotaProfileRejectsUndeclaredAndUnknown(",
                "func TestResolveNamespaceQuotaProfileAcceptsDeclaredUnits(",
                "func TestCreateNamespacePersistsDeclaredQuotaProfile(",
                "func TestCreateNamespaceRejectsProfileBeforeRepositoryWrite(",
                "func TestUpdateNamespaceReusesStoredProfileInDeclaredUnits(",
            ]:
                if needle not in apiserver_decl_test:
                    profile_problems.append(f"quota-unit-handler-test:{needle}")
            for needle in [
                "CONTAINER_QUOTA_PROFILES = ['small', 'standard', 'large']",
                "quota_profile?: ContainerQuotaProfile",
                "quotaProfileOf(",
            ]:
                if needle not in quota_ui_api:
                    profile_problems.append(f"quota-unit-ui-api:{needle}")
            if quota_ui_api.count("quota_profile?: ContainerQuotaProfile") < 2:
                profile_problems.append("quota-unit-ui-api-not-bound-to-create-and-update")
            for needle in [
                "quotaProfileOf(detail.labels)",
                "quotaProfileOf(ns.labels)",
                "quotaProfileOptions",
                "const quotaProfile = form.value.quota_profile || undefined",
                "if (quota && !quotaProfile)",
                "quota_profile: quotaProfile",
            ]:
                if needle not in quota_ui_page:
                    profile_problems.append(f"quota-unit-ui-page:{needle}")
        for needle in [
            "func TestResolveQuotaProfileLimitsExplicitUnits(",
            "func TestCheckCoreQuotaWithinProfileFailsClosed(",
        ]:
            if needle not in profile_test:
                profile_problems.append(f"quota-unit-test:{needle}")
        # Doc must state the unit model and the explicit-declaration wiring on
        # one line; a cluster/enforcement claim is still rejected elsewhere.
        if "ResolveQuotaProfileLimits" not in profile_doc:
            profile_problems.append("doc-quota-unit-model")
        if "该对照已接入 apiserver 的命名空间配额写入路径" not in profile_doc:
            profile_problems.append("doc-quota-unit-wired")
        # Honest boundary in doc: object is rendered/ensured in code but never
        # applied or verified in a cluster.
        if "只在 fake dynamic client 单测中验证过，没有向任何真实集群 apply 或验证过该" not in profile_doc:
            profile_problems.append("doc-quota-boundary")
        if "没有隐式默认档" not in profile_doc:
            profile_problems.append("doc-quota-no-default")
    check("POLICY_QUOTA_PROFILE_MODEL_BOUND",
          not profile_problems,
          "closed quota-profile catalog, fail-closed namespace assignment and honest unapplied boundary bound"
          if not profile_problems else f"problems={profile_problems}")

    doc = read(root, DOC)
    doc_index = read(root, DOC_INDEX)
    doc_markers = ["authored-not-applied", "validationFailureAction: Audit",
                   "OPA/Gatekeeper", "dryrun", "pkg/tenantlabels",
                   "## 1. 范围", "## 2. 失败关闭与默认动作", "## 3. 上线前仍需完成",
                   "## 4. 与生产就绪的关系"]
    tasks_text = read(root, TASKS)
    register = load_yaml(root, REGISTER)
    hard004 = next((g for g in register.get("gates") or []
                    if isinstance(g, dict) and g.get("id") == "HARD-004"), None)
    blocker_text = " ".join(hard004.get("blockers") or []) if hard004 else ""
    missing_doc = [m for m in doc_markers if m not in doc]
    task_boundary_ok = (
        register.get("productionAuthorized") is False
        and hard004 is not None and hard004.get("status") == "blocked"
        and "- [ ] 4.5 (HARD-004) Add Kyverno/OPA admission policies" in tasks_text
        and "admission policies authored in Audit mode" in blocker_text
        and "not applied to any cluster" in blocker_text
    )
    check("POLICY_TASK_AND_DOC_BOUNDARY",
          not missing_doc
          and "security/admission-policies.md" in doc_index
          and task_boundary_ok,
          "docs indexed; task 4.5 open; register keeps HARD-004 blocked and policies unapplied"
          if not missing_doc and task_boundary_ok
          else f"missing_doc={missing_doc} boundary={task_boundary_ok}")

    # TENANT-011 schema-versioned quota persistence: the migration marks the
    # legacy rows, reads interpret by the declared version, and writes require
    # an explicit unit declaration instead of silently assuming new units.
    quota_problems: list[str] = []
    try:
        units_go = read(root, QUOTA_UNITS_GO)
        decl_go = read(root, QUOTA_DECL_GO)
        tenant_service_quota = read(root, TENANT_SERVICE)
        apiserver_decl = read(root, QUOTA_APISERVER_GO)
        migration_sql = read(root, QUOTA_MIGRATION_SQL)
        ci_workflow = read(root, CI_WORKFLOW)
    except FileNotFoundError as exc:
        quota_problems.append("missing:" + str(exc))
    else:
        for needle in [
            "func ParseQuotaSchemaVersion(", "func ConvertQuotaToTENANT011(",
            "func ValidateQuota(", '"millicores"', '"MiB"',
        ]:
            if needle not in units_go:
                quota_problems.append("units:" + needle)
        for needle in [
            "func ResolveQuotaDeclaration(", "units are not defaulted",
            "missing unit declaration", "does not match schema version",
        ]:
            if needle not in decl_go:
                quota_problems.append("declaration:" + needle)
        for needle in [
            "quota_schema_version", "func decodeStoredQuota(",
            "func storedQuotaVersion(", "canonicalQuotaSchemaVersion",
            "core.ConvertQuotaToTENANT011(", "func marshalCanonicalQuota(",
            "core.ValidateQuota(core.QuotaSchemaVersionTENANT011, quota)",
        ]:
            if needle not in tenant_service_quota:
                quota_problems.append("repository:" + needle)
        if "_ = json.Unmarshal(quotaJSON" in tenant_service_quota:
            quota_problems.append("repository:silent-quota-unmarshal")
        for needle in [
            "func decodeQuotaDeclaration(", "core.ResolveQuotaDeclaration(",
            "response.ValidationFailed(", "core.NewQuotaDeclaration(",
        ]:
            if needle not in apiserver_decl:
                quota_problems.append("boundary:" + needle)
        for needle in ["quota_schema_version SMALLINT NOT NULL DEFAULT 1", "IN (1, 2)"]:
            if needle not in migration_sql:
                quota_problems.append("migration:" + needle)
        if li.get("quotaSchemaVersionMigration") != QUOTA_MIGRATION_SQL:
            quota_problems.append("contract:quotaSchemaVersionMigration")
        if li.get("quotaSchemaVersionReadsVersioned") is not True:
            quota_problems.append("contract:quotaSchemaVersionReadsVersioned")
        if li.get("quotaSchemaVersionClusterVerified") is not False:
            quota_problems.append("contract:quotaSchemaVersionClusterVerified")
        if "TestPostgresQuotaSchemaVersionReadWrite" not in ci_workflow:
            quota_problems.append("ci:quota-schema-integration-test")
    check("POLICY_QUOTA_SCHEMA_VERSION_BOUND",
          not quota_problems,
          "schema-versioned quota reads and fail-closed declared-unit writes are bound"
          if not quota_problems else f"problems={quota_problems}")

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
