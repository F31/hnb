"""Negative-control tests for scripts/validate_provider_compat.py.

Every check in the gate exists because one of the three parties can drift
independently, so the fixture is a minimal three-module repository and each test
breaks exactly one agreement. A gate that still passes with a broken fixture is
not a gate.
"""

from __future__ import annotations

import json
import shutil
import tempfile
import unittest
from pathlib import Path

from validate_provider_compat import validate

MATRIX = "contracts/schema/runtime-target/v1/compatibility-matrix.json"
WORKER_HTTP = "cmd/operation-worker/internal/driver/http.go"
PROVIDER_PROFILE = "cmd/runtime-target-lifecycle-provider/internal/provider/profile.go"
READ_MODEL_MIGRATION = "database/postgresql/migrations/051_cluster_read_model_projection.sql"
GATEWAY_WRITER = "cmd/runtime-target-lifecycle-provider/internal/provider/gateway.go"

WORKER = '''package driver

const (
\tcontractVersion             = "2.0.0"
\tlifecycleProviderKubernetes = "runtime-target.lifecycle.kubernetes"
\tlifecycleProviderEdge       = "runtime-target.lifecycle.edge"
)

var lifecycleProviderIDs = map[string]bool{
\tlifecycleProviderKubernetes: true,
\tlifecycleProviderEdge:       true,
}
'''

PROFILE = '''package provider

const ContractVersion = "2.0.0"

func ProfileForProviderID(providerID string) (Profile, error) {
\tswitch providerID {
\tcase "runtime-target.lifecycle.kubernetes":
\t\treturn Profile{
\t\t\tProviderID:      providerID,
\t\t\tTargetKind:      "KubernetesTarget",
\t\t\tObservationKind: "Agent",
\t\t\tStepActions: map[string]string{
\t\t\t\t"runtime_target.kubernetes.provision-and-register": "create",
\t\t\t\t"runtime_target.kubernetes.register":               "import",
\t\t\t\t"runtime_target.kubernetes.gateway":                "gateway",
\t\t\t\t"runtime_target.kubernetes.network-policy":         "network-policy",
\t\t\t\t"runtime_target.kubernetes.add-nodes":              "node-add",
\t\t\t},
\t\t}, nil
\tcase "runtime-target.lifecycle.edge":
\t\treturn Profile{
\t\t\tProviderID:      providerID,
\t\t\tTargetKind:      "EdgeRuntimeTarget",
\t\t\tObservationKind: "CloudCore",
\t\t\tStepActions: map[string]string{
\t\t\t\t"runtime_target.edge.register":   "import",
\t\t\t\t"runtime_target.edge.unregister": "unmanage",
\t\t\t},
\t\t}, nil
\tdefault:
\t\treturn Profile{}, nil
\t}
}
'''

GATEWAY = '''package provider

var httpRouteGVR = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "httproutes"}
var gatewayGVR = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}
var referenceGrantGVR = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1beta1", Resource: "referencegrants"}
'''

INVENTORY = "package handler\n\nfunc inventory() {\n\t_ = \"apis/gateway.networking.k8s.io/v1/gatewayclasses\"\n\t_ = \"apis/gateway.networking.k8s.io/v1/gateways\"\n\t_ = \"apis/gateway.networking.k8s.io/v1beta1/namespaces/\" + ns + \"/referencegrants\"\n}\n"

MIGRATION = """-- read model
SELECT CASE target_type
    WHEN 'kubernetes' THEN 'KubernetesTarget'
    WHEN 'edge_runtime' THEN 'EdgeRuntimeTarget'
END;
"""


