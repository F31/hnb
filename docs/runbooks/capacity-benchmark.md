---
schemaVersion: hnb.runbook/v1
id: RB-CAPACITY-001
title: "Capacity benchmark (HARD-008 / 8.1–8.2)"
status: legacy
owner: platform
scope: "1k/10k/100 benchmark harness, instrumentation and evidence grading"
---

# Capacity benchmark (HARD-008 / 8.1–8.2)

Scope: `scripts/capacity_benchmark.py`. The harness is **built but not run
against a real platform** in this repository. There is no measured baseline and
no published capacity envelope; `8.3` remains open.

## What the harness does

1. `generate` creates a deterministic workload: 1,000 targets, 10,000 operations
   (10 per target) and a declared 100-submission concurrency ceiling. The same
   seed produces the same workload digest.
2. `run` POSTs rendered payloads to `POST /api/v1/runtime-intents` using an
   explicit `--base-url`, tenant and bearer token from an environment variable.
   It refuses anonymous runs, non-loopback plaintext HTTP without an explicit
   opt-in, invalid workloads and templates, and concurrency above 100.
3. It records nearest-rank p50/p95/p99, wall-clock throughput, error rate,
   status counts and response trace headers. Budget comparisons are strict:
   p95 `< 500ms`, submit throughput `> 100 req/s`, list p95 `< 200ms` and
   throughput `> 500 req/s`, from `docs/performance-budgets.md`.
4. Optional instrumentation is attached to the same report: PostgreSQL via a
   read-only SQL file, Prometheus queries for outbox/NATS/provider signals, and
   a NATS monitoring endpoint. Absent configuration is `not_configured`; query
   failures are `query_error`; neither becomes a healthy zero.

The payload template is operator-supplied because intent bodies vary by kind
and release. It must contain quoted `{{tenant_id}}`, `{{target_id}}` and
`{{operation_id}}` placeholders. A 4xx caused by a wrong template is a harness
configuration error, not a platform capacity result.

## Example

```bash
python3 scripts/capacity_benchmark.py generate \
  --out /tmp/hnb-workload.json --tenant-id tenant-a

cat >/tmp/hnb-intent-template.json <<'JSON'
{"tenantId":"{{tenant_id}}","targetId":"{{target_id}}",
 "operationId":"{{operation_id}}","kind":"ImportRuntimeTarget"}
JSON

export HNB_BENCH_TOKEN='<operator token>'
export HNB_BENCH_PG_DSN='postgres://user@host/hnb?sslmode=disable'  # use PGPASSWORD, not an inline password
export HNB_BENCH_NATS_URL='http://nats-monitoring:8222/jsz'

python3 scripts/capacity_benchmark.py run \
  --workload /tmp/hnb-workload.json \
  --payload-template /tmp/hnb-intent-template.json \
  --base-url https://console.example \
  --tenant-id tenant-a --token-env HNB_BENCH_TOKEN \
  --list-count 200 --pg-dsn-env HNB_BENCH_PG_DSN \
  --pg-sql-file /tmp/hnb-bench-sql.sql \
  --metrics-queries /tmp/hnb-bench-metrics.json \
  --nats-url-env HNB_BENCH_NATS_URL \
  --environment-level lab \
  --out /tmp/hnb-bench-report.json --report-markdown /tmp/hnb-bench-report.md
```

`--metrics-queries` must contain `schemaVersion: hnb.benchmark-metrics/v1`,
`prometheusUrl` and a `queries` map. Name signals explicitly, for example
`outboxBacklog`, `natsBacklog` and `providerLatencyP95Ms`. The repository does
not ship these metric names as a supported SLO signal: provider latency is
`blocked` in `deploy/monitoring/hnb-slos.yaml` until a histogram/spanmetrics
rule exists.

## Report grading

| Grade | Meaning |
| --- | --- |
| `NOT_RUN` | No measured request phase; cannot support any capacity claim. |
| `MEASURED` | Real requests were sent in lab/functional. Not a capacity envelope. |
| `PRODUCTION_EVIDENCE` | Measured on a production-authorized, non-functional environment with G0.5-approved SLOs. Still requires release-fact and evidence review before publication. |
| `INVALID` | Contradictory environment flags (e.g. production level with `functionalTest=true` or an unapproved SLO). |

## Publishing the envelope (8.3)

A benchmark report is not a capacity envelope. Use `scripts/capacity_envelope.py`
to turn a `PRODUCTION_EVIDENCE` report plus a signed evidence bundle into a
published envelope; the validator checks the report digest, release facts,
approval, benchmark scope, PG/NATS/provider instrumentation and strict budgets.
Lab/functional reports are rejected. Missing signals stay `Unknown`, and a
budget failure yields `not_supported`, never a silent pass.

The committed [`docs/acceptance/capacity-envelope-template.md`](../acceptance/capacity-envelope-template.md)
is **NOT PUBLISHED** until that validation succeeds. No extrapolation beyond
the measured 1k / 10k / 100 scope is allowed.

## Limits

- No benchmark has been executed here; no thresholds have been claimed as met.
- Client-observed latency does not replace PG/outbox/NATS/provider instrumentation;
  those signals are only as good as the configured collectors.
- Missing samples stay `Unknown`; `not_configured` is not a pass.
## Backlog recovery (8.5)

Backlog recovery and duplicate suppression are **not** measured by this HTTP
harness, and no optimization decision (8.4/8.6) may be inferred from it.

Two complementary checks exist:

1. `cmd/operation-worker/internal/nats/backlog_recovery_integration_test.go`
   exercises a real PostgreSQL + NATS pair when `HNB_TEST_POSTGRES_DSN` and
   `HNB_TEST_NATS_URL` are supplied. It stops consumption while an outbox
   command and a duplicate JetStream command accumulate, resumes, and asserts
   a single execution, a single lease, a single completion event and a final
   step version of 1. A late duplicate after success must also be acknowledged
   without a new side effect. Without the two variables the test **skips**; a
   skip is not a pass. Its 12-second deadline is a test harness bound, not a
   published platform SLO.
2. `deploy/monitoring/hnb-backlog-recovery.yaml` plus
   `deploy/monitoring/backlog_recovery.py` validate an operator-supplied
   evidence bundle. The committed profile is `proposed` with
   `recoveryBound.drainSeconds: null`, so every report is `UNPUBLISHED` until a
   measured 8.3 envelope and G0.5 approval supply a numeric bound. The gate
   rejects a short stop window, an undrained outbox/NATS backlog, zero
   exercised duplicates, duplicate side effects and unverifiable traces.

```bash
python3 deploy/monitoring/backlog_recovery.py \
  --profile deploy/monitoring/hnb-backlog-recovery.yaml \
  --evidence /tmp/hnb-backlog-evidence.json \
  --verify-artifacts \
  --report /tmp/hnb-backlog-report.md
```

`NOT_RUN`, `INVALID`, `UNPUBLISHED` and `BOUND_EXCEEDED` all render as
**NOT A PASS**. Only an approved bound, genuinely production evidence and
verified artifacts can produce `PRODUCTION`; none exists in this repository.
