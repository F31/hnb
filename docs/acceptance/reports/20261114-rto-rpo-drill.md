# 2026-11-14 PostgreSQL RTO/RPO functional drill

## Scope

Measured a controlled PostgreSQL-only restore drill on the functional kind
cluster. The drill uses synthetic tenant markers and an operator-captured
`last-write-at`; it is not a production SLO certificate.

- Cluster: `hnb-functional`, Kubernetes v1.36.1, Debian 13
- Backup ID: `backup-rto-20261114`
- Manifest SHA-256: `a4cc1bd7…`
- platform dump: `2ff5dad6…`
- market dump: `54f3515c…`
- artifact dump: `829e91a3…`
- Snapshot at: `2026-11-14T05:34:05Z`
- Last write at: `2026-11-14T05:34:29Z`
- Budgets: RTO `10m`, RPO `10m`

## Drill setup

1. Insert tenant `rto-probe-included` and record it before the dump.
2. Dump the three PostgreSQL planes and record `snapshotAt`.
3. Wait 10 seconds, insert `rto-probe-lost` and `rto-probe-lost2`, record the
   last write time.
4. Restore only the PostgreSQL backup with
   `recovery restore --rto-budget 10m --rpo-budget 10m --last-write-at ...`.

## Result

```text
startedAt  2026-11-14T05:34:50.586888106Z
finishedAt 2026-11-14T05:35:24.07772458Z
rtoSeconds 33
rpoSeconds 24
rtoVerified true
rpoVerified true
```

- `rto-probe-included` survived (present in backup).
- `rto-probe-lost` and `rto-probe-lost2` disappeared.
- 19/19 pods Running; Portal HTTP 200; admin login and tenant list 200.
- `inputsVerified=true`, `restoreAuthorized=true`, `applied=true`,
  `functionalTest=true`, `productionAuthorized=false`.

The included marker was removed after evidence capture.

## Limits

- RPO is derived from a controlled marker write and an operator-supplied
  `last-write-at`; not from production acknowledgement/CDC accounting.
- RTO is CLI start-to-success duration; it does not include detection, decision
  or full service-level validation.
- PostgreSQL only; JetStream/secrets/full restore were measured separately.
- No network fault, HA failover, cross-site recovery, external KMS or production
  authorization.
