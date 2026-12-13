"""Negative-control tests for scripts/validate_feature_flags.py.

Each test breaks exactly one link between the staged-flag contract and its
execution point. A gate that stays green when the source moved or a rollback
switch disappeared is not a gate.
"""

from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

import yaml

from validate_feature_flags import validate

FILES = {
    "docs/deployment/feature-flags.yaml": '''schemaVersion: hnb.feature-flags/v1
status: review-artefact
capabilities:
  crdProjection:
    status: enforced
    stages: ["off", active]
    default: active
    executionPoints:
      - kind: chart-value
        ref: "deploy/charts/hnb/values.yaml:crdProjection"
        values: {"off": "false", active: "true"}
      - kind: controller-env
        ref: "cmd/projection-controller/main.go:PROJECTION_DRY_RUN"
    rollback:
      from: active
      to: "off"
      switch: "helm upgrade --set crdProjection.enabled=false"
      guarantee: "DB-only read/write path continues"
      test: "deploy/charts/hnb/test_crds.py:test_disabling_projection_removes_only_the_schema"
  sdkRuntime:
    status: enforced
    stages: [contract, read, write]
    default: all
    executionPoints:
      - kind: go-package
        ref: "cmd/apiserver/internal/capability/capability.go:StageOrder"
      - kind: server-env
        ref: "cmd/apiserver/main.go:ClusterCapabilities"
    rollback:
      from: write
      to: read
      switch: "remove cluster.write from CLUSTER_CAPABILITIES"
      guarantee: "read routes stay up"
      test: "cmd/apiserver/internal/router/capability_gate_test.go"
  securityEnforcement:
    status: partial
    stages: [allow, require_approval, deny]
    default: require_approval
    executionPoints:
      - kind: server-env
        ref: "cmd/platform-api/internal/config/config.go:STALE_UPGRADE_POLICY"
      - kind: server-env
        ref: "cmd/platform-api/internal/config/config.go:STALE_UNMANAGE_POLICY"
      - kind: go-package
        ref: "cmd/platform-api/internal/stale/policy.go:Outcome"
    rollback:
      from: deny
      to: require_approval
      switch: "STALE_UPGRADE_POLICY=require_approval"
      guarantee: "audit rows still written"
      test: "cmd/platform-api/internal/api/server_test.go"
  backupExecution:
    status: partial
    stages: ["off", active]
    default: "off"
    executionPoints:
      - kind: chart-value
        ref: "deploy/charts/hnb/values.yaml:backup-worker"
        values: {"off": "false", active: "true"}
      - kind: worker-env
        ref: "cmd/backup-worker/main.go:BACKUP_INTERVAL"
    rollback:
      from: active
      to: "off"
      switch: "helm upgrade --set backup-worker.enabled=false"
      guarantee: "retained backups not deleted"
      test: "deploy/charts/hnb/test_candidate_components.py"
''',
    "deploy/charts/hnb/values.yaml": "crdProjection:\n  enabled: true\nbackup-worker:\n  enabled: false\n",
    "cmd/projection-controller/main.go": 'os.Getenv("PROJECTION_DRY_RUN")\n',
    "cmd/apiserver/internal/capability/capability.go": "var StageOrder = []\nfunc isKnown() {}\n",
    "cmd/apiserver/main.go": "cfg.ClusterCapabilities\ncapability.FromCSV(cfg.ClusterCapabilities)\n",
    "cmd/platform-api/internal/config/config.go": 'getEnv("STALE_UPGRADE_POLICY", "require_approval")\ngetEnv("STALE_UNMANAGE_POLICY", "require_approval")\n',
    "cmd/platform-api/internal/stale/policy.go": 'type Outcome string\nconst OutcomeRequireApproval Outcome = "require_approval"\n',
    "cmd/backup-worker/main.go": 'durationEnv("BACKUP_INTERVAL", 24*time.Hour)\nfunc runSchedule() {}\n',
    "deploy/charts/hnb/test_crds.py": 'self.render(["--set", "crdProjection.enabled=false"])\nassert "Deployment"\n# def test_disabling_projection_removes_only_the_schema\n',
    "cmd/apiserver/internal/router/capability_gate_test.go": "package router\n",
    "cmd/platform-api/internal/api/server_test.go": "package api\n",
    "deploy/charts/hnb/test_candidate_components.py": "# backup worker component tests\n",
}


class FeatureFlagGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        for rel, content in FILES.items():
            path = self.root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def write(self, rel: str, content: str) -> None:
        (self.root / rel).write_text(content, encoding="utf-8")

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, rel)
        path.write_text(text.replace(old, new, 1), encoding="utf-8")

    def assert_has_error(self, needle: str) -> None:
        result = validate(self.root)
        self.assertTrue(
            any(needle in e for e in result["errors"]),
            f"expected error containing {needle!r}, got {result['errors']}",
        )

    def test_fixture_is_valid(self) -> None:
        self.assertEqual(validate(self.root)["errors"], [])

    def test_missing_capability_is_caught(self) -> None:
        path = self.root / "docs/deployment/feature-flags.yaml"
        data = yaml.safe_load(path.read_text(encoding="utf-8"))
        del data["capabilities"]["backupExecution"]
        path.write_text(yaml.safe_dump(data, sort_keys=False), encoding="utf-8")
        self.assert_has_error("missing capabilities")

    def test_bare_off_is_not_a_stage(self) -> None:
        # YAML 1.1 parses bare `off` as boolean False; the gate must see the
        # stage list has no string "off" and refuse.
        self.replace("docs/deployment/feature-flags.yaml",
                     'stages: ["off", active]\n    default: active',
                     'stages: [off, active]\n    default: active')
        self.assert_has_error("safe rollback stage")

    def test_code_ref_symbol_removed_is_caught(self) -> None:
        self.replace("cmd/projection-controller/main.go", "PROJECTION_DRY_RUN", "PROJECTION_PREVIEW")
        self.assert_has_error("not found in")

    def test_execution_point_file_deleted_is_caught(self) -> None:
        (self.root / "cmd/apiserver/main.go").unlink()
        # Ref symbol lookup fails loudly, not skipped.
        with self.assertRaises(FileNotFoundError):
            validate(self.root)

    def test_rollback_switch_removed_is_caught(self) -> None:
        self.replace("docs/deployment/feature-flags.yaml",
                     'switch: "helm upgrade --set crdProjection.enabled=false"',
                     'switch: ""')
        self.assert_has_error("rollback.switch is required")

    def test_rollback_test_missing_file_is_caught(self) -> None:
        self.replace("docs/deployment/feature-flags.yaml",
                     "test: \"deploy/charts/hnb/test_crds.py:test_disabling_projection_removes_only_the_schema\"",
                     "test: \"deploy/charts/hnb/not_here.py:test_x\"")
        self.assert_has_error("rollback test file does not exist")

    def test_rollback_to_undeclared_stage_is_caught(self) -> None:
        self.replace("docs/deployment/feature-flags.yaml",
                     '      to: read\n      switch: "remove cluster.write',
                     '      to: phantom\n      switch: "remove cluster.write')
        self.assert_has_error("rollback.to")

    def test_projection_off_literal_drift_is_caught(self) -> None:
        self.replace("deploy/charts/hnb/test_crds.py",
                     '"crdProjection.enabled=false"', '"crdProjection.enabled=true"')
        self.assert_has_error("projection-off test no longer disables")

    def test_projection_db_guarantee_removed_is_caught(self) -> None:
        self.replace("deploy/charts/hnb/test_crds.py", 'assert "Deployment"', "assert True")
        self.assert_has_error("projection-off test no longer asserts DB workloads survive")

    def test_chart_value_literal_drift_is_caught(self) -> None:
        self.replace("deploy/charts/hnb/values.yaml", "enabled: false", "enabled: true")
        self.assert_has_error("does not contain 'false'")

    def test_enforced_cannot_hide_unimplemented_stage(self) -> None:
        path = self.root / "docs/deployment/feature-flags.yaml"
        text = path.read_text(encoding="utf-8")
        text = text.replace("  sdkRuntime:\n    status: enforced", "  sdkRuntime:\n    status: enforced\n    limits:\n      - \"no dry-run stage yet\"", 1)
        path.write_text(text, encoding="utf-8")
        self.assert_has_error("declares an unimplemented stage")

    def test_verification_symbol_removed_is_caught(self) -> None:
        self.replace("cmd/apiserver/internal/router/capability_gate_test.go",
                     "package router", "package other")
        # fixture has no verification block; inject one referencing a symbol
        path = self.root / "docs/deployment/feature-flags.yaml"
        text = path.read_text(encoding="utf-8")
        text = text.replace(
            "      test: \"cmd/apiserver/internal/router/capability_gate_test.go\"",
            "      test: \"cmd/apiserver/internal/router/capability_gate_test.go\"\n"
            "    verification:\n"
            "      - \"cmd/apiserver/internal/router/capability_gate_test.go:TestMissing\"\n", 1)
        path.write_text(text, encoding="utf-8")
        self.assert_has_error("verification symbol")

    def test_unknown_status_is_caught(self) -> None:
        self.replace("docs/deployment/feature-flags.yaml",
                     "  sdkRuntime:\n    status: enforced", "  sdkRuntime:\n    status: certified")
        self.assert_has_error("unknown status")

    def test_ungoverned_execution_point_is_caught(self) -> None:
        # Add a source file the gate knows about but no capability references.
        self.write("cmd/backup-worker/main.go", 'durationEnv("BACKUP_INTERVAL", 24*time.Hour)\n')
        self.replace("docs/deployment/feature-flags.yaml",
                     '        ref: "cmd/backup-worker/main.go:BACKUP_INTERVAL"\n', "")
        self.assert_has_error("execution point not governed")

    def test_unparsable_contract_fails_loudly(self) -> None:
        self.write("docs/deployment/feature-flags.yaml", "not: [valid\n")
        with self.assertRaises(yaml.YAMLError):
            validate(self.root)


if __name__ == "__main__":
    unittest.main()
