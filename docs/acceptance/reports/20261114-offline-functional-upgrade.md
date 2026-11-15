# 2026-11-14 offline functional upgrade (synthetic target release)

## Scope

Exercised the upgrade executor on the functional-test kind cluster with a local
synthetic patch release. Public internet was available but the upgrade used only
the local target Chart, local migrations, the internal Harbor project and a real
PostgreSQL dump. This is not a production or air-gap certificate.

- Cluster: `hnb-functional`, Kubernetes v1.36.1, Debian 13
- From: `release.lock-0.1.10-ubuntu-offline.yaml`
- To: `release.lock-0.1.11-functional.yaml`
- Target Chart: `hnb-0.1.11.tgz` (only Chart version/appVersion changed)
- Target Chart SHA-256: `4d943323…`
- Target lock SHA-256: `9d306d60…`
- Image registry base: `harbor.hnb.local/hnb-offline`
- Backup: `/root/hnb-cloud/backup-functional-20261114`
- Upgrade run: `716e85d25887893ee94dc346fafebdb5`

## Changes

- Same-profile transitions are now a patch/release upgrade: they do not require
  a declared profile-to-profile path, but still validate the migration chain.
- `upgrade --to` gained `--functional-test`; it requires
  `mode=existing`, `artifacts.mode=offline` and `artifacts.imageRegistry`.
- Upgrade migrations now use the same temporary PostgreSQL port-forward and
  apiserver pause/restore as install. Without this, host-side migration
  connectivity fails.

## Backup

`pg_dump -Fc` for all three planes plus workload snapshots:

- platform: `a8fee21b…`
- market: `3c266439…`
- artifact: `77ff58fa…`

These dumps are local evidence, not a signed recovery backup manifest.

## Execution

```bash
hnbctl upgrade --to Minimal -f deployment-functional.yaml \
  --lock release.lock-0.1.11-functional.yaml \
  --execute --functional-test \
  --chart-package hnb-0.1.11.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations \
  --workload deployment/apiserver \
  --backup-verified
```

Result:

- plan `authorized=true`, steps release/verify
- run status `succeeded`
- phases: preflight, backup, database-migration, platform-release,
  platform-verified
- output: `functionalTest=true productionAuthorized=false`
- all 19 `hnb-system` pods `1/1 Running`
- migration ledgers unchanged at 108/107/107
- Portal HTTP 200; admin login and tenant list returned 200; default tenant
  creation timestamp was preserved

## Limits

- The target release is synthetic: only the Chart version changed. It proves
  the upgrade mechanics, not a real 0.1.11 artifact set.
- Rollback was exercised separately in
  `20261114-offline-functional-rollback.md`; only a reversible same-profile
  rollback was tested.
- No Ubuntu host, independent registry, egress deny, production evidence,
  conformance, or restore drill.
