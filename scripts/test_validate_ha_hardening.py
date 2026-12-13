#!/usr/bin/env python3
"""Negative-control tests for validate_ha_hardening.py (HARD-002, tasks 2.1-2.5).

Every test copies the real tree's relevant files into a temp root, mutates ONE
thing, and asserts the gate fails the corresponding check. This proves the gate
is not a rubber stamp. One positive test proves a coherent tree passes.

Run: cd scripts && python3 -m unittest -v test_validate_ha_hardening
"""
from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

import yaml

from validate_ha_hardening import evaluate

SOURCE = Path(__file__).resolve().parent.parent

FILES = [
    "deploy/charts/hnb/templates/availability.yaml",
    "deploy/charts/hnb/templates/profile-gate.yaml",
    "deploy/charts/hnb/overlays/lite-ha.yaml",
    "deploy/charts/hnb/test_profiles.py",
    "deploy/charts/hnb/test_candidate_components.py",
    "deploy/charts/hnb/charts/apiserver/templates/deployment.yaml",
    "deploy/charts/hnb/values.yaml",
    "deploy/monitoring/drill_evidence.py",
    "pkg/iam/tenant_token_source.go",
    "cmd/apiserver/internal/handler/agent_enrollment.go",
    "docs/deployment/service-credential-renewal.md",
    "cmd/apiserver/internal/handler/agent_onboarding.go",
    "docs/acceptance/ha-single-point-inventory.yaml",
]


def clone_tree(root: Path) -> None:
    for rel in FILES:
        src = SOURCE / rel
        dst = root / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)
    # componentRef resolution needs the chart directories to exist.
    for comp in ("postgresql", "nats", "alert-manager", "hnb-core-provider"):
        (root / "deploy/charts/hnb/charts" / comp).mkdir(parents=True, exist_ok=True)


class HAHardeningTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _fresh(self) -> None:
        for child in list(self.root.iterdir()):
            if child.is_dir():
                shutil.rmtree(child)
            else:
                child.unlink()
        clone_tree(self.root)

    def _edit(self, rel: str, old: str, new: str) -> None:
        p = self.root / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"needle not found in {rel}: {old!r}")
        p.write_text(text.replace(old, new, 1), encoding="utf-8")

    def _assert_fails(self, code: str) -> None:
        result = evaluate(self.root)
        self.assertFalse(result["coherent"], f"gate should fail on {code}")
        self.assertIn(code, result["failures"],
                      f"expected failure {code}, got {result['failures']}")

    # ---- positive control -------------------------------------------------
    def test_coherent_tree_passes(self) -> None:
        clone_tree(self.root)
        result = evaluate(self.root)
        self.assertTrue(result["coherent"], f"coherent tree failed: {result['failures']}")
        self.assertEqual(result["checkCount"], 27)

    # ---- 2.1 PDB regressions ----------------------------------------------
    def test_pdb_component_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/templates/availability.yaml",
                   '"apiserver" "platform-api"', '"platform-api"')
        self._assert_fails("PDB_COMPONENTS_PRESENT")

    def test_pdb_budget_widened_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/templates/availability.yaml",
                   "maxUnavailable: 1", "maxUnavailable: 5")
        self._assert_fails("PDB_MAX_UNAVAILABLE_ONE")

    def test_pdb_test_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/test_profiles.py",
                   "test_ha_pdb_quorum_and_drain_math", "test_removed_quorum")
        self._assert_fails("PDB_TESTS_BOUND")

    # ---- 2.2 scheduling regressions ---------------------------------------
    def test_topology_spread_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/apiserver/templates/deployment.yaml",
                   "topologySpreadConstraints:", "removedSpreadConstraints:")
        self._assert_fails("TOPOLOGY_SPREAD_EMITTED")

    def test_priority_class_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/charts/apiserver/templates/deployment.yaml",
                   "priorityClassName:", "removedPriorityClassName:")
        self._assert_fails("PRIORITY_CLASS_EMITTED")

    # ---- 2.3 Alertmanager regressions -------------------------------------
    def test_alertmanager_replica_drop_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/overlays/lite-ha.yaml",
                   "alert-manager: {replicaCount: 3}", "alert-manager: {replicaCount: 1}")
        self._assert_fails("ALERTMANAGER_THREE_REPLICAS")

    def test_notification_dedup_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/monitoring/drill_evidence.py",
                   "is reused across cycles", "is silently accepted")
        self._assert_fails("NOTIFICATION_DEDUP_TESTED")

    # ---- 2.4 static token regressions -------------------------------------
    def test_static_token_path_reintroduced_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "pkg/iam/tenant_token_source.go"
        p.write_text(p.read_text(encoding="utf-8") + "\n// host_cluster_static_token fallback for legacy onboarding\n",
                     encoding="utf-8")
        self._assert_fails("NO_STATIC_TOKEN_PATH")

    def test_enrollment_path_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("cmd/apiserver/internal/handler/agent_enrollment.go",
                   "renewable Agent sessions", "short-lived opaque sessions")
        self._assert_fails("ENROLLMENT_SESSION_PATH")

    def test_tenant_static_fallback_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("pkg/iam/tenant_token_source.go",
                   "never falls back to a shared static token",
                   "falls back to a shared static token")
        self._assert_fails("TENANT_SOURCE_NO_STATIC_FALLBACK")

    # ---- 2.5 inventory regressions ----------------------------------------
    def test_inventory_schema_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/acceptance/ha-single-point-inventory.yaml",
                   "hnb.ha-single-points/v1", "hnb.ha-single-points/v2")
        self._assert_fails("INVENTORY_SCHEMA")

    def test_inventory_single_point_removal_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/acceptance/ha-single-point-inventory.yaml"
        doc = yaml.safe_load(p.read_text(encoding="utf-8"))
        doc["singlePoints"] = [s for s in doc["singlePoints"] if s["id"] != "harbor-registry"]
        p.write_text(yaml.safe_dump(doc, sort_keys=False), encoding="utf-8")
        self._assert_fails("INVENTORY_ENTRIES")

    def test_inventory_false_certification_rejected(self) -> None:
        clone_tree(self.root)
        p = self.root / "docs/acceptance/ha-single-point-inventory.yaml"
        text = p.read_text(encoding="utf-8").replace("state: not-drilled", "state: certified", 1)
        p.write_text(text, encoding="utf-8")
        self._assert_fails("INVENTORY_EVIDENCE_HONEST")

    def test_inventory_gate_ref_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/acceptance/ha-single-point-inventory.yaml",
                   "- IN_CLUSTER_HA_UNCONFIGURED", "- INVENTED_GUARD")
        self._assert_fails("INVENTORY_GATE_REFS_RESOLVE")

    def test_inventory_component_ref_drift_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("docs/acceptance/ha-single-point-inventory.yaml",
                   "componentRef: hnb-core-provider", "componentRef: nonexistent-provider")
        self._assert_fails("INVENTORY_COMPONENT_REFS_RESOLVE")

    def test_profile_guard_removal_rejected(self) -> None:
        clone_tree(self.root)
        self._edit("deploy/charts/hnb/templates/profile-gate.yaml",
                   "HA_CONTROL_NODES_INSUFFICIENT", "HA_CONTROL_NODES_REMOVED")
        self._assert_fails("PROFILE_GATE_GUARDS_PRESENT")


if __name__ == "__main__":
    unittest.main()
