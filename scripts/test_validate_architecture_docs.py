#!/usr/bin/env python3
"""Tests for validate_architecture_docs.py.

Every check has at least one negative control, because a documentation gate that
only passes is indistinguishable from no gate at all.
"""

from __future__ import annotations

import shutil
import tempfile
import textwrap
import unittest
from pathlib import Path

import validate_architecture_docs as gate

CAPACITY_GO = textwrap.dedent(
    """\
    package toolkit

    func Build(profile Profile, manifest []byte, nodes []CapacityNode, opts Options) {
    \tcpu, memory, disk := int64(1000), int64(2048), int64(20)
    \tcpu, memory, disk = 500, 1024, 10
    \tr := CapacityReport{HeadroomPercent: 30}
    \tif opts.Scope == "startup" {
    \t\tr.HeadroomPercent = 10
    \t}
    \theadroom := int64(130)
    \tif startup {
    \t\theadroom = 110
    \t}
    \tr.DownloadCacheGi = int64(len(nodes)) * 20
    \tif n.CPUMilli <= 1000 || n.MemoryMi <= 2048 || n.DiskGi < 10 {
    \t\treturn
    \t}
    \tr.Reasons = append(r.Reasons, "ALPHA_CODE")
    \tr.Reasons = append(r.Reasons, "BETA_CODE")
    \tr.Reasons = append(r.Reasons, "GAMMA_CODE")
    }
    """
)

THREAT_YAML = textwrap.dedent(
    """\
    schemaVersion: hnb.threat-model/v1
    status: draft
    assets:
      - id: A-data
        name: data
    trustBoundaries:
      - id: TB-1
        name: edge
        enforcedBy: [cmd/alpha/main.go]
    threats:
      - id: T-001
        category: spoofing
        title: t
        asset: A-data
        boundary: TB-1
        scenario: s
        impact: i
        control: c
        codeRefs: [cmd/alpha/main.go]
        verification:
          - file: cmd/alpha/main_test.go
            tests: [TestReal]
        status: enforced
        residualRisk: r
    """
)

THREAT_DOC = "# Threat model\n\nT-001 is described here.\n"

FAILURE_YAML = textwrap.dedent(
    """\
    schemaVersion: hnb.failure-modes/v1
    status: draft
    modes:
      - id: FM-001
        component: alpha
        componentRef: cmd/alpha
        failure: f
        impact: i
        detection:
          level: gap
          refs: []
          note: nothing observes this
        recovery:
          runbook: docs/runbooks/alpha.md
          steps: s
          bound: not-declared
        evidence:
          state: not-drilled
          refs: []
    """
)

FAILURE_DOC = "# Failure modes\n\nFM-001 is described here.\n"

CAPACITY_YAML = textwrap.dedent(
    """\
    schemaVersion: hnb.capacity-model/v1
    status: planning-only
    implementation: cmd/hnbctl/internal/toolkit/capacity.go
    reportSchema: capacity-report/v1
    defaults:
      reservePerNode:
        delivery: {cpuMilli: 1000, memoryMi: 2048, diskGi: 20}
        startup: {cpuMilli: 500, memoryMi: 1024, diskGi: 10}
      headroomPercent:
        delivery: 30
        startup: 10
      multiplierPercent:
        delivery: 130
        startup: 110
      downloadCacheGiPerNode: 20
    nodeMinimums:
      cpuMilliExclusive: 1000
      memoryMiExclusive: 2048
      diskGiMinimum: 10
    reasonCodes:
      - code: ALPHA_CODE
        meaning: a
      - code: BETA_CODE
        meaning: b
      - code: GAMMA_CODE
        meaning: c
    """
)

CAPACITY_DOC = "# Capacity\n\nALPHA_CODE BETA_CODE GAMMA_CODE\n"

GO_TEST = textwrap.dedent(
    """\
    package alpha

    import "testing"

    func TestReal(t *testing.T) {}
    """
)


def write(root: Path, rel: str, content: str) -> None:
    path = root / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


