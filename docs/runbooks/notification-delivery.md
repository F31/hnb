---
schemaVersion: hnb.runbook/v1
id: RB-NOTIFY-001
title: "Notification Delivery Runbook"
status: legacy
owner: platform
scope: "portal/webhook/email/SMS delivery, SMTP and retry evidence"
---

# Notification Delivery Runbook

Scope: `notification_jobs` -> `delivery_records` -> channel delivery for
portal, webhook, email, and generic SMS HTTP gateway. Delivery is asynchronous
and auditable; a job is never marked delivered without an attempt record.

## Channel `config_ref` shapes

- portal: no destination configuration; the Portal alert center is the delivery.
- webhook: plain `https://...` URL or `{"url":"https://..."}`.
- email: `{"to":["oncall@example.com"],"subjectPrefix":"[HNB]"}`.
- SMS: `{"url":"https://sms-gateway.example/send","to":["+15550001"]}`.

Webhook/SMS URLs must be `http` or `https`. Loopback, unspecified, link-local,
and cloud metadata destinations are rejected at dial time.

## Email configuration

Set these on `alert-manager`:

```text
SMTP_ADDR=smtp.example.com:587
SMTP_FROM=alerts@example.com
SMTP_TLS_MODE=starttls   # starttls | none
SMTP_USERNAME=...        # via Secret in Helm
SMTP_PASSWORD=...        # via Secret in Helm
```

Helm values:

```yaml
email:
  smtpAddr: smtp.example.com:587
  from: alerts@example.com
  tlsMode: starttls
  existingSecret: smtp-auth
  usernameKey: username
  passwordKey: password
```

`starttls` is the default and fails closed when the server does not offer
STARTTLS. `none` is lab-only and still cannot use PLAIN auth against a
non-local unencrypted server.

If `SMTP_ADDR` is empty, email jobs remain `pending` and are not destroyed.
Webhook and SMS jobs continue independently.

## Portal evidence

Alert detail exposes `GET /api/v1/alerts/{id}/deliveries`, showing channel type,
masked destination, state, attempt count, and last error class. Use it as the
first-line delivery evidence alongside `notification_jobs`.

## Retry and evidence

- 2xx = delivered.
- 429/5xx/network = transient, 30s exponential backoff, max 5 attempts.
- 4xx/SMTP 5xx = permanent failure.
- Keep `delivery_records.state`, `attempt_count`, `next_attempt_at`,
  `delivery_attempts.result_class`, and response code.
- Never store message bodies containing secrets in logs.

## Alertmanager silence synchronization

Optional, for deployments where Alertmanager also filters upstream alerts:

```text
ALERTMANAGER_API_URL=http://alertmanager:9093
ALERTMANAGER_TENANT_ID=tenant-a
ALERTMANAGER_API_USERNAME=...   # optional
ALERTMANAGER_API_PASSWORD=...   # optional
SILENCE_SYNC_INTERVAL=1m
```

The worker posts active local HNB silences to `/api/v2/silences`, stores the
returned `silenceID` and `synced_at`, and marks expired local silences expired.
A sync failure does not remove the local silence: HNB notification suppression
continues from its own `silences` table.

External reconciliation: active synced silences are checked with
`GET /api/v2/silence/{id}`. A 404 or `status=expired` marks the local silence
expired, so HNB stops suppressing notifications. A transient Alertmanager error
does not expire local state.

## Current limits

- Email/SMS delivery is code-tested but not deployed against a real provider.
- SMS uses a generic HTTP gateway contract; provider-specific adapters are not
  implemented.
- SMTP uses the process-wide sender identity; per-tenant SMTP credentials are
  not implemented.
- Alertmanager silence synchronization and 72h notification drills remain open.
