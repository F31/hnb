---
schemaVersion: hnb.runbook/v1
id: RB-SLO-002
title: "SLO burn-rate alerts (HARD-007 / 7.5)"
status: legacy
owner: platform
scope: "proposed burn-rate alerts, blocked signals and response steps"
---

# SLO burn-rate alerts (HARD-007 / 7.5)

This runbook operates the alerts defined in `deploy/monitoring/hnb-burnrate-alerts.yaml`.
Those definitions are **proposed**: G0.5 has not signed off the SLO targets, no real
alert has fired, and no Alertmanager delivery has been exercised here.

## What the evaluator checks

Each ratio SLO in `deploy/monitoring/hnb-slos.yaml` has exactly two alerts:

| Tier | Window | Burn multiplier | Budget consumed | Default severity | Action |
| ---- | ------ | --------------- | --------------- | ---------------- | ------ |
| fast | 1h | 14.4x | 2% of the 30d budget | critical | page |
| slow | 6h | 6x | 5% of the 30d budget | warning | ticket |

The bad-ratio threshold is `multiplier x (1 - objectivePercent/100)`. A sample fires
only when its bad ratio exceeds that threshold **and** at least `minEvents` (20)
observations exist. Missing samples, query errors and zero denominators are
`Unknown`: the alert stays inactive and must never be reported as healthy or as
a confirmed burn.

`restore-rto` is an event SLO with zero allowed misses and drill-only evidence.
It has no rolling-window burn rate by design; a failed restore is handled as a
failed drill, not as a budget-burn alert.

## Required alert content

Every alert carries four mandatory elements in its annotations: `service`,
`window`, `burnRate` and `runbook_url`. The static gate
(`deploy/monitoring/test_burnrate_alerts.py`) rejects an alert that loses any of
them or whose values drift from the SLO definition.

## Alert-to-SLO map and runbooks

| SLO id | service | backend / readiness | SLO runbook |
| ------ | ------- | ------------------- | ----------- |
| api-availability | apiserver | prometheus / blocked | [`docs/runbooks/slo-capacity-certificate.md`](../runbooks/slo-capacity-certificate.md) |
| operation-success | platform-api | postgresql / available | [`docs/runbooks/slo-capacity-certificate.md`](../runbooks/slo-capacity-certificate.md) |
| provider-latency | operation-worker | prometheus / blocked | [`docs/deployment/decision-baseline.md`](../deployment/decision-baseline.md) |
| alert-delivery | alert-manager | postgresql / available | [`docs/runbooks/slo-capacity-certificate.md`](../runbooks/slo-capacity-certificate.md) |
| restore-rto | platform | drill / drill-only | [`docs/restore-runbook.md`](../restore-runbook.md) |

## Backend boundaries

- `backend: prometheus` alerts are rendered into a PrometheusRule
  (`deploy/monitoring/hnb-burnrate-prometheusrule.yaml`) with the label
  `release: hnb-observability` so the KPS release selects them. Both
  prometheus-backed SLOs are `readiness: blocked`: `probe_success` has no
  blackbox exporter in this repository and `hnb_provider_step_duration_seconds_*`
  has no histogram or spanmetrics rule. A rule on an absent series is inactive,
  so these alerts cannot page until a producer is configured. This is a known
  gap, not coverage.
- `backend: postgresql` alerts carry runnable SQL with a `tenant_id` bind
  parameter. Prometheus cannot evaluate SQL, so these are **not** put into a
  PrometheusRule. They require an SLO evaluator that runs the query, applies the
  strict `>` threshold and emits an alert only with a valid non-zero denominator.
  No such evaluator ships in this repository.
- The PostgreSQL alert store cannot page on its own outage. The existing
  `HNBComponentNotReady` / `/readyz` rules in `hnb-alerts.yaml` remain the
  out-of-band path.

## Response steps

1. Confirm the four annotation fields match the alert you are handling. A
   missing field is a definition defect; do not guess the missing value.
2. Check the signal's `readiness`. If `blocked`, stop: the rule could not have
   fired from a real observation. Verify exporter/producer configuration first.
3. For an `available` PG-backed alert, run the committed SQL for the alert's
   `tenant_id` and `window`, confirm `events >= 20` and the observed bad ratio.
   Do not evaluate over a different tenant or window.
4. Compare the observed bad ratio with the threshold in the SLO definition and
   decide page (fast) vs ticket (slow). Escalation and paging rotations are not
   configured here.
5. For a real drill, use the 60s/72h profile in
   `deploy/monitoring/hnb-drill-profile.yaml` and the evidence gate in
   `deploy/monitoring/drill_evidence.py`. These are **defined but not executed**;
   the drill endpoint fires a `notification-drill` alert, not a burn-rate alert.
   A `NOT_RUN` or `INVALID` evidence bundle must not be recorded as burn-rate
   coverage.
