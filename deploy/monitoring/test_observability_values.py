"""Static gates for the HNB observability stack values.

These tests validate the committed values files only. They do not pull upstream
charts, render them, or install anything into a cluster.
"""
import copy
import re
import unittest
from pathlib import Path

import yaml


HERE = Path(__file__).resolve().parent


def load(name):
    return yaml.safe_load((HERE / name).read_text(encoding="utf-8"))


def load_all(name):
    return [doc for doc in yaml.safe_load_all((HERE / name).read_text(encoding="utf-8")) if doc]


def get(obj, path, default=None):
    cur = obj
    for part in path.split("."):
        if not isinstance(cur, dict) or part not in cur:
            return default
        cur = cur[part]
    return cur


def storage_request_gib(spec):
    text = get(spec, "spec.resources.requests.storage", "")
    match = re.fullmatch(r"(\d+)Gi", str(text))
    return int(match.group(1)) if match else 0


def env_placeholder(value):
    return isinstance(value, str) and re.fullmatch(r"\$\{[A-Z][A-Z0-9_]*\}", value) is not None


def validation_errors(kps, loki, tempo, collector):
    errors = []

    def require(condition, message):
        if not condition:
            errors.append(message)

    # kube-prometheus-stack
    require(get(kps, "prometheus.prometheusSpec.replicas", 0) >= 2, "prometheus replicas < 2")
    require(get(kps, "prometheus.prometheusSpec.retention") == "15d", "prometheus retention drifted")
    require(re.fullmatch(r"\d+GiB", str(get(kps, "prometheus.prometheusSpec.retentionSize", ""))) is not None,
            "prometheus retentionSize must use GiB")
    require(get(kps, "prometheus.prometheusSpec.podAntiAffinity") == "hard", "prometheus anti-affinity softened")
    require(storage_request_gib(get(kps, "prometheus.prometheusSpec.storageSpec.volumeClaimTemplate")) >= 100,
            "prometheus PVC too small")
    am = get(kps, "alertmanager.alertmanagerSpec") or {}
    require(get(kps, "alertmanager.podDisruptionBudget.enabled") is True, "alertmanager PDB disabled")
    require(get(kps, "alertmanager.podDisruptionBudget.minAvailable", 0) >= 2, "alertmanager PDB minAvailable < 2")
    require(am.get("replicas") == 3, "alertmanager replicas != 3")
    require(am.get("retention") == "120h", "alertmanager retention drifted")
    require(am.get("podAntiAffinity") == "hard", "alertmanager anti-affinity softened")
    require("hnb-alertmanager-webhook" in (am.get("secrets") or []), "alertmanager webhook Secret not mounted")
    require("storage" in am and "volumeClaimTemplate" in am["storage"], "alertmanager must use alertmanagerSpec.storage")
    require("storageSpec" not in am, "alertmanagerSpec.storageSpec is not a chart 95 key")
    webhook = get(kps, "alertmanager.config.receivers", [{}])[0].get("webhook_configs", [{}])[0]
    require("credentials_file" in (get(webhook, "http_config.authorization") or {}), "webhook token is not file-backed")
    require("credentials" not in (get(webhook, "http_config.authorization") or {}), "inline webhook credential")

    grafana = kps.get("grafana") or {}
    require(grafana.get("replicas", 0) >= 2, "grafana replicas < 2")
    require(get(grafana, "persistence.enabled") is True, "grafana persistence disabled")
    require(bool(get(grafana, "admin.existingSecret")), "grafana admin Secret missing")
    require(get(grafana, "datasources.uid") == "hnb-prometheus", "prometheus datasource uid drifted")
    extra = {d.get("uid"): d for d in (grafana.get("additionalDataSources") or [])}
    require(set(extra) >= {"hnb-loki", "hnb-tempo"}, "Loki/Tempo datasources missing")
    require(get(extra.get("hnb-tempo", {}), "jsonData.tracesToLogsV2.datasourceUid") == "hnb-loki",
            "Tempo trace-to-log link missing")
    require(get(extra.get("hnb-tempo", {}), "jsonData.tracesToMetrics.datasourceUid") == "hnb-prometheus",
            "Tempo trace-to-metrics link missing")

    # Loki
    require(loki.get("deploymentMode") == "SimpleScalable", "Loki deployment mode drifted")
    require(get(loki, "loki.commonConfig.replication_factor") == 3, "Loki replication factor != 3")
    require(get(loki, "loki.limits_config.retention_period") == "720h", "Loki retention drifted")
    buckets = get(loki, "loki.storage.bucketNames") or {}
    require(len(buckets) >= 2 and all(str(v).startswith("REPLACE_") for v in buckets.values()),
            "Loki buckets must stay as explicit placeholders")
    s3 = get(loki, "loki.storage.s3") or {}
    require(env_placeholder(s3.get("accessKeyId")) and env_placeholder(s3.get("secretAccessKey")),
            "Loki S3 credentials must come from environment placeholders")
    require(bool(get(loki, "defaults.extraEnvFrom", [])), "Loki S3 Secret injection missing")
    for component in ("gateway", "write", "read", "backend"):
        require(get(loki, component + ".replicas", 0) >= 3, "Loki %s replicas < 3" % component)
        require(get(loki, component + ".podDisruptionBudget.enabled") is True,
                "Loki %s PDB disabled" % component)
        require(get(loki, component + ".podDisruptionBudget.minAvailable", 0) >= 2,
                "Loki %s PDB minAvailable < 2" % component)

    # Tempo
    require(tempo.get("replicas", 0) >= 3, "Tempo replicas < 3")
    retention = str(get(tempo, "tempo.retention", ""))
    retention_hours = int(retention[:-1]) if retention.endswith("h") and retention[:-1].isdigit() else 0
    require(retention_hours >= 72, "Tempo retention shorter than 72h")
    anti = get(tempo, "affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution") or []
    require(bool(anti), "Tempo hard anti-affinity missing")
    require(get(tempo, "tempo.storage.trace.backend") == "s3", "Tempo backend is not S3")
    trace_s3 = get(tempo, "tempo.storage.trace.s3") or {}
    require(str(trace_s3.get("bucket", "")).startswith("REPLACE_"), "Tempo bucket must stay a placeholder")
    require(env_placeholder(trace_s3.get("access_key")) and env_placeholder(trace_s3.get("secret_key")),
            "Tempo S3 credentials must come from environment placeholders")
    require(bool(get(tempo, "tempo.extraEnvFrom", [])), "Tempo S3 Secret injection missing")
    require(get(tempo, "tempo.receivers.otlp.protocols.grpc.endpoint", "").endswith(":4317"),
            "Tempo OTLP gRPC receiver missing")
    require(str(tempo.get("fullnameOverride", "")) == "hnb-tempo", "Tempo service DNS name drifted")

    # Collector
    require(collector.get("mode") == "deployment", "Collector mode drifted")
    require(collector.get("replicaCount", 0) >= 3, "Collector replicas < 3")
    require(get(collector, "podDisruptionBudget.enabled") is True, "Collector PDB disabled")
    require(get(collector, "podDisruptionBudget.minAvailable", 0) >= 2, "Collector PDB minAvailable < 2")
    require(str(collector.get("fullnameOverride", "")) == "hnb-otel-collector", "Collector service DNS name drifted")
    cfg = get(collector, "config") or {}
    require("health_check" in (cfg.get("extensions") or {}), "Collector health_check extension removed")
    require("health_check" in (get(cfg, "service.extensions") or []), "Collector health_check not enabled")
    traces = get(cfg, "service.pipelines.traces") or {}
    require(get(traces, "receivers") == ["otlp"], "Collector traces pipeline receivers drifted")
    require("memory_limiter" in (traces.get("processors") or []) and "batch" in (traces.get("processors") or []),
            "Collector traces pipeline lacks guardrails")
    require("otlp/tempo" in (traces.get("exporters") or []), "Collector does not export to Tempo")
    require("debug" not in (cfg.get("exporters") or {}), "debug exporter left enabled")
    require(get(cfg, "exporters.otlp/tempo.endpoint") == "hnb-tempo:4317", "Collector Tempo endpoint drifted")
    require(get(collector, "ports.otlp.hostPort") is None and get(collector, "ports.otlp-http.hostPort") is None,
            "Collector still binds host ports")
    require(get(collector, "podMonitor.enabled") is True, "Collector self-metrics not scraped")
    require(get(collector, "podMonitor.extraLabels.release") == "hnb-observability",
            "Collector PodMonitor not selected by Prometheus")

    return errors


