"""Tests for the HARD-009 profile acceptance evidence gate (9.6).

The negative controls matter more than the happy path: this gate exists so that
a render test, a fixture, or a lab run cannot be recorded as management-fleet or
Nano/Edge acceptance.
"""
from __future__ import annotations

import copy
import subprocess
import sys
import unittest
from pathlib import Path

import fleet_evidence as gate

REPO = gate.repo_root()
REGISTRY = REPO / "docs" / "acceptance" / "management-fleet-nano-evidence.yaml"
SHA = "a" * 64


def record(profile: str, assertion_ids: list[str], **overrides):
    entry = {
        "requirementId": "HARD-009",
        "profile": profile,
        "level": "production",
        "functionalTest": False,
        "productionAuthorized": True,
        "approvedBy": "release-manager",
        "approvedAt": "2026-12-01T00:00:00Z",
        "releaseLockDigest": SHA,
        "targetUid": "target-uid-0001",
        "startedAt": "2026-12-01T00:00:00Z",
        "finishedAt": "2026-12-01T02:00:00Z",
        "result": "passed",
        "reportPath": "docs/acceptance/README.md",
        "artifactDigests": {"report": SHA},
        "assertions": [
            {"id": assertion_id, "method": "live-scan"} for assertion_id in assertion_ids
        ],
    }
    entry.update(overrides)
    return entry


def base_document() -> dict:
    return copy.deepcopy(gate.load_document(REGISTRY))


def accepted_document() -> dict:
    doc = base_document()
    for name, profile in doc["profiles"].items():
        profile["evidence"] = [record(name, list(profile["requiredAssertions"]))]
    doc["status"] = "accepted"
    doc["certificationClaim"] = "certified"
    doc["hnbctlEvidenceGateStatus"] = "certified"
    return doc


class RegistryTests(unittest.TestCase):
    def test_committed_register_is_blocked(self):
        result = gate.evaluate(base_document(), REPO)
        self.assertEqual(result["status"], "blocked")
        for name, profile in result["profiles"].items():
            self.assertEqual(profile["status"], "blocked", name)
            self.assertEqual(profile["covered"], [], name)
            self.assertTrue(profile["missing"], name)

    def test_every_assertion_is_required_by_a_task(self):
        doc = base_document()
        expected = {"ManagementFleet": 7, "Nano": 5}
        for name, count in expected.items():
            self.assertEqual(len(doc["profiles"][name]["requiredAssertions"]), count, name)

    def test_blocked_render_never_claims_pass(self):
        doc = base_document()
        report = gate.render(gate.evaluate(doc, REPO), doc)
        self.assertIn("NOT A PASS", report)
        self.assertNotIn("\nPASS:", report)

    def test_schema_version_is_enforced(self):
        doc = base_document()
        doc["schemaVersion"] = "hnb.profile-evidence/v0"
        with self.assertRaises(gate.DocumentInvalid):
            gate.evaluate(doc, REPO)

    def test_missing_profiles_is_invalid(self):
        doc = base_document()
        doc["profiles"] = {}
        with self.assertRaises(gate.DocumentInvalid):
            gate.evaluate(doc, REPO)

    def test_duplicate_assertion_is_invalid(self):
        doc = base_document()
        profile = doc["profiles"]["Nano"]
        profile["requiredAssertions"] = [profile["requiredAssertions"][0]] * 2
        with self.assertRaises(gate.DocumentInvalid):
            gate.evaluate(doc, REPO)


class AcceptanceTests(unittest.TestCase):
    def test_full_production_evidence_is_accepted(self):
        result = gate.evaluate(accepted_document(), REPO)
        self.assertEqual(result["status"], "accepted", result["reasons"])
        report = gate.render(result, accepted_document())
        self.assertIn("PASS:", report)
        self.assertNotIn("NOT A PASS", report)

    def test_partial_coverage_blocks_the_profile(self):
        doc = accepted_document()
        profile = doc["profiles"]["ManagementFleet"]
        profile["evidence"] = [record("ManagementFleet", ["fleet-failover"])]
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("fleet-failover", result["profiles"]["ManagementFleet"]["covered"])
        self.assertIn(
            "external-postgresql-bound", result["profiles"]["ManagementFleet"]["missing"]
        )

    def test_one_honest_assertion_cannot_rescue_a_defective_record(self):
        doc = accepted_document()
        profile = doc["profiles"]["Nano"]
        entry = profile["evidence"][0]
        entry["assertions"].append({"id": "edge-node-install", "method": "render"})
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["profiles"]["Nano"]["covered"], [])
        self.assertEqual(result["status"], "blocked")


