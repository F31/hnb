"""Negative-control tests for scripts/validate_runbooks.py.

A documentation gate that passes on broken documents is worse than no gate, so
every check is exercised with a fixture that must fail. The fixture is a
minimal repository: an index, one structured runbook, one evidence report, a
failure-mode matrix and just enough hnbctl CLI source to answer the vocabulary
checks.
"""

from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

import yaml

from validate_runbooks import validate

CMDS = '''package cli

var commands = []command{
\t{Name: "upgrade", Summary: "plan an upgrade"},
\t{Name: "platform", Summary: "platform changes"},
\t{Name: "application", Summary: "application changes"},
}
'''

FLAGS = '''package cli

func bind(fs *flag.FlagSet) {
\tfs.StringVar(&to, "to", "", "target")
\tfs.BoolVar(&execute, "execute", false, "execute")
\tfs.BoolVar(&rollback, "rollback", false, "rollback")
\tfs.BoolVar(&functionalTest, "functional-test", false, "functional only")
\tfs.StringVar(&runsDir, "runs-dir", "", "run history")
}
'''

MATRIX = '''schemaVersion: hnb.failure-modes/v1
modes:
  - id: FM-001
    component: postgresql
    componentRef: cmd/platform-api
    failure: "primary lost"
    recovery:
      runbook: docs/runbooks/rb-test.md
'''

EVIDENCE = "# drill\n\nrtoSeconds 33\nrpoSeconds 24\n"

RUNBOOK = '''---
schemaVersion: hnb.runbook/v1
id: RB-TEST-001
title: Test rollback
status: blocked
owner: platform
scope: "test scope"
blockers:
  - "no production route"
evidence:
  - level: functional
    report: docs/acceptance/reports/ev.md
    observedAt: "2026-11-14"
    limitations: "functional only"
---

# Test rollback

Cite the drill (`docs/acceptance/reports/ev.md`) before claiming anything.

## Preconditions

The RTO is `33 s` in the cited drill, not a production commitment.

## Abort conditions

Stop if the RPO bound has no report behind it.

## Procedure

```bash
hnbctl upgrade --to LiteHA --rollback --execute --functional-test --runs-dir <runs>
```

## Verify

Check the release reports the previous version.

## Evidence

See `docs/acceptance/reports/ev.md`.

## Current limits

No production rollback authorization route.
'''

INDEX = '''# Runbooks

| Runbook | Scope |
|---|---|
| `rb-test.md` | test runbook |
'''


