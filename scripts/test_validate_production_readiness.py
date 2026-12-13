"""Negative-control tests for scripts/validate_production_readiness.py.

A readiness gate that stays green when a source drifts, a lab report is
relabelled production, a promotion claim outruns its scope, or an archive is
declared early is not a gate. Each test here breaks exactly one of those links
against a temporary copy of the real tree and requires a fail-closed verdict.

The final tests build an *all-green* register from scratch to prove the gate
does not merely hard-code BLOCKED: only genuine, scoped, digest-matched
production evidence for every gate can produce productionAuthorized=true.
"""

from __future__ import annotations

import copy
import hashlib
import shutil
import tempfile
import unittest
from pathlib import Path
from typing import Any

import yaml

from validate_production_readiness import (
    DOCUMENT_SCHEMA,
    GATE_IDS,
    evaluate,
    load_register,
    repo_root,
)

REPO = repo_root()
REGISTER_REL = Path("docs/acceptance/production-readiness-register.yaml")


def clone_tree(tmp: Path) -> None:
    """Copy only the files the register observes, preserving relative paths."""
    doc = load_register(REPO / REGISTER_REL)
    paths: set[str] = {str(REGISTER_REL)}
    for gate in doc["gates"]:
        for check in gate.get("checks") or []:
            paths.add(check["path"])
    for claim in doc.get("promotionClaims") or []:
        for item in claim.get("evidence") or []:
            if item.get("report"):
                paths.add(item["report"])
    for rel in paths:
        src = REPO / rel
        if not src.is_file():
            continue
        dst = tmp / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


def load_local(tmp: Path) -> dict[str, Any]:
    return load_register(tmp / REGISTER_REL)


def save_local(tmp: Path, doc: dict[str, Any]) -> None:
    (tmp / REGISTER_REL).write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")


def gate(doc: dict[str, Any], gid: str) -> dict[str, Any]:
    return next(g for g in doc["gates"] if g["id"] == gid)


class ReadinessGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        clone_tree(self.root)
        self.doc = load_local(self.root)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def result(self) -> dict[str, Any]:
        return evaluate(self.doc, self.root)

    def assert_error(self, code: str) -> dict[str, Any]:
        result = self.result()
        self.assertIn(code, result["reasonCodes"], f"expected {code}, got {result['reasonCodes']}")
        self.assertFalse(result["coherent"], "an incoherent register must not pass")
        return result

    # -- Baseline: honest tree is coherent but blocked ---------------------

    def test_real_register_is_coherent_and_blocked(self) -> None:
        result = evaluate(load_register(REPO / REGISTER_REL), REPO)
        self.assertTrue(result["coherent"], result["reasonCodes"])
        self.assertFalse(result["productionAuthorized"])
        self.assertEqual(result["archiveStatus"], "blocked")
        self.assertEqual(len(result["gates"]), 12)
        self.assertEqual(result["certifiedMatrix"], [])

    def test_tampering_production_authorized_is_rejected(self) -> None:
        self.doc["productionAuthorized"] = True
        self.assert_error("FALSE_CERTIFICATION")

    def test_early_archive_claim_is_rejected(self) -> None:
        self.doc["archive"]["status"] = "certified"
        self.assert_error("FALSE_ARCHIVE_CLAIM")

    # -- Schema / gate set -------------------------------------------------

    def test_missing_gate_is_rejected(self) -> None:
        self.doc["gates"] = [g for g in self.doc["gates"] if g["id"] != "HARD-011"]
        self.assert_error("GATE_SET_INVALID")

    def test_invalid_gate_status_is_rejected(self) -> None:
        gate(self.doc, "HARD-005")["status"] = "wat"
        self.assert_error("GATE_STATUS_INVALID")

    def test_blocked_gate_without_blocker_is_rejected(self) -> None:
        gate(self.doc, "HARD-003")["blockers"] = []
        self.assert_error("BLOCKER_MISSING")

    # -- Source drift / observability --------------------------------------

    def test_source_drift_is_rejected(self) -> None:
        # HARD-007 observes slo status=proposed. Change the source only.
        slo = self.root / "deploy/monitoring/hnb-slos.yaml"
        text = slo.read_text(encoding="utf-8").replace("status: proposed", "status: approved", 1)
        slo.write_text(text, encoding="utf-8")
        self.assert_error("SOURCE_DRIFT")

    def test_source_removal_is_rejected(self) -> None:
        (self.root / "docs/runbooks/backup-restore.md").unlink()
        self.assert_error("SOURCE_UNREADABLE")

    def test_claim_flip_without_source_change_is_rejected(self) -> None:
        # Flip only HARD-003's claim to certified; its runbook still says blocked
        # and it has no production evidence, so it must not certify.
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        result = self.assert_error("FALSE_CERTIFICATION")
        self.assertFalse(result["productionAuthorized"])

    # -- Evidence grading --------------------------------------------------

    def test_functional_evidence_cannot_certify(self) -> None:
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        report_rel = "docs/acceptance/reports/20261113-incluster-ha-failover.md"
        report = self.root / report_rel
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text("functional drill\n", encoding="utf-8")
        g["evidence"] = [
            {
                "level": "functional",
                "functionalTest": True,
                "report": report_rel,
                "digest": hashlib.sha256(report.read_bytes()).hexdigest(),
            }
        ]
        g["scope"] = {k: ["x"] for k in ("os", "arch", "kubernetes", "cni", "backing")}
        self.assert_error("EVIDENCE_NOT_PRODUCTION")

    def test_missing_report_is_rejected(self) -> None:
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        g["evidence"] = [
            {
                "level": "production",
                "functionalTest": False,
                "report": "docs/acceptance/reports/does-not-exist.md",
                "digest": "0" * 64,
            }
        ]
        g["scope"] = {k: ["x"] for k in ("os", "arch", "kubernetes", "cni", "backing")}
        self.assert_error("EVIDENCE_REPORT_MISSING")

    def test_wrong_digest_is_rejected(self) -> None:
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        report_rel = "docs/acceptance/reports/prod.json"
        report = self.root / report_rel
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text("real production run\n", encoding="utf-8")
        g["evidence"] = [
            {
                "level": "production",
                "functionalTest": False,
                "report": report_rel,
                "digest": "f" * 64,
            }
        ]
        g["scope"] = {k: ["x"] for k in ("os", "arch", "kubernetes", "cni", "backing")}
        self.assert_error("EVIDENCE_DIGEST_MISMATCH")

    def test_functional_test_flag_is_rejected(self) -> None:
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        report_rel = "docs/acceptance/reports/prod2.json"
        report = self.root / report_rel
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text("run\n", encoding="utf-8")
        g["evidence"] = [
            {
                "level": "production",
                "functionalTest": True,
                "report": report_rel,
                "digest": hashlib.sha256(report.read_bytes()).hexdigest(),
            }
        ]
        g["scope"] = {k: ["x"] for k in ("os", "arch", "kubernetes", "cni", "backing")}
        self.assert_error("EVIDENCE_FUNCTIONAL_TEST")

    def test_scope_missing_is_rejected(self) -> None:
        g = gate(self.doc, "HARD-003")
        g["status"] = "certified"
        g["blockers"] = []
        self.assert_error("SCOPE_MISSING")

    # -- Scoped promotion --------------------------------------------------

    def test_certified_claim_without_coverage_is_rejected(self) -> None:
        # Claim a matrix cell certified while every gate is blocked.
        self.doc["promotionClaims"][0]["status"] = "certified"
        result = self.assert_error("FALSE_PROMOTION_CLAIM")
        self.assertIn("UNSCOPED_PROMOTION", result["reasonCodes"])

    def test_blocked_claim_is_honest(self) -> None:
        result = self.result()
        self.assertTrue(result["coherent"])
        self.assertTrue(all(c["status"] == "blocked" for c in result["promotionClaims"]))

    # -- Proof the gate can actually certify -------------------------------

    def test_full_scoped_production_evidence_authorizes(self) -> None:
        """A genuinely complete, scoped, digest-matched register certifies."""
        scope = {
            "os": ["ubuntu-24.04"],
            "arch": ["amd64"],
            "kubernetes": ["1.36.5"],
            "cni": ["cilium"],
            "backing": ["bundled"],
        }
        report_rel = "docs/acceptance/evidence/prod/report.json"
        report = self.root / report_rel
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text("production run evidence\n", encoding="utf-8")
        digest = hashlib.sha256(report.read_bytes()).hexdigest()

        for gid in GATE_IDS:
            g = gate(self.doc, gid)
            g["status"] = "certified"
            g.pop("blockers", None)
            # Make every observation healthy by rewriting both the source and
            # the expected value; this is what a real promotion would do.
            for check in g["checks"]:
                # Rewrite the source first (it still knows the old observed
                # value), then move the claim to certifiedWhen.
                self._satisfy_check(check)
                check["observed"] = check["certifiedWhen"]
            g["evidence"] = [
                {
                    "level": "production",
                    "functionalTest": False,
                    "report": report_rel,
                    "digest": digest,
                }
            ]
            g["scope"] = copy.deepcopy(scope)

        self.doc["productionAuthorized"] = True
        self.doc["archive"]["status"] = "certified"
        for claim in self.doc["promotionClaims"]:
            claim["os"] = "ubuntu-24.04"
            claim["arch"] = "amd64"
            claim["kubernetes"] = "1.36.5"
            claim["cni"] = "cilium"
            claim["backing"] = "bundled"
            claim["status"] = "certified"

        result = self.result()
        self.assertTrue(result["coherent"], result["reasonCodes"])
        self.assertTrue(result["productionAuthorized"])
        self.assertEqual(result["archiveStatus"], "certified")
        self.assertIn("ubuntu-24.04|amd64|1.36.5|cilium|bundled", result["certifiedMatrix"])
        self.assertTrue(all(c["status"] == "certified" for c in result["promotionClaims"]))

    def test_uncovered_cell_keeps_claim_blocked_even_when_authorized(self) -> None:
        """An authorized matrix does not certify a different backing."""
        scope = {
            "os": ["ubuntu-24.04"],
            "arch": ["amd64"],
            "kubernetes": ["1.36.5"],
            "cni": ["cilium"],
            "backing": ["bundled"],
        }
        report_rel = "docs/acceptance/evidence/prod3.json"
        report = self.root / report_rel
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text("run\n", encoding="utf-8")
        digest = hashlib.sha256(report.read_bytes()).hexdigest()
        for gid in GATE_IDS:
            g = gate(self.doc, gid)
            g["status"] = "certified"
            g.pop("blockers", None)
            for check in g["checks"]:
                # Rewrite the source first (it still knows the old observed
                # value), then move the claim to certifiedWhen.
                self._satisfy_check(check)
                check["observed"] = check["certifiedWhen"]
            g["evidence"] = [
                {
                    "level": "production",
                    "functionalTest": False,
                    "report": report_rel,
                    "digest": digest,
                }
            ]
            g["scope"] = copy.deepcopy(scope)
        self.doc["productionAuthorized"] = True
        self.doc["archive"]["status"] = "blocked"
        for claim in self.doc["promotionClaims"]:
            claim["os"] = "ubuntu-24.04"
            claim["arch"] = "amd64"
            claim["kubernetes"] = "1.36.5"
            claim["cni"] = "cilium"
            claim["backing"] = "external"  # NOT in the certified scope
            claim["status"] = "blocked"

        result = self.result()
        self.assertTrue(result["coherent"], result["reasonCodes"])
        self.assertTrue(result["productionAuthorized"])
        self.assertFalse(result["coherent"] is False)
        self.assertTrue(all(c["status"] == "blocked" for c in result["promotionClaims"]))
        self.assertEqual(result["archiveStatus"], "blocked")

    def _satisfy_check(self, check: dict[str, Any]) -> None:
        """Rewrite a source so its observed value equals certifiedWhen."""
        kind = check["kind"]
        path = self.root / check["path"]
        if kind == "yaml_scalar" and not path.name.endswith(".yaml"):
            # Front matter runbook: rewrite status line in the front matter.
            text = path.read_text(encoding="utf-8")
            text = text.replace(
                f"status: {check['observed']}",
                f"status: {check['certifiedWhen']}",
                1,
            )
            path.write_text(text, encoding="utf-8")
            return
        if kind == "yaml_scalar":
            doc = yaml.safe_load(path.read_text(encoding="utf-8"))
            parts = check["field"].split(".")
            cur = doc
            for part in parts[:-1]:
                cur = cur[part]
            cur[parts[-1]] = check["certifiedWhen"]
            path.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
            return
        if kind == "contains" and check["certifiedWhen"] is False:
            path.write_text(path.read_text(encoding="utf-8").replace(check["text"], ""), encoding="utf-8")
            return
        if kind == "yaml_count":
            doc = yaml.safe_load(path.read_text(encoding="utf-8"))
            entries = doc
            for part in check["list"].split("."):
                entries = entries[part]
            field = check["field"]
            for entry in entries:
                if not isinstance(entry, dict):
                    continue
                # Resolve dotted or plain field and rewrite it so the counted
                # value no longer matches `value`, driving the count to
                # certifiedWhen (0 in every fixture here).
                parts = field.split(".")
                cur = entry
                ok = True
                for part in parts[:-1]:
                    if not isinstance(cur, dict) or part not in cur:
                        ok = False
                        break
                    cur = cur[part]
                if not ok or not isinstance(cur, dict) or cur.get(parts[-1]) != check["value"]:
                    continue
                cur[parts[-1]] = "resolved"
            path.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
            return
        if kind == "yaml_map_field":
            doc = yaml.safe_load(path.read_text(encoding="utf-8"))
            mapping = doc
            for part in check["map"].split("."):
                mapping = mapping[part]
            entry = mapping[check["key"]]
            parts = check["field"].split(".")
            cur = entry
            for part in parts[:-1]:
                cur = cur[part]
            cur[parts[-1]] = check["certifiedWhen"]
            path.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
            return
        # yaml_item / contains(true): already at certifiedWhen in these fixtures.


if __name__ == "__main__":
    unittest.main()
