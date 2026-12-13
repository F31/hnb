# HARD-008 supported capacity envelope

**Status: NOT PUBLISHED.** The 1000-target / 10000-operation / 100-concurrent
benchmark is a *defined scope*, not a measured capacity claim. No production
benchmark report or evidence bundle has been supplied in this repository, so
there is no supported throughput, latency or concurrency envelope.

The machine-readable template is produced by:

```bash
python3 scripts/capacity_envelope.py template \
  --out /tmp/hnb-envelope.json --out-markdown /tmp/hnb-envelope.md
```

## What must be attached before publication

| Field | Source |
| --- | --- |
| `report` | `scripts/capacity_benchmark.py run` JSON report, `grade: PRODUCTION_EVIDENCE` |
| `evidence.reportDigest` | canonical digest of that exact report; a mismatch is invalid |
| `releaseFacts` | release lock / chart / CLI / image / migration digests plus profile, OS, Kubernetes, CNI, CSI and node CPU from the same release |
| `run` | tenant, operator, approver, approval time and ISO 8601 window |
| Instrumentation | PG (`ok`), NATS (`ok`) and Prometheus signals `outboxBacklog`, `natsBacklog`, `providerLatencyP95Ms` with numeric values |

A `lab`, `functional`, `MEASURED`-only, `NOT_RUN` or `INVALID` report cannot be
promoted. Missing signals, query errors, empty results and zero denominators
stay `Unknown` and cannot close HARD-008.

## Publication rule

```bash
python3 scripts/capacity_envelope.py validate \
  --report /path/to/report.json --evidence /path/to/evidence.json \
  --out-envelope /path/to/envelope.json --out-markdown /path/to/envelope.md
```

- `published`: all evidence checks pass **and** every strict budget passes.
- `not_supported`: evidence is real but at least one budget failed; the measured
  numbers may be retained as findings, but they are not a supported envelope.
- `invalid`: no envelope is published; errors are listed.

The published envelope repeats only the measured values for the stated scope.
Extrapolation is `none`: no better latency, higher throughput, larger dataset
or different matrix may be inferred from it.

## Not covered

- Existing `lab`/`functional` capacity reports in `docs/acceptance/reports/`
  are not production evidence and cannot fill this template.
- Provider latency remains `blocked` in `deploy/monitoring/hnb-slos.yaml`
  until a histogram/spanmetrics producer is configured.
- Backlog recovery and duplicate suppression (8.5) are separate evidence; this
  envelope does not measure either.
