"""Profile rendering + capacity CLI integration; synthetic bindings, not certification."""
import json
from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml
from test_candidate_components import CHART, WholeChartDigestTests


class ProfileTests(unittest.TestCase):
    def render(self, overlays, extra=None):
        values = WholeChartDigestTests().render_values()
        with tempfile.TemporaryDirectory() as tmp:
            binding = Path(tmp) / "bindings.yaml"
            binding.write_text(yaml.safe_dump(values))
            args = ["helm", "template", "fixture", str(CHART), "-f", str(binding)]
            for overlay in overlays:
                args += ["-f", str(CHART / "overlays" / (overlay + ".yaml"))]
            args += extra or []
            return subprocess.run(args, capture_output=True, text=True, timeout=120)

    def test_minimal_includes_t1_and_excludes_optional_packs(self):
        result = self.render(["minimal"])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = list(yaml.safe_load_all(result.stdout))
        workloads = {d["metadata"]["name"] for d in docs if d and d["kind"] in ("Deployment", "StatefulSet")}
        for name in ("alert-manager", "cluster-agent", "plugin-worker", "portal", "network-registry", "hnb-core-provider"):
            self.assertIn(name, workloads)
        for name in ("edge-provider", "karmada-provider", "gslb-controller"):
            self.assertNotIn(name, workloads)
        for d in docs:
            if d and d["kind"] in ("Deployment", "StatefulSet"):
                self.assertEqual(d["spec"]["replicas"], 1)
                for c in d["spec"]["template"]["spec"]["containers"]:
                    self.assertIn("resources", c, d["metadata"]["name"])
                    self.assertIn("cpu", c["resources"]["requests"])
                    self.assertIn("memory", c["resources"]["requests"])

    def test_otel_env_is_opt_in_and_names_each_service(self):
        off = self.render(["minimal"])
        self.assertEqual(off.returncode, 0, off.stderr)
        self.assertNotIn("HNB_OTEL_ENABLED", off.stdout)

        on = self.render(["minimal"], [
            "--set", "global.observability.enabled=true",
            "--set", "global.observability.endpoint=otel-collector:4317",
        ])
        self.assertEqual(on.returncode, 0, on.stderr)
        deployments = {d["metadata"]["name"]: d for d in yaml.safe_load_all(on.stdout)
                       if d and d["kind"] == "Deployment"}
        # The default profile covers the BFF, platform-api, worker and the
        # providers that share providerruntime. Optional packs add more.
        for name in ("apiserver", "platform-api", "operation-worker", "alert-manager",
                     "app-market", "hnb-core-provider", "plugin-worker"):
            self.assertIn(name, deployments)
            env = {e["name"]: e for e in deployments[name]["spec"]["template"]["spec"]["containers"][0]["env"]}
            self.assertEqual(env["HNB_OTEL_ENABLED"]["value"], "true", name)
            self.assertEqual(env["OTEL_SERVICE_NAME"]["value"], name)
            self.assertEqual(env["OTEL_EXPORTER_OTLP_ENDPOINT"]["value"], "otel-collector:4317")

    def test_karmada_provider_requires_kubeconfig_and_wires_nats_tls(self):
        chart = CHART / "charts" / "karmada-provider"
        base = ["helm", "template", "kp", str(chart),
                "--set", "image.digest=sha256:" + "a" * 64,
                "--set", "global.imageRegistry=",
                "--set", "global.nats.url=nats://nats:4222"]
        rendered = subprocess.run(base + [
            "--set", "karmada.kubeconfigSecret=hnb-karmada-kubeconfig",
            "--set", "nats.existingAccountSecret=hnb-platform-nats",
            "--set", "nats.existingClientTLSSecret=hnb-nats-tls",
            "--set", "nats.streamReplicas=3",
            "--set", "db.existingSecret=hnb-pg-platform",
        ], capture_output=True, text=True, timeout=120)
        self.assertEqual(rendered.returncode, 0, rendered.stderr)
        deployment = next(d for d in yaml.safe_load_all(rendered.stdout)
                          if d and d["kind"] == "Deployment")
        env = {e["name"]: e for e in deployment["spec"]["template"]["spec"]["containers"][0]["env"]}
        for name in ("NATS_CA_FILE", "NATS_CERT_FILE", "NATS_KEY_FILE", "KARMADA_KUBECONFIG", "NATS_STREAM_REPLICAS"):
            self.assertIn(name, env)
        self.assertEqual(env["NATS_STREAM_REPLICAS"]["value"], "3")
        volumes = {v["name"]: v for v in deployment["spec"]["template"]["spec"]["volumes"]}
        self.assertEqual(volumes["nats-client-tls"]["secret"]["secretName"], "hnb-nats-tls")
        self.assertEqual(volumes["karmada-kubeconfig"]["secret"]["secretName"], "hnb-karmada-kubeconfig")

        missing = subprocess.run(base + ["--set", "nats.existingAccountSecret=hnb-platform-nats"],
                                 capture_output=True, text=True, timeout=120)
        self.assertNotEqual(missing.returncode, 0)
        self.assertIn("karmada.kubeconfigSecret is required", missing.stderr)

    def test_kubernetes_provider_routes_extra_target_kubeconfigs(self):
        chart = CHART / "charts" / "kubernetes-provider"
        base = ["helm", "template", "kp", str(chart),
                "--set", "image.digest=sha256:" + "a" * 64,
                "--set", "global.imageRegistry=",
                "--set", "identity.issuer=https://hnb.example.internal",
                "--set", "identity.existingManifestSecret=hnb-identity-keys",
                "--set", "allowedNamespaces={hnb-app}"]
        rendered = subprocess.run(base, capture_output=True, text=True, timeout=120)
        self.assertEqual(rendered.returncode, 0, rendered.stderr)
        deployment = next(d for d in yaml.safe_load_all(rendered.stdout)
                          if d and d["kind"] == "Deployment")
        env = {e["name"]: e for e in deployment["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertNotIn("TARGET_KUBECONFIG_DIR", env)
        self.assertNotIn("DEFAULT_TARGET_ID", env)

        rendered = subprocess.run(base + [
            "--set", "hostNetwork=true",
            "--set", "defaultTargetId=8b779d1f-8716-5fc8-9950-766ae626e70f",
            "--set", "targetKubeconfigs[0].name=edge",
            "--set", "targetKubeconfigs[0].targetId=47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc",
            "--set", "targetKubeconfigs[0].tenantId=tenant-b",
            "--set", "tenantIsolation=true",
            "--set", "targetKubeconfigs[0].secretName=hnb-edge-target-kubeconfig",
        ], capture_output=True, text=True, timeout=120)
        self.assertEqual(rendered.returncode, 0, rendered.stderr)
        deployment = next(d for d in yaml.safe_load_all(rendered.stdout)
                          if d and d["kind"] == "Deployment")
        pod = deployment["spec"]["template"]["spec"]
        self.assertTrue(pod["hostNetwork"])
        self.assertEqual(pod["dnsPolicy"], "ClusterFirstWithHostNet")
        env = {e["name"]: e for e in pod["containers"][0]["env"]}
        self.assertEqual(env["TARGET_KUBECONFIG_DIR"]["value"], "/var/run/hnb-targets")
        self.assertEqual(env["DEFAULT_TARGET_ID"]["value"], "8b779d1f-8716-5fc8-9950-766ae626e70f")
        self.assertEqual(env["DEFAULT_TENANT_ID"]["value"], "default")
        self.assertEqual(env["TARGET_TENANT_ISOLATION"]["value"], "true")
        volumes = {v["name"]: v for v in pod["volumes"]}
        self.assertEqual(volumes["target-edge"]["secret"]["secretName"], "hnb-edge-target-kubeconfig")
        mounts = {m["name"]: m for m in pod["containers"][0]["volumeMounts"]}
        self.assertEqual(mounts["target-edge"]["mountPath"],
                         "/var/run/hnb-targets/47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc/tenants/tenant-b")

    def test_chart_rejects_missing_required_and_optional_packs(self):
        for override, reason in (("edge-provider.enabled=true", "MINIMAL_OPTIONAL_PACK_ENABLED"),
                                 ("alert-manager.enabled=false", "MINIMAL_REQUIRED_COMPONENT_MISSING")):
            result = self.render(["minimal"], ["--set", override])
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(reason, result.stderr)

    def test_ha_profiles_render_in_cluster_backings(self):
        for overlays in (["minimal", "lite-ha"], ["minimal", "lite-ha", "standard-ha"],
                         ["minimal", "lite-ha", "standard-ha", "enterprise"]):
            with self.subTest(overlays=overlays):
                result = self.render(overlays)
                self.assertEqual(result.returncode, 0, result.stderr)
                docs = list(yaml.safe_load_all(result.stdout))
                cluster = next(d for d in docs if d and d.get("kind") == "Cluster"
                               and d["metadata"]["name"] == "postgresql")
                self.assertGreaterEqual(cluster["spec"]["instances"], 3)
                self.assertIn("@sha256:", cluster["spec"]["imageName"])
                nats = next(d for d in docs if d and d.get("kind") == "StatefulSet"
                            and d["metadata"]["name"] == "nats")
                self.assertGreaterEqual(nats["spec"]["replicas"], 3)
                self.assertEqual(nats["spec"]["serviceName"], "nats-headless")
                self.assertFalse(any(d and d.get("kind") == "StatefulSet"
                                     and d["metadata"]["name"] == "postgresql" for d in docs))

    def test_in_cluster_ha_requires_three_control_domains(self):
        result = self.render(["minimal", "lite-ha"], ["--set", "global.controlPlaneDomains=1"])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("HA_CONTROL_NODES_INSUFFICIENT", result.stderr)

    def test_ha_external_backing_disables_bundled_data_plane(self):
        result = self.render(["minimal", "lite-ha"], [
            "--set", "global.backings=external",
            "--set", "postgresql.enabled=false",
            "--set", "nats.enabled=false",
        ])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = list(yaml.safe_load_all(result.stdout))
        self.assertFalse(any(d and d.get("kind") == "Cluster" for d in docs))
        mismatched = self.render(["minimal", "lite-ha"], ["--set", "global.backings=external"])
        self.assertNotEqual(mismatched.returncode, 0)
        self.assertIn("EXTERNAL_BACKING_MISCONFIGURED", mismatched.stderr)

    def test_management_fleet_requires_external_backings(self):
        fleet = self.render(["minimal", "management-fleet"])
        self.assertEqual(fleet.returncode, 0, fleet.stderr)
        docs = list(yaml.safe_load_all(fleet.stdout))
        self.assertFalse(any(d and d.get("kind") == "Cluster" for d in docs))
        self.assertFalse(any(d and d.get("kind") == "StatefulSet"
                             and d["metadata"]["name"] == "postgresql" for d in docs))
        self.assertFalse(any(d and d.get("kind") == "StatefulSet"
                             and d["metadata"]["name"] == "nats" for d in docs))
        deployments = {d["metadata"]["name"]: d for d in docs
                       if d and d.get("kind") == "Deployment"}
        for name in ("apiserver", "operation-worker", "platform-api"):
            self.assertEqual(deployments[name]["spec"]["replicas"], 3, name)

        bundled = self.render(["minimal", "management-fleet"], [
            "--set", "global.backings=in-cluster-ha",
            "--set", "global.controlPlaneDomains=3",
            "--set", "postgresql.enabled=true",
            "--set", "nats.enabled=true",
        ])
        self.assertNotEqual(bundled.returncode, 0)
        self.assertIn("MANAGEMENT_FLEET_REQUIRES_EXTERNAL_BACKING", bundled.stderr)

    def test_management_fleet_installs_no_target_side_components(self):
        fleet = self.render(["minimal", "management-fleet"])
        self.assertEqual(fleet.returncode, 0, fleet.stderr)
        docs = [d for d in yaml.safe_load_all(fleet.stdout) if d]
        workload_kinds = ("Deployment", "StatefulSet", "DaemonSet")
        workloads = {d["metadata"]["name"] for d in docs if d["kind"] in workload_kinds}
        for name in ("cluster-agent", "hnb-core-provider"):
            self.assertNotIn(name, workloads, "fleet must not host " + name)
        self.assertFalse([d["metadata"]["name"] for d in docs if d["kind"] == "DaemonSet"],
                         "fleet must not install node-level DaemonSets")
        # The fleet still manages imported RuntimeTargets through the providers.
        for name in ("kubernetes-provider", "runtime-target-lifecycle-provider"):
            self.assertIn(name, workloads)

        for component in ("cluster-agent", "hnb-core-provider"):
            with self.subTest(component=component):
                overridden = self.render(["minimal", "management-fleet"],
                                         ["--set", component + ".enabled=true"])
                self.assertNotEqual(overridden.returncode, 0)
                self.assertIn("MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT", overridden.stderr)

    def test_nano_profile_hides_and_rejects_unsupported_capabilities(self):
        nano = self.render(["nano"])
        self.assertEqual(nano.returncode, 0, nano.stderr)
        docs = [d for d in yaml.safe_load_all(nano.stdout) if d]
        workloads = {d["metadata"]["name"]: d for d in docs
                     if d["kind"] in ("Deployment", "StatefulSet", "DaemonSet")}
        for name in ("apiserver", "cluster-agent", "kubernetes-provider",
                     "operation-worker", "platform-api", "rbac-syncer",
                     "runtime-target-lifecycle-provider", "tunnel-server"):
            self.assertIn(name, workloads, name)
            self.assertEqual(workloads[name]["kind"], "Deployment", name)
            self.assertEqual(workloads[name]["spec"]["replicas"], 1, name)
        # Unsupported capabilities are hidden, not rendered and then ignored.
        for name in ("portal", "app-market", "extension-controller", "plugin-worker",
                     "cluster-router", "alert-manager", "network-registry",
                     "hnb-core-provider", "karmada-provider", "edge-provider",
                     "gslb-controller", "backup-worker"):
            self.assertNotIn(name, workloads, name)
        self.assertIn("postgresql", workloads)
        self.assertIn("nats", workloads)
        self.assertFalse([d["metadata"]["name"] for d in docs if d["kind"] == "DaemonSet"])

        # The boundary is enforced, so an explicit enable fails instead of
        # quietly widening the edge scope.
        for component in ("portal", "hnb-core-provider", "karmada-provider"):
            with self.subTest(component=component):
                rejected = self.render(["nano"], ["--set", component + ".enabled=true"])
                self.assertNotEqual(rejected.returncode, 0)
                self.assertIn("NANO_UNSUPPORTED_COMPONENT", rejected.stderr)
        scaled = self.render(["nano"], ["--set", "apiserver.replicaCount=2"])
        self.assertNotEqual(scaled.returncode, 0)
        self.assertIn("NANO_SINGLE_REPLICA_ONLY", scaled.stderr)
        ha = self.render(["nano"], [
            "--set", "global.backings=in-cluster-ha",
            "--set", "global.controlPlaneDomains=3",
            "--set", "postgresql.enabled=true",
            "--set", "nats.enabled=true",
        ])
        self.assertNotEqual(ha.returncode, 0)
        self.assertIn("NANO_REQUIRES_BUNDLED_SINGLE_NODE", ha.stderr)

    def test_startup_loads_only_core_and_adds_capabilities_on_demand(self):
        core = {"apiserver", "platform-api", "operation-worker", "extension-controller",
                "app-market", "cluster-router", "tunnel-server", "portal", "postgresql", "nats"}
        capabilities = {
            "capability-runtime": {"runtime-target-lifecycle-provider", "kubernetes-provider"},
            "capability-network": {"network-registry", "hnb-core-provider"},
            "capability-agent": {"cluster-agent", "rbac-syncer"},
            "capability-alerts": {"alert-manager"},
            "capability-plugins": {"plugin-worker"},
        }
        for overlays, expected in [(["startup"], core)] + [
                (["startup", pack], core | components) for pack, components in capabilities.items()]:
            with self.subTest(overlays=overlays):
                result = self.render(overlays)
                self.assertEqual(result.returncode, 0, result.stderr)
                docs = list(yaml.safe_load_all(result.stdout))
                workloads = {d["metadata"]["name"] for d in docs if d and d["kind"] in ("Deployment", "StatefulSet")}
                self.assertEqual(workloads, expected)
        full = self.render(["startup", *capabilities, "minimal"])
        self.assertEqual(full.returncode, 0, full.stderr)

    def test_startup_rejects_broken_core_and_network_dependencies(self):
        for override, reason in (("platform-api.enabled=false", "STARTUP_REQUIRED_COMPONENT_MISSING"),
                                 ("network-provider.enabled=true", "COMPONENT_DEPENDENCY_MISSING"),
                                 ("global.deploymentProfile=Minimal", "STARTUP_NOT_CERTIFIED_PROFILE"),
                                 ("global.deploymentStage=unknown", "UNKNOWN_DEPLOYMENT_STAGE")):
            result = self.render(["startup"], ["--set", override])
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(reason, result.stderr)

    def test_operator_resource_override_reaches_rendered_container(self):
        result = self.render(["startup"], ["--set", "apiserver.resources.requests.cpu=175m"])
        self.assertEqual(result.returncode, 0, result.stderr)
        deployment = next(d for d in yaml.safe_load_all(result.stdout)
                          if d and d["kind"] == "Deployment" and d["metadata"]["name"] == "apiserver")
        self.assertEqual(deployment["spec"]["template"]["spec"]["containers"][0]["resources"]["requests"]["cpu"], "175m")

    def test_startup_preserves_bff_service_boundary(self):
        result = self.render(["startup"])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = list(yaml.safe_load_all(result.stdout))
        for name in ("apiserver", "platform-api", "app-market"):
            service = next(d for d in docs if d and d["kind"] == "Service" and d["metadata"]["name"] == name)
            deployment = next(d for d in docs if d and d["kind"] == "Deployment" and d["metadata"]["name"] == name)
            self.assertEqual(service["spec"]["type"], "ClusterIP")
            for key, value in service["spec"]["selector"].items():
                self.assertEqual(deployment["spec"]["template"]["metadata"]["labels"][key], value)
            self.assertIn(service["spec"]["ports"][0]["targetPort"],
                          {p["name"] for p in deployment["spec"]["template"]["spec"]["containers"][0]["ports"]})
        bff = next(d for d in docs if d and d["kind"] == "Deployment" and d["metadata"]["name"] == "apiserver")
        env = {e["name"]: e for e in bff["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertEqual(env["PLATFORM_API_URL"]["value"], "http://platform-api:8080")
        self.assertEqual(env["APP_MARKET_URL"]["value"], "http://app-market:8080")
        self.assertEqual(env["REQUIRE_PLATFORM_API"]["value"], "true")

    def test_startup_capacity_on_two_core_four_gib_node(self):
        result = self.render(["startup"])
        self.assertEqual(result.returncode, 0, result.stderr)
        with tempfile.TemporaryDirectory() as tmp:
            manifest, nodes = Path(tmp) / "render.yaml", Path(tmp) / "nodes.yaml"
            manifest.write_text(result.stdout)
            nodes.write_text(yaml.safe_dump([{"name": "cp-1", "cpuMilli": 2000, "memoryMi": 4096, "diskGi": 40}]))
            command = ["go", "run", ".", "capacity", "--manifest", str(manifest), "--nodes", str(nodes),
                       "--scope", "startup", "--cache-source", "external", "--backup-source", "external"]
            run = subprocess.run(command, cwd=CHART.parents[2] / "cmd" / "hnbctl",
                                 capture_output=True, text=True, timeout=120)
            self.assertEqual(run.returncode, 0, run.stderr + run.stdout)
            report = json.loads(run.stdout)
            self.assertTrue(report["fitsDeclaredCapacity"])
            self.assertFalse(report["installAuthorized"])
            self.assertEqual(len(report["workloads"]), 10)
            self.assertEqual(report["requests"]["cpuMilli"], 1080)
            self.assertEqual(report["requests"]["memoryMi"], 1800)
            self.assertEqual(report["requests"]["diskGi"], 15)
            self.assertLessEqual(report["required"]["cpuMilli"], 2000)
            self.assertLessEqual(report["required"]["memoryMi"], 4096)
            self.assertLessEqual(report["required"]["diskGi"], 40)
            local = subprocess.run(command[:-4], cwd=CHART.parents[2] / "cmd" / "hnbctl",
                                   capture_output=True, text=True, timeout=120)
            self.assertNotEqual(local.returncode, 0)
            self.assertIn("DECLARED_CAPACITY_INSUFFICIENT", json.loads(local.stdout)["reasons"])

    def test_small_disk_startup_budget_requires_explicit_reserve_and_placement(self):
        result = self.render(["startup", "startup-small-disk"])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = list(yaml.safe_load_all(result.stdout))
        pvcs = {d["metadata"]["name"]: d["spec"]["resources"]["requests"]["storage"]
                for d in docs if d and d["kind"] == "PersistentVolumeClaim"}
        self.assertEqual(sorted(pvcs.values()), ["1Gi", "2Gi"])
        self.assertEqual(sum(d is not None and d["kind"] in ("Deployment", "StatefulSet") for d in docs), 10)
        with tempfile.TemporaryDirectory() as tmp:
            manifest, nodes = Path(tmp) / "render.yaml", Path(tmp) / "nodes.yaml"
            manifest.write_text(result.stdout)
            node = {"name": "cp-1", "cpuMilli": 2000, "memoryMi": 3913, "diskGi": 10, "reserveDiskGi": 6}
            nodes.write_text(yaml.safe_dump([node]))
            command = ["go", "run", ".", "capacity", "--manifest", str(manifest), "--nodes", str(nodes),
                       "--scope", "startup", "--cache-source", "external", "--backup-source", "external"]
            cwd = CHART.parents[2] / "cmd" / "hnbctl"
            run = subprocess.run(command, cwd=cwd, capture_output=True, text=True, timeout=120)
            self.assertEqual(run.returncode, 0, run.stderr + run.stdout)
            report = json.loads(run.stdout)
            self.assertEqual(report["requests"], {"cpuMilli": 1080, "memoryMi": 1800, "diskGi": 3})
            self.assertEqual(report["required"]["diskGi"], 10)
            self.assertEqual(report["systemReserve"]["diskGi"], 6)
            self.assertFalse(report["installAuthorized"])
            # Local cache/backup remain budgeted; small PVCs do not erase them.
            local = subprocess.run(command[:-4], cwd=cwd, capture_output=True, text=True, timeout=120)
            self.assertNotEqual(local.returncode, 0)
            self.assertEqual(json.loads(local.stdout)["required"]["diskGi"], 35)
            # Keeping the default 10Gi system reserve must still reject a 10Gi host.
            node.pop("reserveDiskGi")
            nodes.write_text(yaml.safe_dump([node]))
            blocked = subprocess.run(command, cwd=cwd, capture_output=True, text=True, timeout=120)
            self.assertNotEqual(blocked.returncode, 0)
            self.assertEqual(json.loads(blocked.stdout)["required"]["diskGi"], 14)
            self.assertIn("DECLARED_CAPACITY_INSUFFICIENT", json.loads(blocked.stdout)["reasons"])

    def test_rendered_resources_feed_capacity_cli(self):
        result = self.render(["minimal"])
        self.assertEqual(result.returncode, 0, result.stderr)
        root = CHART.parents[2]
        with tempfile.TemporaryDirectory() as tmp:
            manifest = Path(tmp) / "render.yaml"
            manifest.write_text(result.stdout)
            nodes = Path(tmp) / "nodes.yaml"
            nodes.write_text(yaml.safe_dump([{"name": "cp-1", "controlPlane": True, "failureDomain": "zone-a",
                                             "cpuMilli": 16000, "memoryMi": 32768, "diskGi": 200}]))
            run = subprocess.run(["go", "run", ".", "capacity", "--manifest", str(manifest), "--nodes", str(nodes)],
                                 cwd=root / "cmd" / "hnbctl", capture_output=True, text=True, timeout=120)
            self.assertEqual(run.returncode, 0, run.stderr)
            report = json.loads(run.stdout)
            self.assertFalse(report["installAuthorized"])
            self.assertTrue(report["fitsDeclaredCapacity"])
            self.assertEqual(report["requests"]["diskGi"], 3)
            self.assertEqual(report["requests"]["cpuMilli"], 1230)
            self.assertEqual(report["requests"]["memoryMi"], 1992)
            nodes.write_text(yaml.safe_dump([{"name": "cp-1", "cpuMilli": 2000, "memoryMi": 4096, "diskGi": 40}]))
            blocked = subprocess.run(["go", "run", ".", "capacity", "--manifest", str(manifest), "--nodes", str(nodes)],
                                     cwd=root / "cmd" / "hnbctl", capture_output=True, text=True, timeout=120)
            self.assertNotEqual(blocked.returncode, 0)
            self.assertIn("DECLARED_CAPACITY_INSUFFICIENT", json.loads(blocked.stdout)["reasons"])

    def test_full_minimal_small_install_preserves_workloads_and_burst_limits(self):
        result = self.render(["minimal"])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = [d for d in yaml.safe_load_all(result.stdout) if d]
        workloads = [d for d in docs if d["kind"] in ("Deployment", "StatefulSet")]
        self.assertEqual(len(workloads), 18)
        for workload in workloads:
            name = workload["metadata"]["name"]
            defaults = yaml.safe_load((CHART / "charts" / name / "values.yaml").read_text())
            for container in workload["spec"]["template"]["spec"]["containers"][:1]:
                self.assertEqual(container["resources"]["limits"], defaults["resources"]["limits"], name)
        with tempfile.TemporaryDirectory() as tmp:
            manifest, nodes = Path(tmp) / "render.yaml", Path(tmp) / "nodes.yaml"
            manifest.write_text(result.stdout)
            nodes.write_text(yaml.safe_dump([{"name": "cp-1", "cpuMilli": 2000,
                                              "memoryMi": 3913, "diskGi": 15}]))
            command = ["go", "run", ".", "capacity", "--manifest", str(manifest), "--nodes", str(nodes),
                       "--scope", "startup", "--cache-source", "external", "--backup-source", "external"]
            cwd = CHART.parents[2] / "cmd" / "hnbctl"
            run = subprocess.run(command, cwd=cwd, capture_output=True, text=True, timeout=120)
            self.assertEqual(run.returncode, 0, run.stderr + run.stdout)
            report = json.loads(run.stdout)
            self.assertEqual(report["required"], {"cpuMilli": 1853, "memoryMi": 3216, "diskGi": 14})
            self.assertFalse(report["installAuthorized"])
            local = subprocess.run(command[:-4], cwd=cwd, capture_output=True, text=True, timeout=120)
            self.assertNotEqual(local.returncode, 0)
            self.assertIn("DECLARED_CAPACITY_INSUFFICIENT", json.loads(local.stdout)["reasons"])

    def test_in_cluster_ha_installs_operator_wrapper(self):
        def operator(docs):
            return any(d and d.get("kind") == "Deployment"
                       and d["metadata"]["name"] == "cnpg-controller-manager" for d in docs)
        ha = self.render(["minimal", "lite-ha"])
        docs = list(yaml.safe_load_all(ha.stdout))
        self.assertTrue(operator(docs), "HA must install the operator wrapper")
        self.assertTrue(any(d and d.get("kind") == "ServiceAccount"
                            and d["metadata"]["name"] == "cnpg-manager" for d in docs))
        self.assertTrue(any(d and d.get("kind") == "Cluster" for d in docs))
        bundled = self.render(["minimal"])
        self.assertFalse(operator(list(yaml.safe_load_all(bundled.stdout))),
                         "bundled must not ship an operator")

    def test_preinstalled_operator_path_skips_wrapper(self):
        result = self.render(["minimal", "lite-ha"], ["--set", "cloudnative-pg.enabled=false"])
        self.assertEqual(result.returncode, 0, result.stderr)
        docs = list(yaml.safe_load_all(result.stdout))
        self.assertFalse(any(d and d.get("kind") == "ServiceAccount"
                             and d["metadata"]["name"] == "cnpg-manager" for d in docs),
                         "pre-installed operator path must not render the wrapper")
        self.assertTrue(any(d and d.get("kind") == "Cluster" for d in docs),
                        "the Cluster CR is still rendered with a pre-installed operator")


    def test_ha_profiles_emit_pdbs_for_replicated_components(self):
        ha = self.render(["minimal", "lite-ha"])
        self.assertEqual(ha.returncode, 0, ha.stderr)
        docs = list(yaml.safe_load_all(ha.stdout))
        pdbs = {d["metadata"]["name"]: d for d in docs if d and d["kind"] == "PodDisruptionBudget"}
        for name in ("apiserver", "platform-api", "operation-worker", "tunnel-server", "cluster-router", "portal", "alert-manager", "hnb-core-provider", "app-market"):
            self.assertIn(name, pdbs)
            self.assertEqual(pdbs[name]["spec"]["maxUnavailable"], 1)
            self.assertEqual(pdbs[name]["spec"]["selector"]["matchLabels"]["app.kubernetes.io/name"], name)
        minimal = self.render(["minimal"])
        self.assertEqual(minimal.returncode, 0, minimal.stderr)
        self.assertFalse(any(d and d["kind"] == "PodDisruptionBudget" for d in yaml.safe_load_all(minimal.stdout)))

    def test_ha_pdb_quorum_and_drain_math(self):
        ha = self.render(["minimal", "lite-ha"])
        self.assertEqual(ha.returncode, 0, ha.stderr)
        docs = list(yaml.safe_load_all(ha.stdout))
        deployments = {d["metadata"]["name"]: d for d in docs if d and d["kind"] == "Deployment"}
        pdbs = {d["metadata"]["name"]: d for d in docs if d and d["kind"] == "PodDisruptionBudget"}
        for name, pdb in pdbs.items():
            deployment = deployments[name]
            replicas = deployment["spec"]["replicas"]
            self.assertEqual(pdb["spec"]["maxUnavailable"], 1, name)
            self.assertGreaterEqual(replicas - pdb["spec"]["maxUnavailable"], 2, f"{name} drain would remove quorum")
        self.assertNotIn("cluster-agent", pdbs)
        self.assertNotIn("kubernetes-provider", pdbs)


if __name__ == "__main__":
    unittest.main()