class FixtureCase(unittest.TestCase):
    def setUp(self) -> None:
        self.root = Path(tempfile.mkdtemp(prefix="hnb-arch-"))
        write(self.root, "cmd/alpha/main.go", "package main\n")
        write(self.root, "cmd/alpha/main_test.go", GO_TEST)
        write(self.root, "docs/security/threat-model.yaml", THREAT_YAML)
        write(self.root, "docs/security/threat-model.md", THREAT_DOC)
        write(self.root, "docs/operations/failure-mode-matrix.yaml", FAILURE_YAML)
        write(self.root, "docs/operations/failure-mode-matrix.md", FAILURE_DOC)
        write(self.root, "docs/runbooks/alpha.md", "# alpha\n")
        write(self.root, "docs/capacity-model.yaml", CAPACITY_YAML)
        write(self.root, "docs/capacity-model.md", CAPACITY_DOC)
        write(self.root, "cmd/hnbctl/internal/toolkit/capacity.go", CAPACITY_GO)

    def tearDown(self) -> None:
        shutil.rmtree(self.root, ignore_errors=True)

    def errors(self) -> list[str]:
        return gate.validate(self.root)["errors"]

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture does not contain {old!r}")
        path.write_text(text.replace(old, new), encoding="utf-8")

    def assert_error(self, needle: str) -> None:
        errors = self.errors()
        self.assertTrue(
            any(needle in error for error in errors),
            f"expected an error containing {needle!r}, got {errors}",
        )


class ValidFixtureTest(FixtureCase):
    def test_valid_fixture_has_no_errors(self) -> None:
        self.assertEqual(self.errors(), [])


class ThreatModelTest(FixtureCase):
    def test_enforced_without_verification_is_an_error(self) -> None:
        self.replace(
            "docs/security/threat-model.yaml",
            "    verification:\n      - file: cmd/alpha/main_test.go\n        tests: [TestReal]\n",
            "    verification: []\n",
        )
        self.assert_error("T-001 claims enforced with no verification")

    def test_missing_test_function_is_an_error(self) -> None:
        self.replace("docs/security/threat-model.yaml", "tests: [TestReal]", "tests: [TestGone]")
        self.assert_error("test 'TestGone' not found")

    def test_missing_verification_file_is_an_error(self) -> None:
        self.replace(
            "docs/security/threat-model.yaml",
            "file: cmd/alpha/main_test.go",
            "file: cmd/alpha/deleted_test.go",
        )
        self.assert_error("verification file missing")

    def test_missing_code_ref_is_an_error(self) -> None:
        self.replace(
            "docs/security/threat-model.yaml", "codeRefs: [cmd/alpha/main.go]", "codeRefs: [cmd/alpha/x.go]"
        )
        self.assert_error("codeRef missing: cmd/alpha/x.go")

    def test_unknown_status_is_an_error(self) -> None:
        self.replace("docs/security/threat-model.yaml", "status: enforced", "status: done")
        self.assert_error("unknown status 'done'")

    def test_unknown_category_is_an_error(self) -> None:
        self.replace("docs/security/threat-model.yaml", "category: spoofing", "category: vibes")
        self.assert_error("unknown category 'vibes'")

    def test_unknown_asset_is_an_error(self) -> None:
        self.replace("docs/security/threat-model.yaml", "asset: A-data", "asset: A-missing")
        self.assert_error("unknown asset 'A-missing'")

    def test_partial_without_residual_risk_is_an_error(self) -> None:
        self.replace("docs/security/threat-model.yaml", "status: enforced", "status: partial")
        self.replace("docs/security/threat-model.yaml", "residualRisk: r", 'residualRisk: ""')
        self.assert_error("is partial without a residualRisk")

    def test_duplicate_threat_id_is_an_error(self) -> None:
        self.replace(
            "docs/security/threat-model.yaml",
            "    codeRefs: [cmd/alpha/main.go]",
            "    codeRefs: [cmd/alpha/main.go]\n  - id: T-001",
        )
        self.assert_error("duplicate threat id T-001")

    def test_companion_doc_must_mention_every_threat(self) -> None:
        write(self.root, "docs/security/threat-model.md", "# Threat model\n")
        self.assert_error("does not mention T-001")


