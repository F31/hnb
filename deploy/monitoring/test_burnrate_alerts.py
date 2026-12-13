"""Static gate for HARD-007 / 7.5 burn-rate alerts.

No Prometheus, PostgreSQL, Alertmanager or cluster is contacted. The tests
read committed YAML, cross-check it against the SLO definitions, and exercise
the threshold evaluator with in-memory samples only.
"""
import copy
import unittest
from pathlib import Path

import yaml

from burnrate_alerts import (
    ANNOTATION_FIELDS,
    bad_ratio_threshold,
    budget_fraction,
    evaluate_alert,
    render_prometheus_rule,
    repo_root,
    validate,
    window_seconds,
)

HERE = Path(__file__).resolve().parent
ROOT = repo_root(HERE)


def load_alerts():
    return yaml.safe_load((HERE / "hnb-burnrate-alerts.yaml").read_text(encoding="utf-8"))


def load_slos():
    return yaml.safe_load((HERE / "hnb-slos.yaml").read_text(encoding="utf-8"))


def find_alert(doc, alert_id):
    for alert in doc["alerts"]:
        if alert["id"] == alert_id:
            return alert
    raise AssertionError(f"alert not found: {alert_id}")


def find_slo(doc, slo_id):
    for slo in doc["slos"]:
        if slo["id"] == slo_id:
            return slo
    raise AssertionError(f"SLO not found: {slo_id}")


