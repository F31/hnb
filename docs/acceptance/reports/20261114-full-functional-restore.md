# 2026-11-14 full functional restore (PostgreSQL + JetStream + secrets)

## Scope

Restored the complete functional data set for the kind test cluster:

- three PostgreSQL plane dumps
- JetStream file-store snapshot
- all 17 platform Secrets (identity keys, master key, provider tokens, TLS,
  admin/token material)

Workloads were stopped during snapshot/restore. This is a functional recovery
drill; it is not a production restore, external-KMS recovery, or RTO/RPO
certificate.

- Cluster: `hnb-functional`, Kubernetes v1.36.1, Debian 13
- Cluster UID: `721a7b5d-48be-4c84-a4e8-0e38d51b1dad`
- Backup: `/root/hnb-cloud/backup-full-20261114`
- Manifest SHA-256: `4dfa0852…`
- JetStream SHA-256: `4da73fdc…`
- Secrets YAML SHA-256: `53d72dea…`
- Scope: `full`

## Backup

- PostgreSQL: `pg_dump -Fc` for platform/market/artifact.
- JetStream: scaled `statefulset/nats` to zero, mounted `nats-data` in a helper
  pod using the locked PostgreSQL image, and archived `/data/jetstream`
  (2,550 bytes; streams include `commands` and `domain-events`).
- Secrets: captured all 17 `hnb-system` Secrets into a private
  `kind: List` YAML with only name/namespace/type/data.
- All files and manifest are mode 0600 in a mode 0700 directory.

## Restore

`recovery restore --execute --functional-test --yes` with scope `full`:

1. scales all deployments and NATS to zero, leaving PostgreSQL running;
2. verifies manifest, target cluster UID, namespace, config/lock digests and
   every file digest/size/permission;
3. `pg_restore --clean --if-exists --single-transaction` for each plane;
4. starts a helper pod on `nats-data`, removes `/data/jetstream`, extracts the
   snapshot, then deletes the helper;
5. applies the identity/KMS/TLS/provider/admin Secrets;
6. restores Deployment and NATS replica counts and waits for availability.

Result: `inputsVerified=true`, `restoreAuthorized=true`, `applied=true`,
`functionalTest=true`, `productionAuthorized=false`.

## Evidence

- A temporary tenant `restore-full-probe` disappeared after restore; only
  `default` remained.
- `hnb-agent-token` was changed to an invalid value before restore; after restore
  its hash returned to the original `3fd629d0…`.
- Migration ledger stayed 108; NATS statefulset Ready=1; PostgreSQL preserved.
- 19/19 pods Running; Portal HTTP 200; admin login and tenant list 200.
- Toolkit full-scope verification test added.

## Limits

- No external KMS/HSM, Vault, object storage, PKI/CA or cross-site replication.
- JetStream backup is a file-store archive, not a NATS-native snapshot; no
  active message traffic was generated during the drill.
- Secret restore applies the full captured Secret list; no secret rotation or
  least-privilege review.
- No RTO/RPO measurement, Ubuntu host, independent Harbor HA, conformance or
  production evidence.