def matrix_document() -> dict:
    return {
        "schemaVersion": "1.0.0",
        "matrixVersion": "1.0.0",
        "providerProtocolVersion": "2.0.0",
        "rows": [
            {
                "targetKind": "KubernetesTarget",
                "providerId": "runtime-target.lifecycle.kubernetes",
                "observationSource": "Agent",
                "actions": {
                    "create": "REQUIRED",
                    "import": "REQUIRED",
                    "gateway": "REQUIRED",
                    "network-policy": "REQUIRED",
                    "node-add": "UNSUPPORTED",
                },
            },
            {
                "targetKind": "EdgeRuntimeTarget",
                "providerId": "runtime-target.lifecycle.edge",
                "observationSource": "CloudCore",
                "actions": {
                    "import": "REQUIRED",
                    "unmanage": "REQUIRED",
                    "gateway": "UNSUPPORTED",
                },
            },
        ],
    }


class Fixture(unittest.TestCase):
    def setUp(self) -> None:
        self.root = Path(tempfile.mkdtemp(prefix="hnb-compat-"))
        self.addCleanup(lambda: shutil.rmtree(self.root, ignore_errors=True))
        self.write(MATRIX, json.dumps(matrix_document(), indent=2) + "\n")
        self.write(WORKER_HTTP, WORKER)
        self.write(PROVIDER_PROFILE, PROFILE)
        self.write(GATEWAY_WRITER, GATEWAY)
        self.write("cmd/apiserver/internal/handler/network_inventory.go", INVENTORY)
        self.write(READ_MODEL_MIGRATION, MIGRATION)

    def write(self, rel: str, content: str) -> None:
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture no longer contains {old!r}")
        path.write_text(text.replace(old, new), encoding="utf-8")

    def mutate_matrix(self, change) -> None:
        document = matrix_document()
        change(document)
        self.write(MATRIX, json.dumps(document, indent=2) + "\n")

    def errors(self) -> list[str]:
        return validate(self.root)["errors"]


class ConsistentFixture(Fixture):
    def test_fixture_passes(self) -> None:
        self.assertEqual(self.errors(), [])

    def test_unreachable_step_action_is_an_explicit_exception(self) -> None:
        # node-add is implemented while the matrix marks it UNSUPPORTED; the
        # gate only accepts it because the pair is recorded as a known gap.
        self.assertEqual(self.errors(), [])

    def test_every_target_kind_must_be_projectable(self) -> None:
        self.write(READ_MODEL_MIGRATION, MIGRATION.replace("'EdgeRuntimeTarget'", "'Edge'"))
        self.assertTrue(any("read model cannot project" in e for e in self.errors()))


class ProtocolVersionDrift(Fixture):
    def test_worker_protocol_drift_fails(self) -> None:
        self.replace(WORKER_HTTP, 'contractVersion             = "2.0.0"', 'contractVersion             = "1.0.0"')
        self.assertTrue(any("protocol version 1.0.0 != matrix 2.0.0" in e for e in self.errors()))

    def test_provider_protocol_drift_fails(self) -> None:
        self.replace(PROVIDER_PROFILE, 'ContractVersion = "2.0.0"', 'ContractVersion = "1.9.0"')
        self.assertTrue(any("protocol version 1.9.0 != matrix 2.0.0" in e for e in self.errors()))

    def test_matrix_protocol_drift_fails(self) -> None:
        self.mutate_matrix(lambda doc: doc.update({"providerProtocolVersion": "3.0.0"}))
        self.assertEqual(len([e for e in self.errors() if "protocol version" in e]), 2)


class ProviderIdentityDrift(Fixture):
    def test_worker_cannot_route_a_matrix_provider(self) -> None:
        self.replace(WORKER_HTTP, "\tlifecycleProviderEdge:       true,\n", "")
        self.assertTrue(any("routable providers" in e for e in self.errors()))

    def test_provider_binary_missing_a_matrix_provider(self) -> None:
        path = self.root / PROVIDER_PROFILE
        text = path.read_text(encoding="utf-8")
        start = text.index('\tcase "runtime-target.lifecycle.edge":')
        end = text.index("\tdefault:")
        path.write_text(text[:start] + text[end:], encoding="utf-8")
        self.assertTrue(any("implemented providers" in e for e in self.errors()))

    def test_target_kind_must_match_the_row(self) -> None:
        self.replace(PROVIDER_PROFILE, 'TargetKind:      "EdgeRuntimeTarget"', 'TargetKind:      "KubernetesTarget"')
        self.assertTrue(any("serves KubernetesTarget but the matrix maps it to EdgeRuntimeTarget" in e for e in self.errors()))


