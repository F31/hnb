# Production SLO / RTO / RPO (draft pending G0 approval)

Status: **DRAFT — NOT APPROVED**. G0.5 remains blocked until the approver, date,
support window and business probes are signed off.

## Machine-readable definitions (R0 7.4)

The proposed levels below are also expressed in
[`deploy/monitoring/hnb-slos.yaml`](../../deploy/monitoring/hnb-slos.yaml)
(`schemaVersion: hnb.slo/v1`). The YAML is the executable contract: it carries the
SLI expression, window, objective, error-budget arithmetic, burn-rate windows
for 7.5, a runbook path, and an explicit `readiness` per evidence signal.
`deploy/monitoring/slo_definitions.py` plus `test_slo_definitions.py` validate that
SQL columns exist in committed migrations, Prometheus signals are either emitted
in this repository or explicitly marked blocked, and missing evidence is never
reported as a healthy value.

Current readiness (statement about evidence **in this repository**, not a
production guarantee):

| SLO | Evidence source | Readiness |
|---|---|---|
| API availability | `probe_success` (blackbox/business probes) | `blocked`: no exporter or request counter is shipped |
| Operation success | `operations.status` + `created_at` | `available`: SQL SLI over terminal operations |
| Provider latency | `hnb_provider_step_duration_seconds_*` | `blocked`: no histogram or spanmetrics rule exists |
| Alert delivery | `notification_jobs` → `delivery_records` | `available`: SQL SLI over critical-alert receipts |
| Restore RTO | committed restore drill report | `drill-only`: one PG-only marker drill, not production failover |

The SLO document is `status: proposed`; it cannot be promoted to `approved` in
the gate without signing off the approval fields below.

## Proposed service levels

| Item | Proposed target | Measurement |
|---|---|---|
| Management API availability | 99.9% monthly, 8×5 support | successful authenticated probes / total, excluding approved maintenance |
| Portal availability | 99.9% monthly, 8×5 support | HTTP probe + login probe |
| Operation success | ≥99% for supported actions | Operation terminal success / attempted, excluding blocked/unsupported |
| Provider latency | p95 ≤30s for provider steps | Successful provider steps within the documented step budget; retries/queue wait separate |
| Alert delivery | ≤5 min for P1 (p95) | `notification_jobs.scheduled_at` → `delivery_records.delivered_at` for `critical` alerts |
| Platform RTO | ≤30 min | declared failure/decision to business probe restored |
| Platform RPO | ≤5 min | last acknowledged write to restored point |
| Business probe RTO | ≤30 min | business read/write probe after restore |
| Maintenance window | 4h standard, 8h major upgrade | approved change window |

## Current functional observations (not production SLO)

- PostgreSQL controlled drill: RTO 33s, RPO 24s (10m test budgets).
- Full functional restore: PG + JetStream + 17 Secrets, 19/19 pods.
- These are marker-derived lab values; they do not establish SLO/RPO for
  production traffic, Harbor HA or 3 AZ failure.

## Required approval fields

- Approver: _unassigned_
- Approved at: _unassigned_
- Support boundary: 8×5, no 7×24
- Business probes: _to be specified by product/QA_
- Escalation and maintenance owner: _unassigned_
- External HA/DR reviewer: _unassigned_

Until approved, `productionAuthorized=false` and G0.5 is `blocked`.
