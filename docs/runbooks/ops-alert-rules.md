---
schemaVersion: hnb.runbook/v1
id: RB-ALERTS-001
title: "Operations Alert Rules"
status: legacy
owner: platform
scope: "built-in target/node/outbox alert rules and resolution"
---

# Operations Alert Rules

Built-in `ops-evaluator` checks run every `OPS_ALERT_INTERVAL` (default 1m) and
emit HNB alert instances with stable fingerprints. Clearing a condition resolves
the same alert and enqueues recovery notifications according to policy.

| Rule | Condition | Severity | Identity |
|---|---|---|---|
| Target Stale | target `offline`, no observation, or older than `stale_threshold_seconds` | critical when offline, otherwise warning | `ops-target-stale:<targetId>` |
| Node NotReady | `runtime_target_nodes.node_status != Ready` | critical for control-plane, otherwise warning | `ops-node-notready:<targetId>:<node>` |
| Outbox Backlog | ≥100 pending/failed events older than 5m for a tenant | warning | `ops-outbox-backlog:<tenantId>` |
| Operation/Provider Failures | ≥3 failed operations in 15m for a tenant | warning | `ops-operation-failures:<tenantId>` |
| JetStream Consumer Stall | consumer checkpoint older than 5m | warning | `ops-consumer-stalled:<consumer>:<stream>` |
| CNI Missing | active Kubernetes target latest capability snapshot has no CNI plugins | warning | `ops-cni-missing:<targetId>` |
| NATS Disconnected | alert-manager NATS connection down for 30s | critical | `ops-nats-disconnected` |
| Harbor Unhealthy | `HARBOR_HEALTH_URL` non-2xx for 1m | critical | `ops-harbor-unhealthy` |

Labels always include trusted `tenant_id`; target/node rules include
`target_id`, and resource links use the target ID. Events are written with
source `ops-evaluator`.

## Configuration and thresholds

Set `OPS_ALERT_INTERVAL=0` only to disable the evaluator explicitly.
Set `HARBOR_HEALTH_URL` to the Harbor health endpoint (for example
`https://harbor.example/api/v2.0/health`) to enable the Harbor probe.

PostgreSQL itself is the alert store and cannot self-page during an outage.
`GET /readyz` returns 503 when PostgreSQL ping or NATS readiness fails. The
`hnb_component_ready{component="postgres|nats"}` gauge is scraped from
alert-manager `/metrics` (Helm pod annotations); `deploy/monitoring/hnb-alerts.yaml`
pages on it after 2m. Alert-manager readiness also fails `/readyz` when either
component is unavailable, and Kubernetes removes it from ready endpoints.

CNI Missing only evaluates fresh (10m) capability snapshots for active
Kubernetes targets. It does not infer CNI health from an absent snapshot.

- Target freshness comes from `runtime_targets.stale_threshold_seconds`, with a
  300s fallback.
- Outbox backlog age is 5m and count threshold is 100 (code constant; change
  requires a reviewed code change).
- A missing node row resolves its active Node NotReady alert.

## Boundaries

- PostgreSQL is the alert store itself; its outage must be paged by an
  external monitor using `/readyz` or `hnb_component_ready{component="postgres"}`.
  Certificate expiry is exported as a metric for Prometheus/SLO; external
  Alertmanager can ingest those through the webhook.
- Do not mark these rules as production-certified without a real alert drill.
