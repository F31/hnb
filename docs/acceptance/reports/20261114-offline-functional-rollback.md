# 2026-11-14 offline functional rollback (resource rollback)

## Scope

Reapplied the previous `0.1.10` target release to the functional-test kind
cluster after the synthetic `0.1.11` upgrade. The rollback used the local Chart,
local migrations, the internal Harbor and the verified PostgreSQL dumps. It is a
resource rollback of a reversible patch release, not production rollback or
data-restore certification.

- Cluster: `hnb-functional`, Kubernetes v1.36.1, Debian 13
- Target lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Target Chart: `hnb-0.1.10.tgz`
- Backup: `/root/hnb-cloud/backup-functional-20261114`
- Rollback run: `61579a47c96bc34818faa6686f5f549d`

## Changes

- `upgrade --to` gained `--rollback`, allowed only with `--functional-test` until
  a production rollback authorization route exists.
- The executor calls `RunUpgradeRollback`, which rejects irreversible
  migrations, claim shrink and re-backing steps via `PlanRollback`.
- Rollback reuses the same migration port-forward/apiserver pause mechanics as
  upgrade; the backup was verified before execution.

## Execution

```bash
hnbctl upgrade --to Minimal -f deployment-functional.yaml \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --execute --functional-test --rollback \
  --chart-package hnb-0.1.10.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations \
  --workload deployment/apiserver \
  --backup-verified
```

Result:

- run status `succeeded`
- phases: preflight, backup, database-migration, platform-release,
  platform-verified
- output: `functionalTest=true`, `productionAuthorized=false`, `rollback=true`
- 19/19 `hnb-system` pods `1/1 Running`
- migration ledgers remained 108/107/107
- Portal HTTP 200; admin login and tenant list 200; default tenant timestamp
  preserved

## Limits

- The rollback target is the prior `0.1.10` synthetic release pair; only
  reversible same-profile steps were exercised.
- No irreversible migration, PVC shrink, re-backing, data restore or
  cross-release rollback was tested.
- No Ubuntu host, independent registry, egress deny or production evidence.