class EvidenceRejectionTests(unittest.TestCase):
    def assert_blocked_with(self, code: str, **overrides):
        doc = accepted_document()
        profile = doc["profiles"]["ManagementFleet"]
        profile["evidence"] = [
            record("ManagementFleet", list(profile["requiredAssertions"]), **overrides)
        ]
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked", f"{code} did not block")
        joined = " ".join(result["reasons"])
        self.assertIn(code, joined, joined)
        return result

    def test_lab_level_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_NOT_PRODUCTION", level="lab")

    def test_functional_test_flag_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_FUNCTIONAL_TEST", functionalTest=True)

    def test_unauthorized_run_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_NOT_AUTHORIZED", productionAuthorized=False)

    def test_missing_approval_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_APPROVAL_MISSING", approvedBy="   ")

    def test_unpinned_release_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_RELEASE_UNPINNED", releaseLockDigest="v1.2.3")

    def test_missing_target_identity_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_TARGET_MISSING", targetUid="")

    def test_failed_result_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_NOT_PASSED", result="failed")

    def test_missing_report_file_is_rejected(self):
        self.assert_blocked_with(
            "EVIDENCE_REPORT_MISSING",
            reportPath="docs/acceptance/reports/2099-does-not-exist.md",
        )

    def test_template_cannot_be_used_as_report(self):
        self.assert_blocked_with(
            "EVIDENCE_REPORT_MISSING",
            reportPath="docs/acceptance/hardening-observability-evidence-template.md",
        )

    def test_missing_artifact_digest_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_NO_ARTIFACT_DIGEST", artifactDigests=[])

    def test_non_sha_digest_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_NO_ARTIFACT_DIGEST", artifactDigests={"x": "ok"})

    def test_render_proof_is_rejected(self):
        doc = accepted_document()
        profile = doc["profiles"]["ManagementFleet"]
        profile["evidence"] = [
            record(
                "ManagementFleet",
                list(profile["requiredAssertions"]),
                assertions=[
                    {"id": a, "method": "render"}
                    for a in profile["requiredAssertions"]
                ],
            )
        ]
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("EVIDENCE_STATIC_PROOF_ONLY", " ".join(result["reasons"]))

    def test_plain_string_assertion_is_rejected(self):
        doc = accepted_document()
        profile = doc["profiles"]["Nano"]
        profile["evidence"] = [
            record(
                "Nano",
                [],
                assertions=list(profile["requiredAssertions"]),
            )
        ]
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("EVIDENCE_ASSERTION_UNPROVEN", " ".join(result["reasons"]))

    def test_unknown_assertion_is_rejected(self):
        doc = accepted_document()
        profile = doc["profiles"]["Nano"]
        entry = profile["evidence"][0]
        entry["assertions"].append({"id": "works-on-my-machine", "method": "live-scan"})
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("EVIDENCE_UNKNOWN_ASSERTION", " ".join(result["reasons"]))

    def test_profile_mismatch_is_rejected(self):
        doc = accepted_document()
        profile = doc["profiles"]["ManagementFleet"]
        profile["evidence"] = [
            record("Nano", list(profile["requiredAssertions"]))
        ]
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("EVIDENCE_PROFILE_MISMATCH", " ".join(result["reasons"]))

    def test_expired_evidence_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_EXPIRED", expiresAt="2020-01-01T00:00:00Z")

    def test_reversed_timestamps_are_rejected(self):
        self.assert_blocked_with(
            "EVIDENCE_TIME_INVALID", startedAt="2026-12-02T00:00:00Z"
        )

    def test_naive_timestamp_is_rejected(self):
        self.assert_blocked_with("EVIDENCE_TIME_INVALID", finishedAt="2026-12-01T02:00:00")


class ClaimConsistencyTests(unittest.TestCase):
    def test_false_certification_claim_is_flagged(self):
        doc = base_document()
        doc["status"] = "accepted"
        doc["certificationClaim"] = "certified"
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        joined = " ".join(result["reasons"])
        self.assertIn("FALSE_CERTIFICATION_CLAIM", joined)

    def test_register_cannot_outrun_hnbctl(self):
        doc = accepted_document()
        doc["hnbctlEvidenceGateStatus"] = "blocked"
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("GATE_DRIFT", " ".join(result["reasons"]))

    def test_hnbctl_cannot_claim_certified_alone(self):
        doc = base_document()
        doc["hnbctlEvidenceGateStatus"] = "certified"
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("GATE_DRIFT", " ".join(result["reasons"]))

    def test_accepted_evidence_needs_a_matching_claim(self):
        doc = accepted_document()
        doc["certificationClaim"] = "none"
        result = gate.evaluate(doc, REPO)
        self.assertEqual(result["status"], "blocked")
        self.assertIn("GATE_DRIFT", " ".join(result["reasons"]))


class CommandLineTests(unittest.TestCase):
    def run_cli(self, *args: str) -> subprocess.CompletedProcess:
        return subprocess.run(
            [sys.executable, str(REPO / "scripts" / "fleet_evidence.py"), *args],
            capture_output=True,
            text=True,
            cwd=str(REPO),
        )

    def test_default_run_reports_not_a_pass_and_exits_zero(self):
        proc = self.run_cli()
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("NOT A PASS", proc.stdout)
        self.assertIn("ManagementFleet", proc.stdout)
        self.assertIn("Nano", proc.stdout)

    def test_require_accepted_fails_on_blocked_register(self):
        proc = self.run_cli("--require-accepted")
        self.assertEqual(proc.returncode, 1, proc.stdout)

    def test_invalid_document_exits_two(self):
        tmp = REPO / "docs" / "acceptance" / ".fleet-evidence-invalid.yaml"
        self.addCleanup(lambda: tmp.unlink(missing_ok=True))
        tmp.write_text("schemaVersion: nope\nprofiles: {}\n", encoding="utf-8")
        proc = self.run_cli("--document", str(tmp))
        self.assertEqual(proc.returncode, 2, proc.stdout)
        self.assertIn("INVALID", proc.stdout)

    def test_report_file_is_written(self):
        tmp = REPO / "docs" / "acceptance" / ".fleet-evidence-report.md"
        self.addCleanup(lambda: tmp.unlink(missing_ok=True))
        proc = self.run_cli("--report", str(tmp))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("NOT A PASS", tmp.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main(verbosity=2)
