"""Projection CRD wiring checks: does the CRD schema actually reach the cluster?

Render-only, like the other chart tests. The important regression these cover is
placement: `helm template` ignores a chart's `crds/` directory unless
`--include-crds` is passed, and the hnbctl render path does not pass it, so a CRD
in `crds/` would be published in the chart and never installed. These tests
therefore require the CRDs to appear in plain rendered output.

Run: python3 deploy/charts/hnb/test_crds.py
Requires Helm and PyYAML. No cluster access or resource writes.
"""
import subprocess
import tempfile
import unittest
from pathlib import Path

import yaml

from test_candidate_components import CHART, WholeChartDigestTests

EXPECTED_CRDS = {
    "runtimetargets.platform.hnb.io": ("RuntimeTarget", "runtimetargets"),
    "hnboperations.platform.hnb.io": ("HnbOperation", "hnboperations"),
    "hnbreleases.platform.hnb.io": ("HnbRelease", "hnbreleases"),
    "hnbbackuppolicies.platform.hnb.io": ("HnbBackupPolicy", "hnbbackuppolicies"),
    "hnbmaintenancepolicies.platform.hnb.io": (
        "HnbMaintenancePolicy",
        "hnbmaintenancepolicies",
    ),
}

PROJECTION_GROUP = "platform.hnb.io"


class ProjectionCRDTests(unittest.TestCase):
    def render(self, extra=None):
        values = WholeChartDigestTests().render_values()
        with tempfile.TemporaryDirectory() as tmp:
            binding = Path(tmp) / "bindings.yaml"
            binding.write_text(yaml.safe_dump(values))
            args = [
                "helm",
                "template",
                "fixture",
                str(CHART),
                "-f",
                str(binding),
                "-f",
                str(CHART / "overlays" / "minimal.yaml"),
            ]
            args += extra or []
            return subprocess.run(args, capture_output=True, text=True, timeout=120)

    def crds(self, result):
        self.assertEqual(result.returncode, 0, result.stderr)
        return [
            doc
            for doc in yaml.safe_load_all(result.stdout)
            if doc and doc.get("kind") == "CustomResourceDefinition"
        ]

    def test_no_crds_directory_shadows_the_render_path(self):
        self.assertFalse(
            (CHART / "crds").exists(),
            "a chart crds/ directory is never applied by the hnbctl render path "
            "(helm template without --include-crds); keep CRDs in templates/",
        )

    def test_projection_crds_render_for_the_install_path(self):
        rendered = {crd["metadata"]["name"]: crd for crd in self.crds(self.render())}
        self.assertEqual(set(rendered), set(EXPECTED_CRDS))
        for name, (kind, plural) in EXPECTED_CRDS.items():
            crd = rendered[name]
            self.assertEqual(crd["spec"]["group"], PROJECTION_GROUP, name)
            self.assertEqual(crd["spec"]["scope"], "Namespaced", name)
            self.assertEqual(crd["spec"]["names"]["kind"], kind, name)
            self.assertEqual(crd["spec"]["names"]["plural"], plural, name)
            self.assertEqual(name, f"{plural}.{PROJECTION_GROUP}", name)
            # A projection must be derived data: uninstalling the platform may not
            # delete the schema (and with it every projection object).
            self.assertEqual(
                crd["metadata"]["annotations"]["helm.sh/resource-policy"], "keep", name
            )
            versions = crd["spec"]["versions"]
            self.assertEqual(
                [v["name"] for v in versions if v.get("storage")], ["v1alpha1"], name
            )
            self.assertTrue(all(v.get("served") for v in versions), name)
            self.assertIn("status", versions[0]["subresources"], name)
            schema = versions[0]["schema"]["openAPIV3Schema"]
            self.assertEqual(schema["properties"]["spec"]["type"], "object", name)
            # Every projection carries a fact anchor; without it a CR cannot be
            # told apart from a hand-written object.
            self.assertIn("provenance", schema["properties"]["spec"]["required"], name)

    def test_disabling_projection_removes_only_the_schema(self):
        result = self.render(["--set", "crdProjection.enabled=false"])
        self.assertEqual(self.crds(result), [])
        # HARD-012 requires the DB-only path to keep working: disabling the
        # projection must not remove any workload.
        docs = [d for d in yaml.safe_load_all(result.stdout) if d]
        self.assertTrue(
            any(d.get("kind") == "Deployment" for d in docs),
            "disabling crdProjection must not drop platform workloads",
        )


if __name__ == "__main__":
    unittest.main()