class BurnRateAlertTests(unittest.TestCase):
    def test_definitions_validate_and_are_grounded_in_slos(self):
        errors = validate(load_alerts(), load_slos(), ROOT)
        self.assertEqual(errors, [], "\n".join(errors))

    def test_every_ratio_slo_has_exactly_fast_and_slow_alerts(self):
        alerts, slos = load_alerts(), load_slos()
        ratio_ids = {s["id"] for s in slos["slos"] if s["sli"]["type"] == "ratio"}
        self.assertEqual(len(alerts["alerts"]), 2 * len(ratio_ids))
        self.assertEqual({a["slo"] for a in alerts["alerts"]}, ratio_ids)
        for sid in ratio_ids:
            tiers = sorted(a["tier"] for a in alerts["alerts"] if a["slo"] == sid)
            self.assertEqual(tiers, ["fast", "slow"], sid)
        self.assertNotIn("restore-rto", {a["slo"] for a in alerts["alerts"]})

    def test_window_multiplier_and_budget_arithmetic_match_slos(self):
        alerts, slos = load_alerts(), load_slos()
        for alert in alerts["alerts"]:
            slo = find_slo(slos, alert["slo"])
            burn = slo["burnRate"]["short" if alert["tier"] == "fast" else "long"]
            with self.subTest(alert=alert["id"]):
                self.assertEqual(alert["window"], burn["window"])
                self.assertEqual(alert["multiplier"], burn["multiplier"])
                self.assertAlmostEqual(budget_fraction(slo, alert), alert["budgetFraction"])
                self.assertLessEqual(alert["budgetFraction"], slo["burnRate"]["maxBudgetFraction"] + 1e-9)
        self.assertEqual(window_seconds("1h"), 3600)
        self.assertEqual(window_seconds("6h"), 6 * 3600)

    def test_bad_ratio_thresholds(self):
        alerts, slos = load_alerts(), load_slos()
        expected = {
            "api-availability-fast-burn": 0.0144,
            "api-availability-slow-burn": 0.006,
            "operation-success-fast-burn": 0.144,
            "operation-success-slow-burn": 0.06,
            "provider-latency-fast-burn": 0.72,
            "provider-latency-slow-burn": 0.3,
            "alert-delivery-fast-burn": 0.72,
            "alert-delivery-slow-burn": 0.3,
        }
        for aid, threshold in expected.items():
            alert = find_alert(alerts, aid)
            self.assertAlmostEqual(
                bad_ratio_threshold(find_slo(slos, alert["slo"]), alert["multiplier"]), threshold
            )

    def test_four_mandatory_elements_are_present(self):
        for alert in load_alerts()["alerts"]:
            with self.subTest(alert=alert["id"]):
                for field in ANNOTATION_FIELDS:
                    self.assertTrue(str(alert["annotations"].get(field, "")).strip())
                self.assertEqual(alert["annotations"]["service"], alert["service"])
                self.assertEqual(alert["annotations"]["window"], alert["window"])
                self.assertTrue((ROOT / alert["annotations"]["runbook_url"]).is_file())

    def test_readiness_and_gap_propagate_from_slo_evidence(self):
        alerts, slos = load_alerts(), load_slos()
        for alert in alerts["alerts"]:
            slo = find_slo(slos, alert["slo"])
            with self.subTest(alert=alert["id"]):
                self.assertEqual(alert["readiness"], slo["evidence"]["readiness"])
                self.assertEqual(alert["backend"], slo["evidence"]["backend"])
                if alert["readiness"] != "available":
                    self.assertTrue(alert["annotations"]["gap"].strip())

    def test_evaluator_keeps_unknown_distinct_and_uses_strict_threshold(self):
        alerts, slos = load_alerts(), load_slos()
        alert = find_alert(alerts, "api-availability-fast-burn")
        slo = find_slo(slos, alert["slo"])
        self.assertEqual(evaluate_alert(alert, slo, None, 100), "unknown")
        self.assertEqual(evaluate_alert(alert, slo, 0.02, 19), "unknown")
        self.assertEqual(evaluate_alert(alert, slo, 0.001, 100), "inactive")
        self.assertEqual(evaluate_alert(alert, slo, 0.0144, 100), "inactive")  # exact budget is still within target
        self.assertEqual(evaluate_alert(alert, slo, 0.02, 100), "firing")

    def test_committed_prometheus_rule_matches_generator(self):
        committed = (HERE / "hnb-burnrate-prometheusrule.yaml").read_text(encoding="utf-8")
        self.assertEqual(committed, render_prometheus_rule(load_alerts()))

    def test_prometheus_rule_release_label_matches_kps_selector(self):
        # KPS 95 generates ruleSelector.matchLabels.release=<Release.Name> when
        # ruleSelector is empty and ruleSelectorNilUsesHelmValues is true.
        kps = yaml.safe_load((HERE / "kube-prometheus-stack-values.yaml").read_text(encoding="utf-8"))
        spec = kps["prometheus"]["prometheusSpec"]
        self.assertEqual(spec.get("ruleSelector", {}), {})
        self.assertTrue(spec.get("ruleSelectorNilUsesHelmValues"))
        rule = yaml.safe_load((HERE / "hnb-burnrate-prometheusrule.yaml").read_text(encoding="utf-8"))
        self.assertEqual(rule["metadata"]["labels"]["release"], "hnb-observability")
        # The values file itself pins the install release name at the top.
        self.assertIn('release name "hnb-observability"', (HERE / "kube-prometheus-stack-values.yaml").read_text(encoding="utf-8"))

    def test_prometheus_rule_excludes_postgresql_alerts(self):
        rendered = render_prometheus_rule(load_alerts())
        self.assertEqual(rendered.count("alert: HNB"), 4)
        for token in ("HNBOperationSuccess", "HNBAlertDelivery"):
            self.assertNotIn(token, rendered)
        rule = yaml.safe_load(rendered)
        self.assertEqual(rule["metadata"]["labels"]["release"], "hnb-observability")
        for alert in rule["spec"]["groups"][0]["rules"]:
            self.assertIn("readiness", alert["labels"])

    def test_negative_control_window_drift(self):
        doc = load_alerts()
        find_alert(doc, "api-availability-fast-burn")["window"] = "2h"
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("window drift" in e for e in errors), errors)

    def test_negative_control_multiplier_drift(self):
        doc = load_alerts()
        find_alert(doc, "operation-success-slow-burn")["multiplier"] = 14.4
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("multiplier drift" in e for e in errors), errors)

    def test_negative_control_service_drift(self):
        doc = load_alerts()
        find_alert(doc, "alert-delivery-fast-burn")["service"] = "apiserver"
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("service drift" in e for e in errors), errors)

    def test_negative_control_missing_annotation(self):
        doc = load_alerts()
        find_alert(doc, "provider-latency-fast-burn")["annotations"].pop("burnRate")
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("annotation burnRate missing" in e for e in errors), errors)

    def test_negative_control_wrong_threshold_in_expr(self):
        doc = load_alerts()
        alert = find_alert(doc, "api-availability-fast-burn")
        alert["expr"] = alert["expr"].replace("0.0144", "0.05")
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("expr threshold 0.0144 missing" in e for e in errors), errors)

    def test_negative_control_runbook_url_drift(self):
        doc = load_alerts()
        find_alert(doc, "operation-success-fast-burn")["annotations"]["runbook_url"] = "docs/README.md"
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("runbook_url drift" in e for e in errors), errors)

    def test_negative_control_readiness_mismatch(self):
        doc = load_alerts()
        alert = find_alert(doc, "api-availability-fast-burn")
        alert["readiness"] = "available"
        alert["annotations"]["readiness"] = "available"
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("readiness disagrees" in e for e in errors), errors)

    def test_negative_control_event_slo_gets_no_burn_alert(self):
        doc = load_alerts()
        doc["alerts"].append(copy.deepcopy(find_alert(doc, "operation-success-fast-burn")))
        doc["alerts"][-1].update(
            {"id": "restore-rto-fast-burn", "slo": "restore-rto", "alertName": "HNBRestoreRTOFastBurn"}
        )
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("event SLO must not have a burn-rate alert" in e for e in errors), errors)

    def test_negative_control_budget_fraction_drift(self):
        doc = load_alerts()
        find_alert(doc, "api-availability-fast-burn")["budgetFraction"] = 0.03
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("budgetFraction arithmetic drift" in e for e in errors), errors)

    def test_negative_control_sql_interval_drift(self):
        doc = load_alerts()
        alert = find_alert(doc, "alert-delivery-slow-burn")
        alert["expr"] = alert["expr"].replace("interval '6 hours'", "interval '6 hour'")
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("SQL interval for window missing" in e for e in errors), errors)

    def test_negative_control_blocked_alert_without_gap(self):
        doc = load_alerts()
        find_alert(doc, "provider-latency-fast-burn")["annotations"].pop("gap")
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("blocked alert needs an explicit gap" in e for e in errors), errors)

    def test_negative_control_status_promotion(self):
        doc = load_alerts()
        doc["status"] = "approved"
        errors = validate(doc, load_slos(), ROOT)
        self.assertTrue(any("status must be proposed" in e for e in errors), errors)


if __name__ == "__main__":
    unittest.main()
