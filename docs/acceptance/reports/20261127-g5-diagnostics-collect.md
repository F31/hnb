# G5 Redacted Diagnostics Collect Code Slice

- Date: 2026-11-27
- Evidence level: lab/code
- Production authorized: false
- Real cluster E2E: not executed

## Scope

- Added tenant-scoped `GET /api/v1/diagnostics/summary`.
- Facts include:
  - active service credentials and 24h renewal window
  - active agent sessions and 24h renewal window
  - pending enrollment credentials
  - outbox pending/failed counts and oldest pending timestamp
  - PostgreSQL, NATS and Harbor dependency states
  - observation cursor watermarks with stale flag
- Added `hnbctl collect --console-url --console-token-file`.
- Console token file must be a private regular file (0600); requests require HTTPS.
- Collected facts are written to `diagnostics/platform-facts.json` and pass through the existing redaction path.
- Prometheus alert rules now include PostgreSQL, node NotReady, DiskPressure,
  node filesystem low and PVC low defaults.
- Added kube-prometheus-stack/Loki values, HNB ServiceMonitor and an
  alert-manager ClusterIP Service; live deployment remains unverified.

## Validation

```text
apiserver diagnostics tests  PASS
hnbctl collect tests         PASS
hnbctl CLI package tests     PASS
Go vet                       PASS
```

## Limitations

- No real install-environment collect against deployed console/NATS/Harbor.
- NATS/Harbor dependency states are live probes, but outage drills are not executed.
- Observation watermark thresholds are local (10 minutes) and not yet tied to per-target freshness policy.
- Support-bundle handling, retention, recipient authorization and secure transfer runbook remain open.

## 2026-11-27 retention/transfer slice
- Bundle identity now records `classification=internal` and `retainUntil` (default 30d, max 90d).
- `hnbctl collect --retention` sets the expiry bound.
- `hnbctl collect --upload-url` transfers the archive to an HTTPS pre-signed URL with
  `X-HNB-Bundle-Digest` and `X-HNB-Retain-Until`; HTTP and userinfo URLs are rejected.
- Automated expiry deletion at the recipient remains an operational policy, not implemented here.
