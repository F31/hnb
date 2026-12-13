# HARD-007 observability acceptance evidence (template)

**Status: NOT RUN.** This is a template for the 60-second critical alert drill
and 72-hour soak defined in `deploy/monitoring/hnb-drill-profile.yaml`. It is
not proof that either exercise happened, that Alertmanager delivered anything,
that a burn-rate alert fired, or that G0.5 was signed off. Do not copy it into a
production closure entry until the real evidence has been attached.

## Identity and grading

| Field | Value to capture |
| --- | --- |
| requirementId | `HARD-007` (chapters 7.6/7.7) |
| level | `lab` / `functional` / `production`; only `production` can close the gate |
| functionalTest | `true` for lab/functional, `false` for production |
| productionAuthorized | `true` only with the full production conditions in [`production-evidence-grading.md`](production-evidence-grading.md) |
| approvedSlo | `true` only after G0.5 signs off; SLO files currently say `proposed` |
| releaseLockDigest / chartDigest / cliDigest / imageDigests / migrationChecksums | release facts from the same lock used by the drill |
| profile / backing / os / kubernetes / cni / csi / gateway | tested matrix |
| targetUid / namespace / environment | target identity, AZ and isolation evidence |
| startedAt / finishedAt / result / reportPath / operator | run metadata |
| approvedBy / approvedAt | required for SLO/GA evidence; currently blank |

Missing, stale or `Unknown` values stay `Unknown`. Do not write `0`, `100%` or
`healthy` into a gap.

## Drill result (fill only from a real run)

Definition: `docs/runbooks/alert-drill.md`; pass criteria and 60s deadline:
`deploy/monitoring/hnb-drill-profile.yaml`.

| Cycle | firedAt (UTC) | eventId | jobId | traceId | worst delivery (s) | recovery eventId | result |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 / 12 | NOT RUN | — | — | — | — | — | NOT RUN |
| … | … | … | … | … | … | … | … |
| 12 / 12 | NOT RUN | — | — | — | — | — | NOT RUN |

- `delivery seconds = delivery_records.delivered_at - notification_jobs.scheduled_at`.
- Every configured channel must have one `delivered`/`read` receipt. A missing
  receipt, query error or zero denominator is `Unknown`, not a pass.
- The 60s drill deadline is stricter than the 300s P1 SLO. Passing it does not
  prove the 30-day SLO, a burn-rate breach, or production failover.

## Required trace / log / metric evidence

### Trace

| Hop | What to capture | Where |
| --- | --- | --- |
| API entry | 32-hex trace from the request that triggered the operation under observation | `security_audit_events.trace_id` / API span |
| Outbox | `outbox_events.payload.traceId` | PG row for the same operation |
| NATS | exact `traceparent` and `X-Trace-Id` headers | JetStream message envelope |
| Worker step | `ExecutionContext.TraceID` and `StepResult.TraceID` | worker audit / step log |
| Provider call | injected headers on the outbound HTTP request | provider span / receiver log |
| Result write | trace in the final audit and dependent outbox events | PG rows |
| Drill alert | same trace across alert audit, notification job audit and log artifact | alert-manager logs |

One trace ID per cycle; the ID must be identical across the listed hops. A
payload-only fallback does not count as a real NATS header.

### Logs

- Service logs for apiserver / platform-api / operation-worker / providers /
  alert-manager covering the fired and resolved timestamps.
- Each log artifact must contain the cycle's trace ID. Redact tokens, cookies,
  customer data and raw credentials before attaching.
- Record the log query and time range, not just a screenshot.

### Metrics

| Signal | Source | Status |
| --- | --- | --- |
| P1 delivery time | `notification_jobs.scheduled_at` → `delivery_records.delivered_at` | available in PG |
| Operation terminal success | `operations.status` | available in PG |
| API probe `probe_success` | Prometheus | blocked: no exporter in this repository |
| Provider step histogram | `hnb_provider_step_duration_seconds_*` | blocked: no histogram/spanmetrics rule |
| Burn-rate rules | `hnb-burnrate-prometheusrule.yaml` | proposed; blocked signals stay inactive |

Attach the exact PromQL/SQL text, query timestamps, tenant scope and raw result.
An absent series stays `Unknown`; it must not be reported as healthy.

## 72h soak attachment

- Window: 72h, 12 cycles at 6h intervals, zero missed cycles.
- Record each cycle above plus the continuous 5-minute samples for
  `operation-success`, `alert-delivery` and `api-availability`.
- A skipped cycle must be listed with its reason; it cannot be omitted.

## Validation

```bash
cd deploy/monitoring && python3 -m unittest -v test_drill_evidence
python3 drill_evidence.py --profile hnb-drill-profile.yaml \
  --evidence <completed-bundle.json> --verify-artifacts \
  --report <this-report-filled.md>
```

`grade: NOT_RUN` or `INVALID` closes nothing. `grade: PRODUCTION` from the
validator means only that the bundle is structurally coherent and its artifacts
contain the claimed traces; authenticity, real-time observation and G0.5
approval remain separate checks.

## Not covered here

- Real SLO breach paging or alert evaluation; two prometheus-backed signals are
  blocked and the two PostgreSQL alerts have no shipped evaluator.
- Real NATS/JetStream, Alertmanager fan-out, S3 retention or cluster failover.
- Production DR / full restore-set RTO; the recorded 33s result is a
  PostgreSQL-only marker drill.