class RunbookGateTest(unittest.TestCase):
    def setUp(self) -> None:
        self.root = Path(tempfile.mkdtemp(prefix="hnb-runbooks-"))
        self.write("cmd/hnbctl/internal/cli/commands.go", CMDS)
        self.write("cmd/hnbctl/internal/cli/flags.go", FLAGS)
        self.write("docs/operations/failure-mode-matrix.yaml", MATRIX)
        self.write("docs/acceptance/reports/ev.md", EVIDENCE)
        self.write("docs/runbooks/README.md", INDEX)
        self.write("docs/runbooks/rb-test.md", RUNBOOK)

    def tearDown(self) -> None:
        shutil.rmtree(self.root, ignore_errors=True)

    def write(self, rel: str, content: str) -> None:
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")

    def errors(self) -> list[str]:
        return validate(self.root)["errors"]

    def assert_error(self, fragment: str) -> None:
        found = self.errors()
        self.assertTrue(
            any(fragment in error for error in found),
            f"expected an error containing {fragment!r}, got {found}",
        )

    def test_valid_fixture_passes(self) -> None:
        self.assertEqual(self.errors(), [])

    def test_index_must_list_every_runbook(self) -> None:
        self.write("docs/runbooks/README.md", "# Runbooks\n")
        self.assert_error("does not list rb-test.md")

    def test_index_cannot_list_a_missing_file(self) -> None:
        self.write(
            "docs/runbooks/README.md",
            INDEX + "| `gone.md` | deleted |\n",
        )
        self.assert_error("lists gone.md but the file does not exist")

    def test_front_matter_is_required(self) -> None:
        self.write("docs/runbooks/rb-test.md", "# No front matter\n")
        self.assert_error("missing YAML front matter")

    def test_schema_version_is_pinned(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("schemaVersion: hnb.runbook/v1", "schemaVersion: hnb.runbook/v0"),
        )
        self.assert_error("schemaVersion must be hnb.runbook/v1")

    def test_status_is_a_closed_set(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("status: blocked", "status: probably-fine"),
        )
        self.assert_error("status must be one of")

    def test_blocked_needs_named_blockers(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace('blockers:\n  - "no production route"\n', "blockers: []\n"),
        )
        self.assert_error("status blocked requires named blockers")

    def test_certified_needs_production_evidence(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("status: blocked", "status: certified").replace(
                'blockers:\n  - "no production route"\n', ""
            ),
        )
        self.assert_error("status certified requires production-level evidence")

    def test_certified_needs_a_named_approver(self) -> None:
        certified = (
            RUNBOOK.replace("status: blocked", "status: certified")
            .replace('blockers:\n  - "no production route"\n', "")
            .replace(
                "  - level: functional",
                "  - level: production\n    digest: sha256:" + "a" * 64,
            )
        )
        self.write("docs/runbooks/rb-test.md", certified)
        self.assert_error("status certified requires a named approver")

    def test_certified_needs_a_real_digest(self) -> None:
        certified = (
            RUNBOOK.replace("status: blocked", "status: certified")
            .replace('blockers:\n  - "no production route"\n', "")
            .replace("  - level: functional", "  - level: production\n    digest: sha256:deadbeef")
            .replace('scope: "test scope"', 'scope: "test scope"\napprovedBy: "someone"')
        )
        self.write("docs/runbooks/rb-test.md", certified)
        self.assert_error("needs a sha256 digest")

    def test_every_operator_section_is_required(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("## Abort conditions", "## Things to consider"),
        )
        self.assert_error("missing '## Abort conditions' section")

    def test_current_limits_cannot_be_empty(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace(
                "No production rollback authorization route.", ""
            ),
        )
        self.assert_error("'## Current limits' is empty")

    def test_evidence_report_must_exist(self) -> None:
        (self.root / "docs/acceptance/reports/ev.md").unlink()
        self.assert_error("evidence report does not exist")

    def test_cited_paths_must_exist(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace(
                "## Verify", "## Verify\n\nSee `docs/runbooks/deleted.md` for details."
            ),
        )
        self.assert_error("cited path does not exist")

    def test_invented_command_is_rejected(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("hnbctl upgrade", "hnbctl rollback-now"),
        )
        self.assert_error("hnbctl command is not registered: 'rollback-now'")

    def test_invented_flag_is_rejected(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("--runs-dir <runs>", "--runs-dir <runs> --force-now"),
        )
        self.assert_error("hnbctl flag is not defined by the CLI: --force-now")

    def test_prose_mention_is_not_an_invocation(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace(
                "## Verify",
                "## Verify\n\nand hnbctl are the tools used, with `hnbctl upgrade` already shown.",
            ),
        )
        self.assertEqual(self.errors(), [])

    def test_legacy_status_is_frozen(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("status: blocked", "status: legacy").replace(
                'blockers:\n  - "no production route"\n', ""
            ),
        )
        self.assert_error("status legacy is frozen")

    def test_converted_legacy_file_must_leave_the_ratchet(self) -> None:
        # A file that is still on the allowlist but has been converted (or lost
        # its legacy status) is drift in the other direction.
        self.write(
            "docs/runbooks/alert-drill.md",
            RUNBOOK.replace("id: RB-TEST-001", "id: RB-DRILL-001"),
        )
        self.write(
            "docs/runbooks/README.md",
            INDEX + "| `alert-drill.md` | drill |\n",
        )
        self.assert_error("listed as legacy prose but no longer declares status legacy")

    def test_rto_claim_must_come_from_the_evidence(self) -> None:
        self.write(
            "docs/runbooks/rb-test.md",
            RUNBOOK.replace("RTO is `33 s`", "RTO is `47 s`"),
        )
        self.assert_error("RTO/RPO measurement '47 s' does not appear")

    def test_rto_claim_accepts_the_cited_number(self) -> None:
        self.assertNotIn("RTO/RPO measurement", "\n".join(self.errors()))

    def test_matrix_runbook_must_exist(self) -> None:
        self.write(
            "docs/operations/failure-mode-matrix.yaml",
            MATRIX.replace("docs/runbooks/rb-test.md", "docs/runbooks/nope.md"),
        )
        self.assert_error("points at a missing runbook")

    def test_matrix_runbook_must_be_indexed(self) -> None:
        self.write("docs/runbooks/README.md", "# Runbooks\n")
        self.assert_error("is not listed in docs/runbooks/README.md")

    def test_matrix_without_recovery_runbook_is_rejected(self) -> None:
        doc = yaml.safe_load(MATRIX)
        del doc["modes"][0]["recovery"]
        self.write(
            "docs/operations/failure-mode-matrix.yaml",
            yaml.safe_dump(doc, sort_keys=False),
        )
        self.assert_error("has no recovery.runbook")

    def test_unparseable_cli_source_fails_loudly(self) -> None:
        self.write("cmd/hnbctl/internal/cli/commands.go", "package cli\n")
        self.assert_error("could not extract commands or flags")


if __name__ == "__main__":
    unittest.main()
