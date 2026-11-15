# 2026-11-15 G1 clean-chart functional upgrade

## Scope

Applied the clean candidate Chart and candidate lock to the functional kind
cluster through the non-production upgrade route. This proves the clean Chart
can be rendered/applied; it is not a formal release or production upgrade.

- Cluster: `hnb-functional`
- Target lock: `/root/hnb-cloud/release.lock-0.1.10-clean-candidate.yaml`
- Target Chart: `/root/hnb-cloud/hnb-0.1.10-clean.tgz` (sha256 `6c79aa…`)
- Upgrade run: `d8b68831567e47ea31dd63a4312ce34f`
- Result: `succeeded`; `functionalTest=true`; `productionAuthorized=false`
- Phases: preflight, backup, database-migration, platform-release,
  platform-verified
- Migration ledgers: 108/107/107
- 19/19 pods Running

## Command

```bash
hnbctl upgrade --to Minimal -f deployment-functional.yaml \
  --lock release.lock-0.1.10-clean-candidate.yaml \
  --execute --functional-test \
  --chart-package hnb-0.1.10-clean.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations \
  --workload deployment/apiserver \
  --backup-verified
```

## Limits

- Candidate lock/chart only; no formal Harbor HA source, SBOM/CVE/signature or
  non-implementer install.
- Same-profile functional upgrade; no production 3 AZ/Ubuntu evidence.
- The candidate bundle still references the old Chart digest; it must be rebuilt
  for the clean candidate.