class ActionCoverageDrift(Fixture):
    def test_required_action_without_implementation_fails(self) -> None:
        self.replace(
            PROVIDER_PROFILE,
            '\t\t\t\t"runtime_target.kubernetes.gateway":                "gateway",\n',
            "",
        )
        self.assertTrue(any("REQUIRED for gateway" in e for e in self.errors()))

    def test_unsupported_but_implemented_action_fails_unless_recorded(self) -> None:
        self.replace(PROVIDER_PROFILE, '"node-add"', '"node-manage"')
        self.replace(PROVIDER_PROFILE, '"runtime_target.kubernetes.add-nodes"', '"runtime_target.kubernetes.node-manage"')
        self.mutate_matrix(
            lambda doc: doc["rows"][0]["actions"].update({"node-manage": "UNSUPPORTED"})
        )
        self.assertTrue(any("implements node-manage while the matrix marks it UNSUPPORTED" in e for e in self.errors()))

    def test_implemented_action_without_a_matrix_cell_fails(self) -> None:
        self.replace(
            PROVIDER_PROFILE,
            '\t\t\t\t"runtime_target.edge.unregister": "unmanage",',
            '\t\t\t\t"runtime_target.edge.unregister": "unmanage",\n\t\t\t\t"runtime_target.edge.snapshot":    "snapshot-create",',
        )
        self.assertTrue(any("implements snapshot-create but the matrix has no cell" in e for e in self.errors()))


class GatewayVersionDrift(Fixture):
    def test_reader_and_writer_must_agree_on_the_version(self) -> None:
        self.write("cmd/apiserver/internal/handler/network_inventory.go", "package handler\n\nvar p = \"apis/gateway.networking.k8s.io/v1beta1/httproutes\"\n")
        self.assertTrue(
            any("gateway.networking.k8s.io/httproutes: expected only v1" in e for e in self.errors())
        )

    def test_reference_grants_are_v1beta1_everywhere(self) -> None:
        self.replace(GATEWAY_WRITER, "Version: \"v1beta1\", Resource: \"referencegrants\"", "Version: \"v1\", Resource: \"referencegrants\"")
        self.assertTrue(
            any("gateway.networking.k8s.io/referencegrants: expected only v1beta1" in e for e in self.errors())
        )

    def test_a_new_resource_needs_an_expectation(self) -> None:
        self.replace(
            GATEWAY_WRITER,
            "var gatewayGVR",
            'var grpcRouteGVR = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "grpcroutes"}\nvar gatewayGVR',
        )
        self.assertTrue(any("grpcroutes: used by the platform but absent" in e for e in self.errors()))

    def test_a_broken_scan_fails_instead_of_skipping(self) -> None:
        self.write(GATEWAY_WRITER, "package provider\n")
        self.write("cmd/apiserver/internal/handler/network_inventory.go", "package handler\n")
        with self.assertRaises(ValueError):
            validate(self.root)


class UnparsableSource(Fixture):
    def test_missing_source_fails_loudly(self) -> None:
        (self.root / WORKER_HTTP).unlink()
        with self.assertRaises(FileNotFoundError):
            validate(self.root)

    def test_unparsable_worker_map_fails_loudly(self) -> None:
        self.write(WORKER_HTTP, WORKER.replace("lifecycleProviderIDs", "routing"))
        with self.assertRaises(ValueError):
            validate(self.root)


class CommittedRepository(unittest.TestCase):
    def test_the_committed_repository_is_consistent(self) -> None:
        result = validate()
        self.assertEqual(result["errors"], [])
        self.assertEqual(result["providers"], 2)
        self.assertEqual(result["target_kinds"], 2)


if __name__ == "__main__":
    unittest.main()