class FailureModeTest(FixtureCase):
    def test_gap_with_detection_refs_is_a_contradiction(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml",
            "  refs: []",
            "  refs: [cmd/alpha/main.go]",
        )
        self.assert_error("is gap but lists detection refs")

    def test_stored_without_refs_is_an_error(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml",
            "level: gap",
            "level: stored",
        )
        self.assert_error("is stored without detection refs")

    def test_missing_runbook_is_an_error(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml",
            "runbook: docs/runbooks/alpha.md",
            "runbook: docs/runbooks/gone.md",
        )
        self.assert_error("recovery runbook missing")

    def test_missing_component_ref_is_an_error(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml", "componentRef: cmd/alpha", "componentRef: cmd/beta"
        )
        self.assert_error("componentRef missing")

    def test_functional_drill_without_report_is_an_error(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml", "state: not-drilled", "state: functional-drill"
        )
        self.assert_error("claims a drill with no report reference")

    def test_gap_without_note_is_an_error(self) -> None:
        self.replace(
            "docs/operations/failure-mode-matrix.yaml",
            "note: nothing observes this",
            'note: ""',
        )
        self.assert_error("is gap without a note")


class CapacityModelTest(FixtureCase):
    def test_reserve_mismatch_is_an_error(self) -> None:
        self.replace(
            "docs/capacity-model.yaml",
            "delivery: {cpuMilli: 1000, memoryMi: 2048, diskGi: 20}",
            "delivery: {cpuMilli: 2000, memoryMi: 2048, diskGi: 20}",
        )
        self.assert_error("defaults.reservePerNode.delivery")

    def test_multiplier_mismatch_is_an_error(self) -> None:
        self.replace("docs/capacity-model.yaml", "delivery: 130", "delivery: 120")
        self.assert_error("defaults.multiplierPercent.delivery")

    def test_headroom_mismatch_is_an_error(self) -> None:
        self.replace("docs/capacity-model.yaml", "delivery: 30", "delivery: 25")
        self.assert_error("defaults.headroomPercent.delivery")

    def test_cache_mismatch_is_an_error(self) -> None:
        self.replace("docs/capacity-model.yaml", "downloadCacheGiPerNode: 20", "downloadCacheGiPerNode: 50")
        self.assert_error("downloadCacheGiPerNode")

    def test_undocumented_reason_code_is_an_error(self) -> None:
        write(
            self.root,
            "cmd/hnbctl/internal/toolkit/capacity.go",
            CAPACITY_GO.replace(
                'r.Reasons = append(r.Reasons, "GAMMA_CODE")',
                'r.Reasons = append(r.Reasons, "DELTA_CODE")',
            ),
        )
        self.assert_error("DELTA_CODE is emitted by capacity.go but undocumented")

    def test_documented_code_that_is_never_emitted_is_an_error(self) -> None:
        self.replace(
            "docs/capacity-model.yaml",
            "  - code: GAMMA_CODE\n    meaning: c\n",
            "  - code: GAMMA_CODE\n    meaning: c\n  - code: PHANTOM_CODE\n    meaning: p\n",
        )
        self.assert_error("PHANTOM_CODE is documented but never emitted")

    def test_prose_must_mention_reason_codes(self) -> None:
        write(self.root, "docs/capacity-model.md", "# Capacity\n")
        self.assert_error("does not mention reason code ALPHA_CODE")

    def test_unparseable_source_fails_loudly(self) -> None:
        write(
            self.root,
            "cmd/hnbctl/internal/toolkit/capacity.go",
            "package toolkit\n// model moved elsewhere\n",
        )
        self.assert_error("cannot extract delivery reserve")


class CommandLineTest(FixtureCase):
    def test_cli_exits_zero_when_consistent(self) -> None:
        self.assertEqual(gate.main(["--root", str(self.root)]), 0)

    def test_cli_exits_one_when_inconsistent(self) -> None:
        (self.root / "docs/security/threat-model.md").unlink()
        self.assertEqual(gate.main(["--root", str(self.root)]), 1)


if __name__ == "__main__":
    unittest.main()
