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
