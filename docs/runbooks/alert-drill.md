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

## Limits

- The token is operator-level and can target any tenant; treat it as a secret.
- No automatic 72h loop is implemented. Operators must schedule repeated drills
  and preserve the evidence.
- Drill delivery uses real channels; notify recipients before running it.
