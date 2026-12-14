#!/usr/bin/env python3
"""Fail-closed verification of the Provider runtime SDK contract (5.1/5.2).

Two things are easy to claim in a feature-flag document and easy to lose in
code:

  5.1  The shared v2 execution envelope in `pkg/providerruntime/contract.go` is
        the contract every provider is measured against. If a required field is
        renamed or dropped, or `WriteExecuteFailure` stops marking 5xx failures
        retryable, conformance stops testing the real contract while every Go
        test still passes. The audience check in `auth.go` and the fail-closed
        role supervision in `runtime.go` are the same kind of invariant.

  5.2  `cmd/provider-scaffold` renders a provider skeleton that already speaks
        that envelope and carries a generated conformance harness. The generator
        must stay stdlib-only (otherwise GOWORK=off drags IAM/Prometheus into a
        tool that should have no dependency graph), must refuse invalid config,
        must gofmt/parse-check every rendered Go file, and the generated harness
        must assert failure envelopes are fail-closed.

  5.5  `pkg/providerruntime/conformance.go` is the shared in-process v2
        compatibility suite every SDK-built provider is measured against. The
        generated harness must call it, an empty suite must never pass, retryable
        must be derived from HTTP status, and execution anchors must round-trip.

  5.6  `docs/deployment/provider-sdk-migration.md` documents the v1→v2 wire
        mapping and the independent-process↔SDK migration/rollback steps. It must
        stay indexed and must not present the in-process suite as a live
        conformance certification.

This gate is deliberately static: it binds those guarantees to stable source
needles and rejects drift. It does NOT claim a live conformance run; that is a
separate HARD-005 acceptance item and remains unproven here. The compatibility
suite it binds is an in-process contract check, not a production certification.

Run:  python3 scripts/validate_provider_sdk.py [--root DIR] [--json]
Exit: 0 when every invariant holds, 1 otherwise (fail-closed).
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

REASON = {
    "SDK_CONTRACT_PRESENT": "5.1",
    "SDK_CONTRACT_VERSION": "5.1",
    "SDK_ENVELOPE_CLOSED_FIELDS": "5.1",
    "SDK_FAILURE_FAIL_CLOSED": "5.1",
    "SDK_RETRYABLE_SERVER_ERROR": "5.1",
    "SDK_AUTH_EXACT_AUDIENCE": "5.1",
    "SDK_AUTH_MANIFEST_REQUIRED": "5.1",
    "SDK_ROLES_EMPTY_REJECTED": "5.1",
    "SDK_ROLES_FAILURE_PROPAGATES": "5.1",
    "SDK_HEALTH_THREE_ROUTES": "5.1",
    "SCAFFOLD_CMD_PRESENT": "5.2",
    "SCAFFOLD_STDLIB_ONLY_MODULE": "5.2",
    "SCAFFOLD_REGISTERED_GOWORK": "5.2",
    "SCAFFOLD_REGISTERED_DOCKERIGNORE": "5.2",
    "SCAFFOLD_GENERATOR_PRESENT": "5.2",
    "SCAFFOLD_VALIDATES_CONFIG": "5.2",
    "SCAFFOLD_SELFCHECKS_GO": "5.2",
    "SCAFFOLD_HARNESS_FAIL_CLOSED": "5.2",
    "SCAFFOLD_CLI_REFUSES_OVERWRITE": "5.2",
    "SCAFFOLD_NEGATIVE_TESTS": "5.2",
    "SDK_MIGRATED_READ_PROVIDER": "5.3",
    "SDK_MIGRATED_WRITE_PROVIDER": "5.3",
    "SDK_MULTI_ROLE_PROVIDER_MIGRATED": "5.3",
    "ISOLATION_API_PRESENT": "5.4",
    "ISOLATION_FAILURE_PEER_SURVIVES": "5.4",
    "ISOLATION_DISABLED_NEVER_RUNS": "5.4",
    "ISOLATION_IDENTITY_DISTINCT": "5.4",
    "ISOLATION_ON_OUTCOME_AUDIT": "5.4",
    "ISOLATION_ALLSTOP_DISTINCTION": "5.4",
    "ISOLATION_PROVIDER_WIRED": "5.4",
    "ISOLATION_NEGATIVE_TESTS": "5.4",
    "CONFORMANCE_CHECKER_PRESENT": "5.5",
    "CONFORMANCE_EMPTY_SUITE_FAILS": "5.5",
    "CONFORMANCE_RETRYABLE_FROM_STATUS": "5.5",
    "CONFORMANCE_ANCHORS_ECHOED": "5.5",
    "CONFORMANCE_SCAFFOLD_WIRED": "5.5",
    "CONFORMANCE_NEGATIVE_TESTS": "5.5",
    "MIGRATION_DOC_PRESENT": "5.6",
    "MIGRATION_WIRE_MAPPING": "5.6",
    "MIGRATION_ROLLBACK_BOUNDARY": "5.6",
}

CONTRACT = "pkg/providerruntime/contract.go"
AUTH = "pkg/providerruntime/auth.go"
RUNTIME = "pkg/providerruntime/runtime.go"
HEALTH = "pkg/providerruntime/health.go"
ISOLATION = "pkg/providerruntime/isolation.go"
ISOLATION_TEST = "pkg/providerruntime/isolation_test.go"
CONFORMANCE = "pkg/providerruntime/conformance.go"
CONFORMANCE_TEST = "pkg/providerruntime/conformance_test.go"
MIGRATION_DOC = "docs/deployment/provider-sdk-migration.md"
DOCS_INDEX = "docs/README.md"
# Representatives of the two provider roles that the SDK migration (5.3)
# actually covers: a read-only query path and a write/lifecycle path. The
# check binds to real SDK bootstrap usage, not to a claimed classification.
READ_PROVIDER = "cmd/kubernetes-provider/main.go"
WRITE_PROVIDER = "cmd/runtime-target-lifecycle-provider/main.go"
MULTI_ROLE_PROVIDER = "cmd/hnb-core-provider/main.go"
MULTI_ROLE_TEST = "cmd/hnb-core-provider/main_test.go"
SCAFFOLD_GO = "cmd/provider-scaffold/internal/scaffold/scaffold.go"
SCAFFOLD_TEST = "cmd/provider-scaffold/internal/scaffold/scaffold_test.go"
SCAFFOLD_MAIN = "cmd/provider-scaffold/main.go"
SCAFFOLD_MOD = "cmd/provider-scaffold/go.mod"

# Required JSON fields of the v2 execution envelope. A provider conformance
# suite is only meaningful while all of these are present in the shared type.
ENVELOPE_FIELDS = (
    "schemaVersion",
    "status",
    "executionAttemptId",
    "idempotencyKey",
    "fencingGeneration",
    "providerVersion",
    "errorCode",
    "retryable",
)


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(str(rel))
    return path.read_text(encoding="utf-8")


def has_all(text: str, needles: tuple[str, ...]) -> bool:
    return all(n in text for n in needles)


def scan_sources(root: Path) -> tuple[dict, list[str]]:
    results: dict[str, dict] = {}
    failures: list[str] = []

    def check(cid: str, ok: bool, detail: str) -> None:
        results[cid] = {"ok": bool(ok), "detail": detail}
        if not ok:
            failures.append(cid)

    # The gate must fail closed if any source it binds to is missing.
    required = [CONTRACT, AUTH, RUNTIME, HEALTH, ISOLATION, ISOLATION_TEST,
                CONFORMANCE, CONFORMANCE_TEST, MIGRATION_DOC,
                READ_PROVIDER, WRITE_PROVIDER, MULTI_ROLE_PROVIDER, MULTI_ROLE_TEST,
                SCAFFOLD_GO, SCAFFOLD_TEST, SCAFFOLD_MAIN, SCAFFOLD_MOD,
                "go.work", ".dockerignore", DOCS_INDEX]
    present = all((root / rel).is_file() for rel in required)

    contract = read(root, CONTRACT) if (root / CONTRACT).is_file() else ""
    auth = read(root, AUTH) if (root / AUTH).is_file() else ""
    runtime = read(root, RUNTIME) if (root / RUNTIME).is_file() else ""
    health = read(root, HEALTH) if (root / HEALTH).is_file() else ""
    isolation = read(root, ISOLATION) if (root / ISOLATION).is_file() else ""
    isolation_test = read(root, ISOLATION_TEST) if (root / ISOLATION_TEST).is_file() else ""
    conformance = read(root, CONFORMANCE) if (root / CONFORMANCE).is_file() else ""
    conformance_test = read(root, CONFORMANCE_TEST) if (root / CONFORMANCE_TEST).is_file() else ""
    migration_doc = read(root, MIGRATION_DOC) if (root / MIGRATION_DOC).is_file() else ""
    docs_index = read(root, DOCS_INDEX) if (root / DOCS_INDEX).is_file() else ""
    read_provider = read(root, READ_PROVIDER) if (root / READ_PROVIDER).is_file() else ""
    write_provider = read(root, WRITE_PROVIDER) if (root / WRITE_PROVIDER).is_file() else ""
    multi = read(root, MULTI_ROLE_PROVIDER) if (root / MULTI_ROLE_PROVIDER).is_file() else ""
    multi_test = read(root, MULTI_ROLE_TEST) if (root / MULTI_ROLE_TEST).is_file() else ""
    s_gate = read(root, SCAFFOLD_GO) if (root / SCAFFOLD_GO).is_file() else ""
    s_test = read(root, SCAFFOLD_TEST) if (root / SCAFFOLD_TEST).is_file() else ""
    s_main = read(root, SCAFFOLD_MAIN) if (root / SCAFFOLD_MAIN).is_file() else ""
    s_mod = read(root, SCAFFOLD_MOD) if (root / SCAFFOLD_MOD).is_file() else ""
    gowork = read(root, "go.work") if (root / "go.work").is_file() else ""
    dockerignore = read(root, ".dockerignore") if (root / ".dockerignore").is_file() else ""

    # ---- 5.1: shared contract package ----------------------------------
    check("SDK_CONTRACT_PRESENT", present and "type ExecuteResponse struct" in contract,
          "ExecuteResponse is the shared v2 envelope")
    check("SDK_CONTRACT_VERSION", '"2.0.0"' in contract and "ContractVersion" in contract,
          "ContractVersion is pinned at 2.0.0")
    check("SDK_ENVELOPE_CLOSED_FIELDS",
          has_all(contract, tuple(f'json:"{n}' for n in ENVELOPE_FIELDS)),
          "all required envelope JSON fields present: " + ", ".join(ENVELOPE_FIELDS))
    check("SDK_FAILURE_FAIL_CLOSED",
          'response.Status = "failed"' in contract and "response.ErrorCode = code" in contract
          and "response.SchemaVersion = ContractVersion" in contract,
          "WriteExecuteFailure sets status=failed, errorCode and schemaVersion")
    check("SDK_RETRYABLE_SERVER_ERROR",
          "retryable := status >= http.StatusInternalServerError" in contract
          and "response.Retryable = &retryable" in contract,
          "5xx failures are marked retryable, others are not")
    check("SDK_AUTH_EXACT_AUDIENCE",
          "audience != expectedAudience" in auth,
          "auth requires the exact provider audience")
    check("SDK_AUTH_MANIFEST_REQUIRED",
          "API_TOKEN_KEY_MANIFEST_FILE" in auth and "is required" in auth,
          "auth refuses to start without a key manifest")
    check("SDK_ROLES_EMPTY_REJECTED",
          "len(roles) == 0" in runtime and "at least one provider role is required" in runtime,
          "RunRoles fails closed on an empty role set")
    check("SDK_ROLES_FAILURE_PROPAGATES",
          'errs <- fmt.Errorf("%s: %w", role.Name(), err)' in runtime,
          "a failing role propagates with its identity")
    check("SDK_HEALTH_THREE_ROUTES",
          has_all(health, ('"/metrics"', '"/healthz"', '"/readyz"')),
          "shared health mux exposes metrics, healthz and readyz")

    # ---- 5.2: scaffold command -----------------------------------------
    check("SCAFFOLD_CMD_PRESENT", present,
          "cmd/provider-scaffold module and sources exist")
    mod_directives = [ln.strip() for ln in s_mod.splitlines()
                      if ln.strip().startswith(("require", "replace"))]
    check("SCAFFOLD_STDLIB_ONLY_MODULE",
          not mod_directives,
          "scaffold module has no require/replace directives (stdlib-only, GOWORK=off safe)")
    check("SCAFFOLD_REGISTERED_GOWORK", "cmd/provider-scaffold" in gowork,
          "scaffold command registered in go.work")
    check("SCAFFOLD_REGISTERED_DOCKERIGNORE",
          "!cmd/provider-scaffold" in dockerignore and "!cmd/provider-scaffold/**" in dockerignore,
          "scaffold command registered in .dockerignore")
    check("SCAFFOLD_GENERATOR_PRESENT",
          "func Generate(" in s_gate and "func Paths()" in s_gate and "SDKModule" in s_gate,
          "generator exposes Generate/Paths and pins the SDK module path")
    check("SCAFFOLD_VALIDATES_CONFIG",
          "func (c Config) Validate() error" in s_gate and "duplicate role" in s_gate
          and "regexp.MustCompile" in s_gate,
          "generator rejects invalid / duplicate / unsafe config")
    check("SCAFFOLD_SELFCHECKS_GO",
          "format.Source" in s_gate and "parser.ParseFile" in s_gate
          and "not valid Go" in s_gate,
          "rendered Go files are gofmt- and parse-checked before return")
    check("SCAFFOLD_HARNESS_FAIL_CLOSED",
          has_all(s_gate, ("TestGeneratedProviderContract", "wantRetryable",
                           'env.Status != "failed"', "WriteExecuteFailure")),
          "generated harness asserts retryable and failure-envelope invariants")
    check("SCAFFOLD_CLI_REFUSES_OVERWRITE",
          "use -force" in s_main and '"list"' in s_main and '"out"' in s_main,
          "CLI refuses overwrite without -force and supports -list/-out")
    check("SCAFFOLD_NEGATIVE_TESTS",
          has_all(s_test, ("TestGenerateRejectsInvalidConfig",
                           "TestGenerateRejectsInjectionInModulePath",
                           "TestGenerateRendersParsableGofmtCleanFiles")),
          "generator negative controls and gofmt control present")

    # ---- 5.3: provider SDK migration (code pre-existed; pinned here) -----
    # A read-only provider and a write provider both bootstrap through the
    # SDK's auth/tracing rather than reimplementing the cross-cutting path.
    # This binds the migration claim to real call sites; it does NOT claim a
    # live conformance run (that stays a separate acceptance item).
    check("SDK_MIGRATED_READ_PROVIDER",
          "providerruntime.LoadServiceAuthenticatorFromEnv" in read_provider
          and "providerruntime.InitTracing" in read_provider
          and "providerruntime.TracedHandler" in read_provider,
          "read-path provider bootstraps auth/tracing through the SDK")
    check("SDK_MIGRATED_WRITE_PROVIDER",
          "providerruntime.LoadServiceAuthenticatorFromEnv" in write_provider
          and "providerruntime.InitTracing" in write_provider
          and "providerruntime.TracedHandler" in write_provider,
          "write-path provider bootstraps auth/tracing through the SDK")
    check("SDK_MULTI_ROLE_PROVIDER_MIGRATED",
          "providerruntime.RunRolesIsolated" in multi
          and "providerruntime.LoadServiceAuthenticatorFromEnv" in multi,
          "multi-role provider starts through SDK isolated supervision + SDK auth")

    # ---- 5.4: multi-role isolation semantics ----------------------------
    check("ISOLATION_API_PRESENT",
          "func RunRolesIsolated(" in isolation
          and "type IsolationSpec struct" in isolation
          and "type RoleOutcome struct" in isolation
          and "type RoleState" in isolation,
          "isolated supervision API with per-role outcome exists")
    check("ISOLATION_FAILURE_PEER_SURVIVES",
          "func RunRoles(" in runtime
          and "defer cancel()" in runtime
          and "spec.Role.Run(ctx)" in isolation
          and "wg.Wait()" in isolation
          and "context.WithCancel" not in isolation
          and "cancel()" not in isolation,
          "isolated runner has no failure-triggered cancel; peers run to wg.Wait")
    check("ISOLATION_DISABLED_NEVER_RUNS",
          "State: RoleStateDisabled" in isolation
          and "if spec.Disabled" in isolation
          and "continue" in isolation,
          "disabled roles are reported and skipped without starting")
    check("ISOLATION_IDENTITY_DISTINCT",
          "spec.Identity" in isolation
          and "role name and provider identity are required" in isolation
          and "Identity:" in isolation,
          "every role must carry a non-empty distinct identity")
    check("ISOLATION_ON_OUTCOME_AUDIT",
          "onOutcome func(RoleOutcome)" in isolation
          and "onOutcome(o)" in isolation,
          "terminal outcomes fire an immediate audit callback")
    check("ISOLATION_ALLSTOP_DISTINCTION",
          "func AllEnabledFailed(" in isolation
          and "RoleStateDisabled" in isolation,
          "isolated verdict distinguishes disabled roles from failures")
    check("ISOLATION_PROVIDER_WIRED",
          "buildRoleSpecs" in multi
          and "RunRolesIsolated" in multi
          and "hnb-network-provider" in multi
          and "hnb-gateway-provider" in multi
          and "hnb-storage-provider" in multi
          and "TestBuildRoleSpecsDistinctIdentities" in multi_test
          and "TestBuildRoleSpecsDisabledRoles" in multi_test,
          "multi-role provider maps roles to isolated specs with distinct identities")
    check("ISOLATION_NEGATIVE_TESTS",
          has_all(isolation_test, ("TestRunRolesIsolatedFailureDoesNotStopPeer",
                                   "TestRunRolesIsolatedDisabledRoleNeverRuns",
                                   "TestRunRolesAllStopVsIsolated")),
          "isolation negative controls (peer survival, disabled, all-stop contrast) present")

    # ---- 5.5: SDK conformance compatibility suite ----------------------
    # The checker is in-process (httptest + captured envelopes); it must never
    # dial a live provider, and an empty suite must never report a pass.
    check("CONFORMANCE_CHECKER_PRESENT",
          has_all(conformance, ("func RunCompatibilitySuite(",
                                "func CheckSuccessEnvelope(",
                                "func CheckFailureEnvelope(",
                                "func CheckHealthRoutes(",
                                "func CheckManifestActions(",
                                "type ConformanceReport struct")),
          "shared v2 compatibility suite exposes success/failure/health/manifest checks")
    check("CONFORMANCE_EMPTY_SUITE_FAILS",
          "if len(r.Cases) == 0" in conformance
          and "return false" in conformance
          and "empty or nil suite is never a pass" in conformance,
          "empty suite is fail-closed, never a vacuous pass")
    check("CONFORMANCE_RETRYABLE_FROM_STATUS",
          "wantRetryable := httpStatus >= http.StatusInternalServerError" in conformance
          and "*env.Retryable != wantRetryable" in conformance,
          "failure retryable is derived from HTTP status, not hard-coded")
    check("CONFORMANCE_ANCHORS_ECHOED",
          has_all(conformance, ("func checkAnchors(", "env.ExecutionAttemptID != want.ExecutionAttemptID",
                                "env.IdempotencyKey != want.IdempotencyKey",
                                "env.FencingGeneration != want.FencingGeneration")),
          "success/failure checks require execution anchors to round-trip")
    check("CONFORMANCE_SCAFFOLD_WIRED",
          has_all(s_gate, ("TestGeneratedProviderSDKCompatibility",
                           "providerruntime.RunCompatibilitySuite",
                           "providerruntime.CheckSuccessEnvelope",
                           "providerruntime.CheckFailureEnvelope",
                           "providerruntime.CheckHealthRoutes"))
          and "func TestGeneratedHarnessRunsSharedCompatibilitySuite" in s_test,
          "generated provider harness runs the shared compatibility suite")
    check("CONFORMANCE_NEGATIVE_TESTS",
          has_all(conformance_test, ("TestEmptySuiteNeverPasses",
                                     "TestFailureEnvelopeDerivesRetryableFromStatus",
                                     "TestSuccessEnvelopeRejectsDrift",
                                     "TestHealthRoutesRejectMissingRoute")),
          "conformance checker negative controls (empty/anchor/retryable/health) present")

    # ---- 5.6: migration + rollback documentation -----------------------
    check("MIGRATION_DOC_PRESENT",
          present and "deployment/provider-sdk-migration.md" in docs_index
          and "Status: **procedure**, not evidence" in migration_doc,
          "migration doc exists, is indexed, and disclaims being evidence")
    check("MIGRATION_WIRE_MAPPING",
          has_all(migration_doc, ("executionAttemptId", "fencingGeneration",
                                  "X-Fencing-Token", "WriteExecuteFailure",
                                  "status: succeeded")),
          "doc maps v1 wire fields/header to the v2 envelope")
    check("MIGRATION_ROLLBACK_BOUNDARY",
          has_all(migration_doc, ("Rollback procedure", "Re-run conformance registration",
                                  "in-process", "never dials a live provider")),
          "doc carries rollback steps and the in-process-vs-live boundary")

    return results, failures


def validate(root: Path) -> dict:
    results, failures = scan_sources(root)
    return {
        "gate": "scripts/validate_provider_sdk.py",
        "coherent": not failures,
        "checks": results,
        "failures": failures,
        "checkCount": len(results),
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", default=str(REPO_ROOT))
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args(argv)
    root = Path(args.root).resolve()

    report = validate(root)
    if args.json:
        print(json.dumps(report, indent=2, sort_keys=True))
    else:
        for cid, res in report["checks"].items():
            mark = "PASS" if res["ok"] else "FAIL"
            print(f"[{mark}] {cid} ({REASON.get(cid, '?')}) {res['detail']}")
        print(f"\ncoherent={report['coherent']} checks={report['checkCount']} failures={len(report['failures'])}")
        if report["failures"]:
            print("failed invariants: " + ", ".join(report["failures"]))
    return 0 if report["coherent"] else 1


if __name__ == "__main__":
    sys.exit(main())
