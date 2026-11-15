# 2026-11-14 LiteHA production preflight (blocked)

## Scope

Read-only run of `scripts/production/preflight-liteha.sh` against the lab
management cluster. This is an environment gate, not a production
certification.

- Context: `kubernetes-admin@kubernetes`
- Command:

```bash
KUBECONFIG=/root/hnb-cloud/kubeconfig \
HARBOR_URL=https://harbor.hnb.local \
./scripts/production/preflight-liteha.sh
```

## Result

`BLOCKED` — 7 failures, 0 warnings.

| Check | Result |
|---|---|
| control-plane nodes | PASS (3) |
| node OS / architecture | PASS (Ubuntu 24.04 / amd64) |
| worker nodes | FAIL (0; LiteHA reference requires >=3) |
| failure domains/zones | FAIL (1; 3 hosts in one zone do not satisfy 3 AZ) |
| CNPG instances/ready | PASS (3/3) |
| JetStream replicas/ready | PASS (3/3) |
| default StorageClass | FAIL (none) |
| accepted GatewayClass | FAIL (none) |
| Harbor trusted TLS | PASS (`https://harbor.hnb.local`) |
| in-cluster Harbor endpoints | FAIL (1; HA requires >=2 or external HA) |
| air-gap bundle/lock/cache | FAIL (not provided) |
| alert-manager | PASS (1/1) |
| lab bootstrap refresher | FAIL (deployed) |

## Interpretation

- The existing lab proves CNPG and JetStream replication, but not a production
  3 AZ topology, worker capacity, Harbor HA, default storage, gateway readiness,
  or air-gap closure.
- `https://harbor.hnb.local` is reachable with trusted TLS in this environment,
  but the Harbor backing is still a single endpoint and therefore not HA.
- `provider-bootstrap-refresher` is a lab-only credential refresh mechanism and
  blocks production.
- No production statement is made. Follow
  `openspec/changes/deliver-production-liteha-closure/tasks.md` to close the
  blockers.