class ObservabilityValuesTests(unittest.TestCase):
    def setUp(self):
        self.kps = load("kube-prometheus-stack-values.yaml")
        self.loki = load("loki-values.yaml")
        self.tempo = load("tempo-values.yaml")
        self.collector = load("otel-collector-values.yaml")

    def assert_valid(self):
        errors = validation_errors(self.kps, self.loki, self.tempo, self.collector)
        self.assertEqual(errors, [], "\n".join(errors))

    def test_committed_values_pass(self):
        self.assert_valid()

    def test_declared_chart_versions_are_visible(self):
        expectations = {
            "kube-prometheus-stack-values.yaml": "kube-prometheus-stack 95.0.0",
            "loki-values.yaml": "grafana-community/loki 22.0.1",
            "tempo-values.yaml": "grafana-community/tempo 3.2.2",
            "otel-collector-values.yaml": "opentelemetry-collector 0.184.3",
        }
        for filename, token in expectations.items():
            self.assertIn(token, (HERE / filename).read_text(encoding="utf-8"), filename)

    def test_prometheus_selectors_agree(self):
        monitors = load_all("hnb-servicemonitors.yaml")
        for service_monitor in monitors:
            self.assertEqual(get(service_monitor, "metadata.labels.release"),
                             get(self.collector, "podMonitor.extraLabels.release"))
            self.assertEqual(get(service_monitor, "spec.endpoints", [{}])[0].get("path"), "/metrics")
        names = {get(m, "metadata.name") for m in monitors}
        # Conformance renewal metrics are exported by platform-api; without its
        # scrape target the expired/drift alerts would be dead rules.
        self.assertIn("hnb-alert-manager", names)
        self.assertIn("hnb-platform-api", names)

    def test_conformance_alerts_have_reason_codes_and_runbooks(self):
        alerts = load("hnb-alerts.yaml")["groups"][0]["rules"]
        by_name = {a["alert"]: a for a in alerts}
        expectations = {
            "HNBConformanceExpired": ("expired", "warning"),
            "HNBConformanceRenewalDue": ("renewal_due", "info"),
            "HNBConformanceIdentityDrift": ("drift", "critical"),
        }
        for name, (state, severity) in expectations.items():
            rule = by_name.get(name)
            self.assertIsNotNone(rule, name)
            self.assertIn(f'state="{state}"', rule["expr"])
            self.assertIn("hnb_conformance_state", rule["expr"])
            self.assertEqual(rule["labels"]["severity"], severity)
            self.assertTrue(rule["annotations"]["runbook_url"].startswith("/runbooks/"))

    def test_negative_control_loki_single_replica_is_rejected(self):
        loki = copy.deepcopy(self.loki)
        loki["write"]["replicas"] = 1
        errors = validation_errors(self.kps, loki, self.tempo, self.collector)
        self.assertIn("Loki write replicas < 3", errors)

    def test_negative_control_inline_credentials_are_rejected(self):
        tempo = copy.deepcopy(self.tempo)
        tempo["tempo"]["storage"]["trace"]["s3"]["access_key"] = "inline-secret"
        errors = validation_errors(self.kps, self.loki, tempo, self.collector)
        self.assertIn("Tempo S3 credentials must come from environment placeholders", errors)

    def test_negative_control_alertmanager_storage_spec_is_rejected(self):
        kps = copy.deepcopy(self.kps)
        am = kps["alertmanager"]["alertmanagerSpec"]
        am["storageSpec"] = am.pop("storage")
        errors = validation_errors(kps, self.loki, self.tempo, self.collector)
        self.assertIn("alertmanagerSpec.storageSpec is not a chart 95 key", errors)

    def test_negative_control_collector_debug_pipeline_is_rejected(self):
        collector = copy.deepcopy(self.collector)
        collector["config"]["exporters"]["debug"] = {}
        errors = validation_errors(self.kps, self.loki, self.tempo, collector)
        self.assertIn("debug exporter left enabled", errors)


if __name__ == "__main__":
    unittest.main()
