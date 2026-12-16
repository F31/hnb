#!/usr/bin/env python3
"""Fail-closed binding of HARD-004 supply-chain gate (task 4.6).

The Go package pkg/supplychain is an OFFLINE evidence verifier: cosign-style
key-based signatures over the image digest, SPDX/CycloneDX SBOM manifests and
Trivy JSON reports. It does not run cosign/Trivy/Syft, contact an OCI registry
or Rekor, or wire into deployment admission. This Python gate locks the YAML
contract, the Go guards, the named Go tests, the operator doc, and the open
task / blocked register boundary. It does NOT execute the verifier or any
external security tool.

Run: python3 scripts/validate_supply_chain_gate.py [--root DIR] [--json]
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

CONTRACT = "docs/security/supply-chain-gate.yaml"
DOC = "docs/security/supply-chain-gate.md"
DOC_INDEX = "docs/README.md"
REGISTER = "docs/acceptance/production-readiness-register.yaml"
TASKS = "openspec/changes/production-platform-hardening/tasks.md"
GO_CONTRACT = "pkg/supplychain/contract.go"
GO_VERIFIER = "pkg/supplychain/verify.go"
GO_TEST = "pkg/supplychain/supplychain_test.go"
GO_BUNDLE = "pkg/supplychain/bundle.go"
GO_LOADER = "cmd/hnbctl/internal/toolkit/supply_chain.go"
GO_LOADER_TEST = "cmd/hnbctl/internal/toolkit/supply_chain_test.go"
GO_PREFLIGHT = "cmd/hnbctl/internal/cli/supply_chain_preflight.go"
GO_CLI = "cmd/hnbctl/internal/cli/release.go"
GO_CLI_TEST = "cmd/hnbctl/internal/cli/release_supply_chain_test.go"
GO_INSTALL_EXECUTE = "cmd/hnbctl/internal/cli/run.go"
GO_BOOTSTRAP_EXECUTE = "cmd/hnbctl/internal/cli/quick_install.go"
GO_UPGRADE_EXECUTE = "cmd/hnbctl/internal/cli/profile_lifecycle.go"
GO_EXECUTE_TEST = "cmd/hnbctl/internal/cli/execute_supply_chain_test.go"

TASK_LINE = "- [ ] 4.6 (HARD-004) Add cosign signature verification and Trivy/SBOM gate."

REASON_CODES = [
    "GATE_PASSED",
    "LOCK_INVALID",
    "POLICY_INVALID",
    "EVIDENCE_MISMATCH",
    "SIGNATURE_MISSING",
    "SIGNATURE_KEY_INVALID",
    "SIGNATURE_ALGORITHM_UNSUPPORTED",
    "SIGNATURE_INVALID",
    "SIGNATURE_SUBJECT_MISMATCH",
    "SBOM_DIGEST_MISMATCH",
    "SBOM_INVALID",
    "SBOM_MISSING",
    "TRIVY_INVALID",
    "TRIVY_MISSING",
    "TRIVY_SUBJECT_MISMATCH",
    "TRIVY_VULNERABILITY_BLOCKED",
]

EXPECTED_SECTIONS: dict[str, Any] = {
    "engine": {
        "name": "stdlib-go-verifier",
        "package": "pkg/supplychain",
        "contractVersion": "1.0.0",
        "liveCosign": False,
        "liveTrivy": False,
        "registryFetch": False,
        "transparencyLog": False,
        "keylessOIDC": False,
        "wiredIntoDeployment": False,
        "cliPreflight": {
            "command": "hnbctl release verify|register and install|upgrade --execute",
            "flag": "--supply-chain-evidence",
            "optIn": True,
            "default": "not-evaluated",
            "requiredForClosure": False,
            "enforcedGate": False,
            "bundleSchema": "hnb.supply-chain-evidence/v1",
            "strictJSON": True,
            "maxBundleBytes": 67108864,
            "rejectSymlinks": True,
            "gateModule": "pkg/supplychain",
            "gateFunction": "EvaluateGate",
            "loader": GO_LOADER,
            "preflight": GO_PREFLIGHT,
            "cli": GO_CLI,
            "executeFiles": [GO_INSTALL_EXECUTE, GO_BOOTSTRAP_EXECUTE, GO_UPGRADE_EXECUTE],
            "tests": [GO_TEST, GO_LOADER_TEST, GO_CLI_TEST, GO_EXECUTE_TEST],
        },
    },
    "signature": {
        "kind": "cosign-simple-signing",
        "payloadType": "cosign container image signature",
        "algorithm": "ecdsa-p256-sha256",
        "publicKeyFormat": "pkix-public-key-pem",
        "exactSubjectName": True,
        "exactSubjectDigest": True,
        "acceptedAlgorithms": ["ecdsa-p256-sha256"],
    },
    "sbom": {
        "required": True,
        "formats": ["spdx-json", "cyclonedx-json"],
        "manifestDigest": "sha256",
        "requirePackages": True,
        "fileBinding": "lock-name-convention",
    },
    "trivy": {
        "required": True,
        "schemaVersion": 2,
        "requireResultsArray": True,
        "requireArtifactMatch": True,
        "blockedSeverities": ["CRITICAL", "HIGH"],
        "closedSeveritySet": ["CRITICAL", "HIGH", "MEDIUM", "LOW"],
        "rejectUnknownSeverity": True,
    },
    "gate": {
        "requireEveryLockedImage": True,
        "rejectExtraEvidence": True,
        "failClosed": True,
        "reasonCodes": REASON_CODES,
    },
    "production": {
        "authorized": False,
        "evidenceClass": "offline-verifier-only",
        "liveCosignVerified": False,
        "liveTrivyScanned": False,
        "deploymentEnforcement": False,
        "liveReleaseEvidence": False,
        "installExecutePreflight": "opt-in",
        "enforcedForInstall": False,
        "enforcedForUpgrade": False,
    },
}

EXPECTED_BINDINGS = {
    "goContract": GO_CONTRACT,
    "goVerifier": GO_VERIFIER,
    "goTest": GO_TEST,
    "goBundle": GO_BUNDLE,
    "goLoader": GO_LOADER,
    "goLoaderTest": GO_LOADER_TEST,
    "goPreflight": GO_PREFLIGHT,
    "goCLI": GO_CLI,
    "goCLITest": GO_CLI_TEST,
    "goInstallExecute": GO_INSTALL_EXECUTE,
    "goUpgradeExecute": GO_UPGRADE_EXECUTE,
    "goExecuteTest": GO_EXECUTE_TEST,
    "doc": DOC,
}

REQUIRED_TESTS = [
    "TestCanonicalSignaturePayloadBindsNameAndDigest",
    "TestVerifySignatureAcceptsValidCosignPayload",
    "TestVerifySignatureRejectsTamperedPayloadAndSignature",
    "TestVerifySignatureRejectsSubjectMismatch",
    "TestVerifySignatureRejectsAlgorithmAndKeyFailures",
    "TestVerifySBOMAcceptsSPDXAndCycloneDX",
    "TestVerifySBOMRejectsDigestCountAndFormatMismatch",
    "TestEvaluateTrivyAcceptsCleanReportAndCountsNonBlocked",
    "TestEvaluateTrivyBlocksCriticalAndHigh",
    "TestEvaluateTrivyRejectsInvalidReports",
    "TestEvaluateGatePassesCompleteEvidence",
    "TestEvaluateGateRejectsMissingExtraAndMismatchedEvidence",
    "TestEvaluateGateRejectsEmptyLockAndInvalidPolicy",
    "TestEvaluateGateAggregatesAllComponentFailures",
]

DOC_MARKERS = [
    "offline-verifier-opt-in-cli-preflight",
    "--supply-chain-evidence",
    "supply-chain=not-evaluated",
    "hnb.supply-chain-evidence/v1",
    "release register",
    "install --execute",
    "upgrade --execute",
    "没有运行 cosign",
    "## 1. 范围与边界",
    "## 2. 签名校验契约",
    "## 3. SBOM 校验",
    "## 4. Trivy 漏洞门禁",
    "## 5. 失败关闭与门禁",
    "## 6. 与生产就绪的关系",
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


def evaluate(root: Path) -> dict[str, Any]:
    checks: list[dict[str, Any]] = []

    def check(code: str, ok: bool, detail: str) -> None:
        checks.append({"code": code, "status": "pass" if ok else "fail", "detail": detail})

    try:
        contract = load_yaml(root, CONTRACT)
    except (FileNotFoundError, GateFailure, yaml.YAMLError) as exc:
        check("SUPPLY_CHAIN_CONTRACT_SCHEMA", False, str(exc))
        return {"coherent": False, "checks": checks, "checkCount": len(checks),
                "failures": ["SUPPLY_CHAIN_CONTRACT_SCHEMA"]}

    section_problems = []
    for name, expected in EXPECTED_SECTIONS.items():
        if contract.get(name) != expected:
            section_problems.append(name)
    schema_ok = (
        contract.get("schemaVersion") == "hnb.supply-chain-gate/v1"
        and contract.get("status") == "offline-verifier-opt-in-cli-preflight"
        and contract.get("task") == "HARD-004/4.6"
        and not section_problems
    )
    check("SUPPLY_CHAIN_CONTRACT_SCHEMA", schema_ok,
          "contract pins offline verifier, exact signature/SBOM/Trivy policy and non-production flags"
          if schema_ok else f"section drift={section_problems}")

    try:
        go_contract = read(root, GO_CONTRACT)
        go_verifier = read(root, GO_VERIFIER)
        go_test = read(root, GO_TEST)
        go_bundle = read(root, GO_BUNDLE)
        go_loader = read(root, GO_LOADER)
        go_loader_test = read(root, GO_LOADER_TEST)
        go_preflight = read(root, GO_PREFLIGHT)
        go_cli = read(root, GO_CLI)
        go_cli_test = read(root, GO_CLI_TEST)
        go_install_execute = read(root, GO_INSTALL_EXECUTE)
        go_bootstrap_execute = read(root, GO_BOOTSTRAP_EXECUTE)
        go_upgrade_execute = read(root, GO_UPGRADE_EXECUTE)
        go_execute_test = read(root, GO_EXECUTE_TEST)
    except FileNotFoundError as exc:
        check("SUPPLY_CHAIN_GO_CONTRACT_BOUND", False, str(exc))
        failed = [c["code"] for c in checks if c["status"] == "fail"]
        return {"coherent": False, "checks": checks, "checkCount": len(checks), "failures": failed}

    contract_guards = [
        'ContractVersion = "1.0.0"',
        'SignaturePayloadType = "cosign container image signature"',
        'SignatureAlgorithmECDSAP256SHA256 = "ecdsa-p256-sha256"',
        "SBOMFormatSPDXJSON",
        "SBOMFormatCycloneDXJSON",
        "TrivySchemaVersion = 2",
        "func CanonicalSignaturePayload",
        "func ErrorCode",
        "func appendUnique",
        "func (p Policy) validate() error",
        "if !p.RequireEveryLockedImage || !p.RejectExtraEvidence",
    ] + [f'"{code}"' for code in REASON_CODES]
    missing_contract = [g for g in contract_guards if g not in go_contract]
    check("SUPPLY_CHAIN_GO_CONTRACT_BOUND", not missing_contract,
          f"{len(contract_guards)} Go contract constants/guards present"
          if not missing_contract else "missing: " + ", ".join(missing_contract))

    signature_guards = [
        "ev.Image != image",
        "ev.Algorithm != SignatureAlgorithmECDSAP256SHA256",
        "block, _ := pem.Decode(pemBytes)",
        'block.Type != "PUBLIC KEY"',
        "pub.Curve != elliptic.P256()",
        "payload.Critical.Type != SignaturePayloadType",
        "payload.Critical.Identity.DockerReference != image.Name",
        "payload.Critical.Image.DockerManifestDigest != image.Digest",
        "ecdsa.VerifyASN1(pub, digest[:], ev.Signature)",
        "ReasonSignatureSubjectMismatch",
        "ReasonSignatureInvalid",
    ]
    missing_signature = [g for g in signature_guards if g not in go_verifier]
    check("SUPPLY_CHAIN_SIGNATURE_GUARDS", not missing_signature,
          "signature verifier pins exact subject, ECDSA P-256 only and real signature check"
          if not missing_signature else "missing: " + ", ".join(missing_signature))

    sbom_guards = [
        'ev.Format != SBOMFormatSPDXJSON && ev.Format != SBOMFormatCycloneDXJSON',
        "expected := expectedSBOMFileName(image, ev.Format)",
        "ev.SHA256 != actual",
        "ReasonSBOMDigestMismatch",
        "ev.Packages <= 0",
        '!strings.HasPrefix(doc.SPDXVersion, "SPDX-")',
        "len(doc.Packages) != ev.Packages",
        'doc.BOMFormat != "CycloneDX"',
        "len(doc.Components) != ev.Packages",
    ]
    missing_sbom = [g for g in sbom_guards if g not in go_verifier]
    check("SUPPLY_CHAIN_SBOM_GUARDS", not missing_sbom,
          "SBOM verifier pins digest, filename, format and package-count binding"
          if not missing_sbom else "missing: " + ", ".join(missing_sbom))

    trivy_guards = [
        'if !set["CRITICAL"] || !set["HIGH"]',
        "parsed.SchemaVersion != TrivySchemaVersion",
        "parsed.Results == nil",
        "!trivyArtifactMatches(image, parsed.ArtifactName)",
        "!knownSeverities[sev]",
        "blockedSet[sev]",
        "ReasonTrivyVulnerabilityBlocked",
        "ReasonTrivySubjectMismatch",
        "ReasonTrivyInvalid",
    ]
    missing_trivy = [g for g in trivy_guards if g not in go_verifier]
    check("SUPPLY_CHAIN_TRIVY_GUARDS", not missing_trivy,
          "Trivy gate pins schema/artifact/array checks and non-weakenable CRITICAL/HIGH block"
          if not missing_trivy else "missing: " + ", ".join(missing_trivy))

    gate_guards = [
        "if err := policy.validate(); err != nil",
        "if len(lock) == 0",
        "if _, exists := lockByName[image.Name]; exists",
        "if _, exists := evidenceByName[item.Image.Name]; exists",
        "ReasonEvidenceMismatch",
        "ReasonSignatureMissing",
        "ReasonSBOMMissing",
        "ReasonTrivyMissing",
        "verdict.Passed = len(verdict.ReasonCodes) == 0",
        "if len(topReasons) > 0",
        "return GateVerdict{Passed: true, ReasonCodes: []string{ReasonGatePassed}, Images: verdicts}",
    ]
    missing_gate = [g for g in gate_guards if g not in go_verifier]
    check("SUPPLY_CHAIN_GATE_GUARDS", not missing_gate,
          "aggregate gate covers every locked image, rejects extra/duplicate evidence and fails closed"
          if not missing_gate else "missing: " + ", ".join(missing_gate))

    offline_guards = ['"crypto/ecdsa"', '"crypto/x509"', '"encoding/pem"']
    forbidden = ['"net/http"', '"os/exec"', '"crypto/tls"', '"net"']
    offline_ok = (
        all(g in go_verifier for g in offline_guards)
        and not any(g in go_verifier or g in go_contract for g in forbidden)
    )
    check("SUPPLY_CHAIN_OFFLINE_GUARDS", offline_ok,
          "verifier uses stdlib crypto only; no network, process or TLS client imports"
          if offline_ok else "missing crypto import or forbidden network/process import present")

    bundle_guards = [
        'EvidenceBundleSchemaVersion = "hnb.supply-chain-evidence/v1"',
        "MaxEvidenceBundleBytes = 64 << 20",
        "dec.DisallowUnknownFields()",
        "if err := dec.Decode(&trailing); err != io.EOF {",
        "if bundle.SchemaVersion != EvidenceBundleSchemaVersion {",
        "if len(bundle.Images) == 0 {",
    ]
    missing_bundle = [g for g in bundle_guards if g not in go_bundle]
    loader_guards = [
        "func LockImageRefs(lock *ReleaseLock) ([]supplychain.ImageRef, error)",
        "if len(lock.Images) == 0 {",
        'return nil, fmt.Errorf("duplicate locked image reference %q", ref)',
        "supplychain.ImageRef{Name: ref, Digest: digest}",
        "before.Mode()&os.ModeSymlink != 0",
        "before.Size() > supplychain.MaxEvidenceBundleBytes",
        "io.ReadAll(io.LimitReader(file, supplychain.MaxEvidenceBundleBytes+1))",
        "!os.SameFile(before, after)",
        "supplychain.DecodeEvidenceBundle(raw)",
        "supplychain.EvaluateGate(refs, evidence, supplychain.DefaultPolicy())",
    ]
    missing_loader = [g for g in loader_guards if g not in go_loader]
    cli_guards = [
        '"supply-chain-evidence"',
        "f.evaluateSupplyChain(lock)",
        '" closure=ready supply-chain=" + supplyChain',
        '"supplyChainGate": supplyChain,',
    ]
    missing_cli = [g for g in cli_guards if g not in go_cli]
    preflight_guards = [
        "func evaluateSupplyChainPreflight(lock *toolkit.ReleaseLock, evidencePath string) (string, *supplychain.GateVerdict, Result)",
        "if evidencePath == \"\" {",
        'return "not-evaluated", nil, success("")',
        "toolkit.EvaluateReleaseSupplyChain(lock, evidencePath)",
        '"supply-chain gate input rejected: "+err.Error()',
        '"supply-chain gate failed: "+strings.Join(verdict.ReasonCodes, ",")',
        'return "passed", &verdict, success("")',
    ]
    missing_preflight = [g for g in preflight_guards if g not in go_preflight]
    install_guards = [
        "supplyChain, _, gateOut := evaluateSupplyChainPreflight(lock, opts.supplyChainEvidence)",
        "return runBootstrapExecution(ctx, env, cfg, lock, opts, supplyChain)",
        '"supplyChainGate":',
    ]
    missing_install = [g for g in install_guards if g not in go_install_execute]
    bootstrap_guards = [
        '"supply-chain-evidence"',
        "if o.supplyChainEvidence != \"\" && !o.execute {",
        "func runBootstrapExecution(ctx context.Context, env *Env, cfg *toolkit.DeploymentConfig, lock *toolkit.ReleaseLock, opts installOptions, supplyChain string) Result {",
        "supplyChain=%s",
    ]
    missing_bootstrap = [g for g in bootstrap_guards if g not in go_bootstrap_execute]
    upgrade_guards = [
        '"supply-chain-evidence"',
        "if supplyChainEvidence != \"\" && !execute {",
        "supplyChain, _, gateOut := evaluateSupplyChainPreflight(lock, supplyChainEvidence)",
        "supplyChain=%s",
    ]
    missing_upgrade = [g for g in upgrade_guards if g not in go_upgrade_execute]
    register_order = go_cli.find("f.evaluateSupplyChain(lock)") < go_cli.find("newPlatformClient(clusterFlags{baseURL: f.baseURL")
    execute_order = (
        go_install_execute.find("evaluateSupplyChainPreflight(lock, opts.supplyChainEvidence)")
        < go_install_execute.find("runBootstrapExecution(ctx, env, cfg, lock, opts, supplyChain)")
        and go_install_execute.find("evaluateSupplyChainPreflight(lock, opts.supplyChainEvidence)")
        < go_install_execute.find("toolkit.CreateHistoryRun(runsDir")
        and go_upgrade_execute.find("evaluateSupplyChainPreflight(lock, supplyChainEvidence)")
        < go_upgrade_execute.find("runProfileUpgradeExecution(ctx, env, plan, configPath, lock")
    )
    cli_tests = [
        "TestReleaseVerifySupplyChainNotEvaluatedByDefault",
        "TestReleaseVerifySupplyChainPassesWithValidEvidence",
        "TestReleaseVerifySupplyChainFailsClosed",
        "TestReleaseRegisterRefusesFailedSupplyChainEvidence",
    ]
    missing_cli_tests = [t for t in cli_tests if t not in go_cli_test]
    execute_tests = [
        "TestInstallExecuteSupplyChainNotEvaluatedByDefault",
        "TestInstallExecuteSupplyChainPassesWithValidEvidence",
        "TestInstallExecuteSupplyChainFailsClosedBeforeRun",
        "TestInstallExecuteSupplyChainRejectsEvidenceWithoutExecute",
        "TestInstallBootstrapExecuteSupplyChainFailsClosedBeforeRun",
        "TestUpgradeExecuteSupplyChainNotEvaluatedByDefault",
        "TestUpgradeExecuteSupplyChainPassesWithValidEvidence",
        "TestUpgradeExecuteSupplyChainFailsClosedBeforeRun",
        "TestUpgradeExecuteSupplyChainRejectsEvidenceWithoutExecute",
    ]
    missing_execute_tests = [t for t in execute_tests if t not in go_execute_test]
    loader_tests = [
        "TestLockImageRefsRejectsIncompleteOrDuplicateLocks",
        "TestLoadSupplyChainEvidenceRejectsBadInputs",
    ]
    missing_loader_tests = [t for t in loader_tests if t not in go_loader_test]
    cli_wired = (
        not missing_bundle and not missing_loader and not missing_preflight and not missing_cli
        and not missing_cli_tests and not missing_loader_tests
        and register_order
        and '"github.com/F31/hnb/pkg/supplychain"' in go_preflight
    )
    check("SUPPLY_CHAIN_CLI_PREFLIGHT_WIRED", cli_wired,
          "opt-in CLI preflight maps every locked image, loads strict bounded evidence and fails closed before registration"
          if cli_wired else f"bundle={missing_bundle} loader={missing_loader} preflight={missing_preflight} cli={missing_cli} tests={missing_cli_tests + missing_loader_tests} register_order={register_order}")

    execute_wired = (
        not missing_install and not missing_bootstrap and not missing_upgrade
        and not missing_execute_tests and execute_order
        and "evaluateSupplyChainPreflight(lock, opts.supplyChainEvidence)"
            in go_install_execute
        and "evaluateSupplyChainPreflight(lock, supplyChainEvidence)"
            in go_upgrade_execute
    )
    check("SUPPLY_CHAIN_EXECUTE_PREFLIGHT_WIRED", execute_wired,
          "install (existing+bootstrap) and upgrade --execute run the shared opt-in preflight before run/render/cluster actions"
          if execute_wired else f"install={missing_install} bootstrap={missing_bootstrap} upgrade={missing_upgrade} tests={missing_execute_tests} execute_order={execute_order}")

    execute_boundary = (
        contract.get("production", {}).get("enforcedForInstall") is False
        and contract.get("production", {}).get("enforcedForUpgrade") is False
        and contract.get("engine", {}).get("cliPreflight", {}).get("enforcedGate") is False
        and "不是部署/" in read(root, DOC)
        and "强制门禁" in read(root, DOC)
        and "该接入仍是可选的 CLI 执行前预检" in read(root, DOC)
    )
    check("SUPPLY_CHAIN_EXECUTE_OPT_IN_BOUNDARY", execute_boundary,
          "execute preflight stays optional: no enforced gate claim in contract or doc"
          if execute_boundary else "execute preflight boundary drift (enforced flag or doc wording)")

    missing_tests = [t for t in REQUIRED_TESTS if t not in go_test]
    check("SUPPLY_CHAIN_GO_TESTS_BOUND", not missing_tests,
          f"{len(REQUIRED_TESTS)} named Go tests present" if not missing_tests
          else "missing: " + ", ".join(missing_tests))

    doc = read(root, DOC)
    doc_index = read(root, DOC_INDEX)
    missing_doc = [m for m in DOC_MARKERS if m not in doc]
    bindings = contract.get("bindings") or {}
    docs_ok = (
        not missing_doc
        and "security/supply-chain-gate.md" in doc_index
        and bindings == EXPECTED_BINDINGS
    )
    check("SUPPLY_CHAIN_DOC_AND_BINDINGS", docs_ok,
          "doc sections indexed and all Go/doc bindings resolve"
          if docs_ok else f"missing_doc={missing_doc} bindings_ok={bindings == EXPECTED_BINDINGS}")

    tasks_text = read(root, TASKS)
    register = load_yaml(root, REGISTER)
    hard004 = next((g for g in register.get("gates") or []
                    if isinstance(g, dict) and g.get("id") == "HARD-004"), None)
    blocker_text = " ".join(hard004.get("blockers") or []) if hard004 else ""
    boundary_ok = (
        register.get("productionAuthorized") is False
        and hard004 is not None and hard004.get("status") == "blocked"
        and TASK_LINE in tasks_text
        and "4.6 supply-chain gate is an offline" in blocker_text
        and "no live cosign/Trivy" in blocker_text
        and "no deployment/admission enforced wiring" in blocker_text
        and "opt-in --supply-chain-evidence offline preflight" in blocker_text
        and "no non-optional install/execute gate" in blocker_text
        and "not a deployment/admission enforced gate" in tasks_text
    )
    check("SUPPLY_CHAIN_TASK_AND_REGISTER_BOUNDARY", boundary_ok,
          "task 4.6 remains open; HARD-004 blocked with offline verifier boundary"
          if boundary_ok else "task or register boundary drift")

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
