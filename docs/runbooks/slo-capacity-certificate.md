---
schemaVersion: hnb.runbook/v1
id: RB-SLO-001
title: "SLO / Capacity / Certificate Runbook"
status: legacy
owner: platform
scope: "SLO dashboard, capacity evidence, certificate expiry and rotation"
---

# SLO / Capacity / Certificate Runbook

Scope: Portal SLO dashboard (`/observability/slo`) and the backend endpoint
`GET /api/v1/observability/slo`. The dashboard is read-only and never caches a
healthy-looking result when evidence is missing.

## Evidence sources

| Panel | Source | Unknown rule |
|---|---|---|
| Operation SLO (current) | `operations` + `operation_slo_config` | No active Operation, DB unavailable, or query failure |
| Operation error budget (30d) | alert-manager `slo_snapshots` | Fewer than one snapshot in the 30-day window or query failure |
| Storage capacity | `runtime_target_storage_inventory` | No target inventory, no known CSI capacity, or any stale inventory |
| Certificate expiry | Prometheus `hnb_tls_certificate_expiry_timestamp_seconds` | Prometheus unconfigured, query failure, empty result, or invalid sample |

Certificate metrics are exported by `cluster-agent` from Gateway TLS Secret
certificate refs (`tls.crt`), not invented by the dashboard. Prometheus must
scrape the agent metrics port (default `9108`) and remote-write to the central
query backend.

`Unknown` is an evidence state, not a zero value. Do not translate it to
`Healthy`, `0`, or `100%`.

## Operation SLO

1. Open `/dashboard/recent` or `/resource/operations` and filter the affected
   tenant/Operation type.
2. Read `status`, `status_reason`, completed/failed steps, and last state change.
3. If the Operation is `pending_approval`, resolve approval before escalating as
   a runtime stall.
4. If a provider step is retrying, inspect the provider Operation and correlation
   ID. Do not cancel until the retry budget and current step are known.
5. If the Operation is safe to stop, use the existing pause/cancel action; record
   the actor, reason, and Operation ID.
6. Capture the SLO dashboard values, Operation ID, status reason, and relevant
   step/provider error as incident evidence.

Threshold changes belong in `operation_slo_config`; the dashboard uses a `30m`
fallback only when a type has no configured threshold. The alert-manager samples
tenant operation counts every `SLO_SNAPSHOT_INTERVAL` (default 5m) into
`slo_snapshots`; the dashboard shows the 30-day average only when samples exist.

## Storage capacity

1. Confirm the target is fresh; stale inventory must remain `Unknown`.
2. Check `CSIStorageCapacity` observations and the driver registration evidence.
3. Distinguish `Elastic` from `NotReported`: neither is zero capacity.
4. If capacity is unreported, inspect the CSI driver, storage backend, and
   exporter before creating a capacity incident.
5. For a confirmed capacity shortfall, use the storage expansion/retained-volume
   runbooks and record the target, StorageClass, PVC, and bound PV.

## Certificate expiry

1. Confirm the Prometheus sample exists and its timestamp is plausible.
2. Inspect the Gateway HTTPS listener and referenced `kubernetes.io/tls` Secret; the exporter only emits metrics for valid referenced certificates.
3. A certificate that is expired or not yet valid must be treated as an outage,
   not a warning.
4. Rotate through the approved Secret/certificate operation, then re-check the
   listener, hostname, and expiry metric.
5. Record expiry time, days remaining, listener, Secret name, and post-rotation
   verification.

## Escalation

- `Expired` or failed certificate rotation: page the platform on-call immediately.
- `Degraded` Operation SLO: notify the operation owner; escalate if stalled for
  another escalation interval.
- `Unknown` evidence: open a telemetry/backing-service incident, not an SLO
  breach. Preserve the last known evidence for diagnosis without asserting health.

## Current limits

- No real Prometheus/Grafana/Alertmanager deployment or 72h drill evidence is
  recorded yet.
- Certificate expiry depends on the metric exporter; without it the panel stays
  `Unknown`.
- Rolling error budget needs 30 days of `slo_snapshots`; a new installation shows
  `Unknown` until samples accumulate.
