"""Negative-control tests for scripts/validate_conformance_alerting.py.

Each test breaks exactly one contract between the renewal sweeper, the alerts,
the scrape config and the store gate. A gate that stays green with a broken
fixture is not a gate.
"""

from __future__ import annotations

import shutil
import tempfile
import unittest
from pathlib import Path

from validate_conformance_alerting import validate

FILES = {
    "cmd/platform-api/internal/conformance/renewal.go": '''package conformance
const (
\tStateCurrent = "current"
\tStateRenewalDue = "renewal_due"
\tStateExpired = "expired"
\tStateDrift = "drift"
\tReasonRenewalDue = "CONFORMANCE_RENEWAL_DUE"
\tReasonExpired = "CONFORMANCE_EXPIRED"
\tReasonIdentityDrift = "CONFORMANCE_IDENTITY_DRIFT"
)
var stateGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
\tName: "hnb_conformance_state",
}, []string{"provider_id", "state"})
func (r *Renewer) Sweep(ctx context.Context) {
\tr.store.ExpireConformance(ctx)
}
''',
    "cmd/platform-api/main.go": '''package main
func main() {
\trenewalCtx := context.Background()
\tgo conformance.NewRenewer(st, i, w, conformance.Publish, nil).Run(renewalCtx)
}
''',
    "cmd/platform-api/internal/store/conformance.go": '''package store
func (s *PGStore) CheckProviderConformance(ctx context.Context, id string) error {
\tmanifest, err := s.GetManifest(ctx, id)
\tif err != nil {
\t\treturn ErrNotFound
\t}
\tif manifest.ConformanceLevel != "production_ready" || !ConformanceReportMatches(manifest) {
\t\treturn ErrConformanceNotQualified
\t}
\treturn nil
}
''',
    "cmd/platform-api/internal/api/server.go": '''package api
func NewServer() {
\ts.mux.Handle("GET /metrics", promhttp.Handler())
}
''',
    "deploy/monitoring/hnb-alerts.yaml": '''groups:
  - name: conformance
    rules:
      - alert: HNBConformanceRenewalDue
        expr: hnb_conformance_state{state="renewal_due"} == 1
        for: 1h
        labels:
          severity: info
        annotations:
          runbook_url: /runbooks/production-lifecycle
      - alert: HNBConformanceExpired
        expr: hnb_conformance_state{state="expired"} == 1
        for: 5m
        labels:
          severity: warning
        annotations:
          runbook_url: /runbooks/production-lifecycle
      - alert: HNBConformanceIdentityDrift
        expr: hnb_conformance_state{state="drift"} == 1
        for: 5m
        labels:
          severity: critical
        annotations:
          runbook_url: /runbooks/production-lifecycle
''',
    "deploy/monitoring/hnb-servicemonitors.yaml": '''apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: hnb-platform-api
  namespace: hnb-system
  labels:
    release: hnb-observability
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: platform-api
  endpoints:
    - port: http
      path: /metrics
''',
}


class ConformanceAlertingGateTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        for rel, content in FILES.items():
            path = self.root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def replace(self, rel: str, old: str, new: str) -> None:
        path = self.root / rel
        text = path.read_text(encoding="utf-8")
        self.assertIn(old, text, rel)
        path.write_text(text.replace(old, new, 1), encoding="utf-8")

    def assert_has_error(self, needle: str) -> None:
        result = validate(self.root)
        self.assertTrue(
            any(needle in error for error in result["errors"]),
            f"expected error containing {needle!r}, got {result['errors']}",
        )

    def test_fixture_is_valid(self) -> None:
        self.assertEqual(validate(self.root)["errors"], [])

    def test_renamed_metric_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/conformance/renewal.go",
                     'Name: "hnb_conformance_state"', 'Name: "hnb_conformance_status"')
        self.assert_has_error("expected exactly one export")

    def test_missing_state_constant_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/conformance/renewal.go",
                     '\tStateDrift = "drift"\n', '')
        self.assert_has_error("missing state constants")

    def test_missing_reason_code_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/conformance/renewal.go",
                     '\tReasonIdentityDrift = "CONFORMANCE_IDENTITY_DRIFT"\n', '')
        self.assert_has_error("missing reason codes")

    def test_missing_alert_is_caught(self) -> None:
        path = self.root / "deploy/monitoring/hnb-alerts.yaml"
        text = path.read_text(encoding="utf-8")
        start = text.index("      - alert: HNBConformanceIdentityDrift")
        path.write_text(text[:start], encoding="utf-8")
        self.assert_has_error("missing alert HNBConformanceIdentityDrift")

    def test_unknown_alert_state_is_caught(self) -> None:
        self.replace("deploy/monitoring/hnb-alerts.yaml",
                     'state="drift"', 'state="typo"')
        self.assert_has_error("unknown states")

    def test_severity_drift_is_caught(self) -> None:
        block = '''      - alert: HNBConformanceExpired
        expr: hnb_conformance_state{state="expired"} == 1
        for: 5m
        labels:
          severity: warning'''
        self.replace("deploy/monitoring/hnb-alerts.yaml",
                     block, block.replace("severity: warning", "severity: critical"))
        self.assert_has_error("severity 'critical' != 'warning'")

    def test_missing_runbook_is_caught(self) -> None:
        self.replace("deploy/monitoring/hnb-alerts.yaml",
                     "runbook_url: /runbooks/production-lifecycle", "runbook_url: /nowhere")
        self.assert_has_error("has no runbook link")

    def test_missing_scrape_target_is_caught(self) -> None:
        self.replace("deploy/monitoring/hnb-servicemonitors.yaml",
                     "app.kubernetes.io/name: platform-api", "app.kubernetes.io/name: typo")
        self.assert_has_error("no scrape target for platform-api")

    def test_sweeper_not_started_is_caught(self) -> None:
        self.replace("cmd/platform-api/main.go", ".Run(renewalCtx)", ".Run(context.Background())")
        self.assert_has_error("sweeper is not started")

    def test_sweeper_not_expiring_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/conformance/renewal.go",
                     "r.store.ExpireConformance(ctx)", "_ = ctx")
        self.assert_has_error("does not call ExpireConformance")

    def test_store_gate_no_longer_rejects_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/store/conformance.go",
                     "return ErrConformanceNotQualified", "return nil")
        self.assert_has_error("never rejects")

    def test_store_gate_ignores_drift_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/store/conformance.go",
                     "!ConformanceReportMatches(manifest)", "false")
        self.assert_has_error("ignores identity drift")

    def test_metrics_endpoint_removed_is_caught(self) -> None:
        self.replace("cmd/platform-api/internal/api/server.go",
                     's.mux.Handle("GET /metrics", promhttp.Handler())', "")
        self.assert_has_error("does not serve /metrics")

    def test_unparsable_store_gate_fails_loudly(self) -> None:
        path = self.root / "cmd/platform-api/internal/store/conformance.go"
        path.write_text("package store\n// no gate here\n", encoding="utf-8")
        with self.assertRaises(ValueError):
            validate(self.root)

    def test_missing_source_fails_loudly(self) -> None:
        (self.root / "cmd/platform-api/main.go").unlink()
        with self.assertRaises(FileNotFoundError):
            validate(self.root)


if __name__ == "__main__":
    unittest.main()
