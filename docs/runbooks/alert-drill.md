---
schemaVersion: hnb.runbook/v1
id: RB-DRILL-001
title: "Alert Notification Drill"
status: legacy
owner: platform
scope: "controlled notification drill fire/resolve and evidence"
---

# Alert Notification Drill

Scope: controlled firing/resolving of a drill alert through the real alert,
policy, notification job, delivery, and Portal paths. This is preparation for
the 60s/72h drills; it is not drill evidence by itself.

## Configuration

Set a dedicated operator token on `alert-manager`:

```text
ALERT_DRILL_TOKEN=<operator-secret>
```

Helm:

```yaml
alertmanager:
  drillTokenSecret: alert-drill-token
  drillTokenSecretKey: token
```

Do not reuse the Alertmanager webhook token. The endpoint is disabled with 503
when no token is configured.

## Fire and resolve

```bash
curl -fsS -X POST https://alert-manager.example/api/v1/alerts/drill \
  -H "Authorization: Bearer $ALERT_DRILL_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"tenantId":"tenant-a","severity":"critical","summary":"HNB 60s drill"}'

curl -fsS -X POST https://alert-manager.example/api/v1/alerts/drill \
  -H "Authorization: Bearer $ALERT_DRILL_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"tenantId":"tenant-a","status":"resolved"}'
```

The drill uses fingerprint `notification-drill` per tenant, so only one drill
alert is active per tenant. It writes source=`drill`, label `drill=true`, and
passes through normal policy/notification/silence behavior.

## Verify

1. Alert appears in `/resource/alerts` with severity/summary and `drill=true`.
2. Matching `notification_jobs` row is created with `idempotency_key`.
3. `delivery_records` / `delivery_attempts` show attempted channels.
4. Webhook/SMS/email gateways receive the payload when configured.
5. Acknowledged/silenced state is preserved on repeated firing.
6. Resolve clears the alert and emits recovery notifications.
7. Capture timestamps, tenant, alert ID, job IDs, channel results, and any
   suppression decision.

## 60s drill and 72h soak definition

`deploy/monitoring/hnb-drill-profile.yaml` is the machine-readable definition for
the 60-second critical alert drill (`criticalAlert60s`) and the 72-hour soak
(`soak72h`: 12 cycles at 6h intervals, zero missed cycles). It was added in R0
7.6 but **no drill or soak has been run here**: the profile is `proposed` and
G0.5 is blocked. The 60s deadline is an operational target stricter than the
300s P1 delivery SLO; passing it does not prove the SLO or a burn-rate breach.

Evidence is validated offline with `deploy/monitoring/drill_evidence.py` and
attached using
[`docs/acceptance/hardening-observability-evidence-template.md`](../acceptance/hardening-observability-evidence-template.md).
A bundle graded `NOT_RUN` or `INVALID` closes nothing.

## Limits

- The token is operator-level and can target any tenant; treat it as a secret.
- No automatic 72h loop is implemented. Operators must schedule repeated drills
  and preserve the evidence.
- Drill delivery uses real channels; notify recipients before running it.
- The drill endpoint exercises alert ingestion and notification delivery. It
  does not exercise the proposed burn-rate evaluator or a production failover.
