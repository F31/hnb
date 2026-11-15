# 2026-11-14 functional PostgreSQL-only restore

## Scope

Restored the three PostgreSQL plane dumps into the functional-test kind cluster,
with an explicit non-production guard. This is not a complete platform restore:
JetStream, identity keys, KMS, RTO/RPO and production authorization are out of
scope.

- Cluster: `hnb-functional`, Kubernetes v1.36.1, Debian 13
- Cluster UID: `721a7b5d-48be-4c84-a4e8-0e38d51b1dad`
- Namespace: `hnb-system`
- Backup ID: `backup-functional-20261114`
- Manifest SHA-256: `c82060d0…`
- platform dump: `a8fee21b…`
- market dump: `3c266439…`
- artifact dump: `77ff58fa…`

## Implementation

- Added `functional-restore/v1` manifest with target cluster UID, namespace,
  config/lock digests and per-plane dump identity.
- `hnbctl recovery restore` verifies private files and target identity before
  acting; execution requires `--execute --functional-test --yes`.
- The executor scales all platform deployments to zero, waits until only
  PostgreSQL/NATS pods remain, runs `pg_restore --clean --if-exists --no-owner`
  for each plane through `kubectl exec`, then restores the saved replica counts.
- Output is fixed as `functionalTest=true`, `productionAuthorized=false`,
  `scope=postgresql-only`.

## Verification

Inserted a temporary `restore-probe-2` tenant, then restored the backup. The
probe disappeared and only `default` remained. Migration ledger stayed 108.
19/19 `hnb-system` pods were Running; Portal returned HTTP 200; admin login and
tenant list returned 200.

First attempt restored the data but reported failure because
`kubectl rollout status deployment --all` is not a supported command. Replaced
it with `kubectl wait --for=condition=Available deployment --all`; the second
run succeeded.

## Limits

- PostgreSQL data only; message, identity, KMS and non-database state were not
  restored.
- No backup manifest for a complete recovery platform object; no RTO/RPO drill.
- No Ubuntu `.deb`, independent registry, egress deny, production evidence or
  non-implementer restore.
