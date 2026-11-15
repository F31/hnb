# Production SLO / RTO / RPO (draft pending G0 approval)

Status: **DRAFT — NOT APPROVED**. G0.5 remains blocked until the approver, date,
support window and business probes are signed off.

## Proposed service levels

| Item | Proposed target | Measurement |
|---|---|---|
| Management API availability | 99.9% monthly, 8×5 support | successful authenticated probes / total, excluding approved maintenance |
| Portal availability | 99.9% monthly, 8×5 support | HTTP probe + login probe |
| Operation success | ≥99% for supported actions | Operation terminal success / attempted, excluding blocked/unsupported |
| Alert delivery | ≤5 min for P1 | alert event to delivery receipt |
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
