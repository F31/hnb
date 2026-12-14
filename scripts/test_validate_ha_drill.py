"""Negative-control tests for the HARD-002 HA drill evidence gate."""
from __future__ import annotations

import copy
import unittest
from pathlib import Path

import yaml

import validate_ha_drill as gate


def _profile() -> dict:
    return yaml.safe_load((gate.repo_root() / "docs/acceptance/ha-drill-profile.yaml").read_text(encoding="utf-8"))


def _evidence() -> dict:
    return yaml.safe_load((gate.repo_root() / "docs/acceptance/ha-drill-evidence.yaml").read_text(encoding="utf-8"))


def _completed_bundle() -> dict:
    """A fully-formed, internally consistent PRODUCTION-grade bundle (no artifacts on disk)."""
    b = _evidence()
    b["status"] = "completed"
    b["environment"] = {
        "level": "production",
        "productionAuthorized": True,
        "functionalTest": False,
        "approvedSlo": True,
        "topology": {"availabilityZones": 3, "controlPlaneReplicas": 3, "workerNodes": 5, "externalBacking": True},
    }
    common = {
        "status": "completed",
        "traceId": "a" * 32,
        "startedAt": "2026-12-13T02:00:00Z",
        "finishedAt": "2026-12-13T03:00:00Z",
        "artifacts": {"logs": ["docs/acceptance/reports/placeholder.log"], "metrics": ["docs/acceptance/reports/placeholder.json"], "audit": ["docs/acceptance/reports/placeholder.log"]},
    }
    b["drills"] = {
        "ha3n_install": {**copy.deepcopy(common), "eventId": "ev-1", "jobId": "job-1", "idempotencyKey": "key-1",
                         "observed": {"availabilityZones": 3, "controlPlaneReplicas": 3, "workerNodes": 5, "externalBacking": True}},
        "single_node_failure": {**copy.deepcopy(common), "eventId": "ev-2", "jobId": "job-2", "idempotencyKey": "key-2",
                                "observed": {"availabilityZones": 3, "controlPlaneReplicas": 3, "workerNodes": 5, "externalBacking": True, "quorumSurvived": True, "failedComponentClasses": ["control-plane", "backing"]}},
        "rto_rpo": {**copy.deepcopy(common), "eventId": "ev-3", "jobId": "job-3", "idempotencyKey": "key-3",
                    "observed": {"rtoSeconds": 120, "rpoSeconds": 30, "committedRowsSurvived": True}},
        "promotion_rollback": {**copy.deepcopy(common), "eventId": "ev-4", "jobId": "job-4", "idempotencyKey": "key-4",
                               "observed": {"rollbackSucceeded": True, "withinRtoBudget": True, "witnessedBy": "sre-oncall"}},
    }
    return b


class GateTests(unittest.TestCase):
    def test_default_bundle_is_not_run_and_valid(self):
        self.assertEqual(gate.grade(_evidence(), _profile()), "NOT_RUN")

    def test_positive_completed_bundle_grades_production(self):
        self.assertEqual(gate.grade(_completed_bundle(), _profile()), "PRODUCTION")

    def test_functional_bundle_cannot_be_completed(self):
        b = _completed_bundle(); b["environment"]["level"] = "functional"
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_completed_without_production_auth(self):
        b = _completed_bundle(); b["environment"]["productionAuthorized"] = False
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_completed_with_functional_test_flag(self):
        b = _completed_bundle(); b["environment"]["functionalTest"] = True
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_completed_without_approved_slo(self):
        b = _completed_bundle(); b["environment"]["approvedSlo"] = False
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_missing_drill(self):
        b = _completed_bundle(); del b["drills"]["promotion_rollback"]
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_drill_marked_not_run_in_completed_bundle(self):
        b = _completed_bundle(); b["drills"]["single_node_failure"]["status"] = "not_run"
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_not_run_bundle_cannot_carry_trace(self):
        b = _evidence(); b["drills"]["ha3n_install"]["traceId"] = "b" * 32
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_ha3n_topology_below_minimum(self):
        b = _completed_bundle(); b["drills"]["ha3n_install"]["observed"]["availabilityZones"] = 1
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_single_node_failure_loses_quorum(self):
        b = _completed_bundle(); b["drills"]["single_node_failure"]["observed"]["quorumSurvived"] = False
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_rto_exceeds_budget(self):
        b = _completed_bundle(); b["drills"]["rto_rpo"]["observed"]["rtoSeconds"] = 99999
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_rpo_exceeds_budget(self):
        b = _completed_bundle(); b["drills"]["rto_rpo"]["observed"]["rpoSeconds"] = 99999
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_committed_rows_lost(self):
        b = _completed_bundle(); b["drills"]["rto_rpo"]["observed"]["committedRowsSurvived"] = False
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_rollback_not_witnessed(self):
        b = _completed_bundle(); b["drills"]["promotion_rollback"]["observed"]["witnessedBy"] = ""
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_rollback_outside_rto(self):
        b = _completed_bundle(); b["drills"]["promotion_rollback"]["observed"]["withinRtoBudget"] = False
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_reused_idempotency_key(self):
        b = _completed_bundle(); b["drills"]["rto_rpo"]["idempotencyKey"] = "key-1"
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_missing_artifact_kind(self):
        b = _completed_bundle(); del b["drills"]["ha3n_install"]["artifacts"]["audit"]
        self.assertEqual(gate.grade(b, _profile()), "INVALID")

    def test_profile_downgraded_from_production_grading(self):
        p = _profile(); p["grading"]["productionRequires"]["functionalTest"] = True
        self.assertEqual(gate.grade(_evidence(), p), "INVALID")

    def test_verify_artifacts_rejects_missing_files(self):
        b = _completed_bundle()
        self.assertEqual(gate.grade(b, _profile(), verify_artifacts=True), "INVALID")


if __name__ == "__main__":
    unittest.main()
