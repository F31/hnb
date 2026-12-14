"""Negative-control tests for scripts/validate_provider_sdk.py (5.1-5.4).

Every meaningful invariant is broken exactly once in an isolated copy of the
repository, then the gate must fail with that reason code. Two positive cases
prove the gate is not hard-coded to fail. A gate that stays green after the v2
envelope loses a field, or after the scaffold generator stops parse-checking
its output, is not a gate -- it is a rubber stamp.
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_provider_sdk import validate

SRC = Path(__file__).resolve().parent.parent

FILES = [
    "pkg/providerruntime/contract.go",
    "pkg/providerruntime/auth.go",
    "pkg/providerruntime/runtime.go",
    "pkg/providerruntime/health.go",
    "pkg/providerruntime/isolation.go",
    "pkg/providerruntime/isolation_test.go",
    "pkg/providerruntime/conformance.go",
    "pkg/providerruntime/conformance_test.go",
    "docs/deployment/provider-sdk-migration.md",
    "docs/README.md",
    "cmd/kubernetes-provider/main.go",
    "cmd/runtime-target-lifecycle-provider/main.go",
    "cmd/hnb-core-provider/main.go",
    "cmd/hnb-core-provider/main_test.go",
    "cmd/provider-scaffold/go.mod",
    "cmd/provider-scaffold/main.go",
    "cmd/provider-scaffold/internal/scaffold/scaffold.go",
    "cmd/provider-scaffold/internal/scaffold/scaffold_test.go",
    "go.work",
    ".dockerignore",
]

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
READ_PROVIDER = "cmd/kubernetes-provider/main.go"
WRITE_PROVIDER = "cmd/runtime-target-lifecycle-provider/main.go"
MULTI = "cmd/hnb-core-provider/main.go"
MULTI_TEST = "cmd/hnb-core-provider/main_test.go"
MOD = "cmd/provider-scaffold/go.mod"
MAIN = "cmd/provider-scaffold/main.go"
GENERATOR = "cmd/provider-scaffold/internal/scaffold/scaffold.go"
GTEST = "cmd/provider-scaffold/internal/scaffold/scaffold_test.go"
GOWORK = "go.work"
DOCKERIGNORE = ".dockerignore"


class ProviderSDKTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name) / "repo"
        self.root.mkdir()
        for rel in FILES:
            src = SRC / rel
            self.assertTrue(src.is_file(), f"fixture source missing: {rel}")
            dst = self.root / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(src, dst)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _edit(self, rel: str, old: str, new: str) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture needle absent: {old!r}")
        p.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _edit_all(self, rel: str, old: str, new: str) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture needle absent: {old!r}")
        p.write_text(text.replace(old, new), encoding="utf-8")

    def _assert_fails(self, reason: str) -> None:
        report = validate(self.root)
        self.assertFalse(report["coherent"], "gate stayed green after breaking " + reason)
        self.assertIn(reason, report["failures"])

    # ---- positive controls ----
    def test_pristine_tree_is_coherent(self) -> None:
        report = validate(self.root)
        self.assertTrue(report["coherent"], report["failures"])
        self.assertEqual(report["checkCount"], 40)

    def test_report_exposes_all_checks(self) -> None:
        report = validate(self.root)
        self.assertEqual(len(report["checks"]), 40)

    # ---- 5.1 negative controls ----
    def test_envelope_field_removed_rejected(self) -> None:
        self._edit(CONTRACT, 'FencingGeneration       string            `json:"fencingGeneration"`',
                   'FencingGeneration       string            `json:"-"`')
        self._assert_fails("SDK_ENVELOPE_CLOSED_FIELDS")

    def test_contract_version_changed_rejected(self) -> None:
        self._edit(CONTRACT, 'const ContractVersion = "2.0.0"', 'const ContractVersion = "1.0.0"')
        self._assert_fails("SDK_CONTRACT_VERSION")

    def test_failure_status_relaxed_rejected(self) -> None:
        self._edit(CONTRACT, 'response.Status = "failed"', 'response.Status = "ok"')
        self._assert_fails("SDK_FAILURE_FAIL_CLOSED")

    def test_retryable_hardcoded_rejected(self) -> None:
        self._edit(CONTRACT, "retryable := status >= http.StatusInternalServerError", "retryable := true")
        self._assert_fails("SDK_RETRYABLE_SERVER_ERROR")

    def test_auth_audience_relaxed_rejected(self) -> None:
        self._edit(AUTH, "if issuer == \"\" || audience != expectedAudience {", "if false {")
        self._assert_fails("SDK_AUTH_EXACT_AUDIENCE")

    def test_auth_manifest_not_required_rejected(self) -> None:
        self._edit(AUTH, 'return nil, errors.New("API_TOKEN_KEY_MANIFEST_FILE is required")', "return nil, nil")
        self._assert_fails("SDK_AUTH_MANIFEST_REQUIRED")

    def test_empty_roles_accepted_rejected(self) -> None:
        self._edit(RUNTIME, 'if len(roles) == 0 {', 'if false {')
        self._assert_fails("SDK_ROLES_EMPTY_REJECTED")

    def test_role_failure_swallowed_rejected(self) -> None:
        self._edit(RUNTIME, 'errs <- fmt.Errorf("%s: %w", role.Name(), err)', 'errs <- nil')
        self._assert_fails("SDK_ROLES_FAILURE_PROPAGATES")

    def test_health_route_removed_rejected(self) -> None:
        self._edit(HEALTH, 'mux.Handle("/metrics", promhttp.Handler())', '')
        self._assert_fails("SDK_HEALTH_THREE_ROUTES")

    # ---- 5.2 negative controls ----
    def test_external_dependency_added_rejected(self) -> None:
        p = self.root / MOD
        p.write_text(p.read_text(encoding="utf-8") + "\nrequire github.com/nats-io/nats.go v1.0.0\n", encoding="utf-8")
        self._assert_fails("SCAFFOLD_STDLIB_ONLY_MODULE")

    def test_gowork_registration_removed_rejected(self) -> None:
        self._edit(GOWORK, "\tcmd/provider-scaffold\n", "")
        self._assert_fails("SCAFFOLD_REGISTERED_GOWORK")

    def test_dockerignore_registration_removed_rejected(self) -> None:
        self._edit(DOCKERIGNORE, "!cmd/provider-scaffold/**\n", "")
        self._assert_fails("SCAFFOLD_REGISTERED_DOCKERIGNORE")

    def test_generator_removed_rejected(self) -> None:
        self._edit(GENERATOR, "func Generate(cfg Config)", "func build(cfg Config)")
        self._assert_fails("SCAFFOLD_GENERATOR_PRESENT")

    def test_config_validation_relaxed_rejected(self) -> None:
        self._edit(GENERATOR, 'duplicate role %q', 'repeated item %q')
        self._assert_fails("SCAFFOLD_VALIDATES_CONFIG")

    def test_gofmt_selfcheck_removed_rejected(self) -> None:
        self._edit(GENERATOR, "format.Source(content)", "content, nil")
        self._assert_fails("SCAFFOLD_SELFCHECKS_GO")

    def test_harness_fail_closed_assertion_removed_rejected(self) -> None:
        self._edit(GENERATOR, 'env.Status != "failed"', 'env.Status == "failed"')
        self._assert_fails("SCAFFOLD_HARNESS_FAIL_CLOSED")

    def test_cli_overwrite_guard_removed_rejected(self) -> None:
        self._edit(MAIN, '"refusing to overwrite %s (use -force)"', '"overwriting %s"')
        self._assert_fails("SCAFFOLD_CLI_REFUSES_OVERWRITE")

    def test_generator_negative_tests_removed_rejected(self) -> None:
        self._edit(GTEST, "func TestGenerateRejectsInvalidConfig(", "func TestInvalidConfig(")
        self._assert_fails("SCAFFOLD_NEGATIVE_TESTS")

    # ---- 5.3 negative controls ----
    def test_read_provider_sdk_bootstrap_removed_rejected(self) -> None:
        self._edit_all(READ_PROVIDER, "providerruntime.LoadServiceAuthenticatorFromEnv",
                       "localLoadAuthenticator")
        self._assert_fails("SDK_MIGRATED_READ_PROVIDER")

    def test_write_provider_sdk_bootstrap_removed_rejected(self) -> None:
        self._edit(WRITE_PROVIDER, "providerruntime.TracedHandler", "localTracedHandler")
        self._assert_fails("SDK_MIGRATED_WRITE_PROVIDER")

    def test_multi_role_provider_sdk_supervision_removed_rejected(self) -> None:
        self._edit(MULTI, "providerruntime.RunRolesIsolated", "providerruntime.RunRoles")
        self._assert_fails("SDK_MULTI_ROLE_PROVIDER_MIGRATED")

    # ---- 5.4 negative controls ----
    def test_isolation_api_removed_rejected(self) -> None:
        self._edit(ISOLATION, "func RunRolesIsolated(", "func runRolesIsolated(")
        self._assert_fails("ISOLATION_API_PRESENT")

    def test_isolation_failure_cancel_reintroduced_rejected(self) -> None:
        # Reintroducing a derived cancel into the isolated runner destroys
        # peer survival; the gate binds to the absence of context.WithCancel.
        self._edit(ISOLATION, "var mu sync.Mutex", "ctx, cancel := context.WithCancel(ctx); _ = cancel\n\tvar mu sync.Mutex")
        self._assert_fails("ISOLATION_FAILURE_PEER_SURVIVES")

    def test_isolation_disabled_guard_removed_rejected(self) -> None:
        self._edit(ISOLATION, "if spec.Disabled {", "if false {")
        self._assert_fails("ISOLATION_DISABLED_NEVER_RUNS")

    def test_isolation_identity_requirement_removed_rejected(self) -> None:
        self._edit(ISOLATION, "role name and provider identity are required", "no requirement")
        self._assert_fails("ISOLATION_IDENTITY_DISTINCT")

    def test_isolation_audit_callback_removed_rejected(self) -> None:
        self._edit_all(ISOLATION, "onOutcome(o)", "func(RoleOutcome) {}")
        self._assert_fails("ISOLATION_ON_OUTCOME_AUDIT")

    def test_isolation_allstop_verdict_removed_rejected(self) -> None:
        self._edit(ISOLATION, "func AllEnabledFailed(", "func allFailed(")
        self._assert_fails("ISOLATION_ALLSTOP_DISTINCTION")

    def test_isolation_provider_distinct_identity_removed_rejected(self) -> None:
        self._edit(MULTI, '"hnb-storage-provider"', '"hnb-gateway-provider"')
        self._assert_fails("ISOLATION_PROVIDER_WIRED")

    def test_isolation_negative_tests_removed_rejected(self) -> None:
        self._edit(ISOLATION_TEST, "func TestRunRolesIsolatedFailureDoesNotStopPeer(",
                   "func TestPeerSurvival(")
        self._assert_fails("ISOLATION_NEGATIVE_TESTS")

    # ---- 5.5 negative controls ----
    def test_conformance_checker_removed_rejected(self) -> None:
        self._edit(CONFORMANCE, "func RunCompatibilitySuite(", "func collectSuite(")
        self._assert_fails("CONFORMANCE_CHECKER_PRESENT")

    def test_empty_suite_pass_reintroduced_rejected(self) -> None:
        self._edit(CONFORMANCE, "if len(r.Cases) == 0 {", "if false {")
        self._assert_fails("CONFORMANCE_EMPTY_SUITE_FAILS")

    def test_retryable_hardcoded_in_checker_rejected(self) -> None:
        self._edit(CONFORMANCE,
                   "wantRetryable := httpStatus >= http.StatusInternalServerError",
                   "wantRetryable := true")
        self._assert_fails("CONFORMANCE_RETRYABLE_FROM_STATUS")

    def test_anchor_echo_requirement_removed_rejected(self) -> None:
        self._edit(CONFORMANCE, "env.FencingGeneration != want.FencingGeneration",
                   "false")
        self._assert_fails("CONFORMANCE_ANCHORS_ECHOED")

    def test_scaffold_conformance_wiring_removed_rejected(self) -> None:
        self._edit(GENERATOR, "providerruntime.RunCompatibilitySuite",
                   "providerruntime.collectSuite")
        self._assert_fails("CONFORMANCE_SCAFFOLD_WIRED")

    def test_conformance_negative_tests_removed_rejected(self) -> None:
        self._edit(CONFORMANCE_TEST, "func TestEmptySuiteNeverPasses(",
                   "func TestEmptySuite(")
        self._assert_fails("CONFORMANCE_NEGATIVE_TESTS")

    # ---- 5.6 negative controls ----
    def test_migration_doc_index_removed_rejected(self) -> None:
        self._edit(DOCS_INDEX, "deployment/provider-sdk-migration.md",
                   "deployment/removed-migration.md")
        self._assert_fails("MIGRATION_DOC_PRESENT")

    def test_migration_wire_mapping_removed_rejected(self) -> None:
        self._edit_all(MIGRATION_DOC, "X-Fencing-Token", "X-Fence-Token")
        self._assert_fails("MIGRATION_WIRE_MAPPING")

    def test_migration_rollback_boundary_removed_rejected(self) -> None:
        self._edit(MIGRATION_DOC, "never dials a live provider",
                   "also dials a live provider")
        self._assert_fails("MIGRATION_ROLLBACK_BOUNDARY")


if __name__ == "__main__":
    unittest.main()
