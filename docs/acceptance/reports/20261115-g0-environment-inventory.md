# 2026-11-15 G0 environment and topology inventory

## Scope

Read-only inventory of the current management cluster for the
`close-production-lifecycle-gaps` G0 gate. This is a **blocked** production
inventory, not an HA/DR or production certificate.

- Kubeconfig: `/root/hnb-cloud/kubeconfig`
- Context: `kubernetes-admin@kubernetes`
- Preflight command: `scripts/production/preflight-liteha.sh`
- Preflight log: `/tmp/preflight-cloud-20261115.txt`

## Observed

| Item | Observation | G0 status |
|---|---|---|
| control-plane | 3 Ubuntu 24.04/amd64 nodes | PASS |
| workers | 0 | FAIL (requires >=3) |
| zones | 1 | FAIL (3 hosts in one zone) |
| CNPG | 3/3 ready | PASS |
| JetStream | 3/3 ready | PASS |
| default StorageClass | none (`hlvm-b` exists but not default) | FAIL |
| accepted GatewayClass | none observed | FAIL |
| Harbor | lab endpoint reachable with CA; in-cluster endpoint count 1 | FAIL (HA >=2) |
| air-gap bundle | Ubuntu candidate closure verified | PASS (functional material only) |
| alert-manager | 1 available | PASS |
| provider bootstrap | `provider-bootstrap-refresher` deployed | FAIL (lab secret refresh) |

Preflight summary: **failures=6**, result `BLOCKED`.

## G0 blockers

1. No 3 independent AZ; current 3 control-plane hosts share one zone.
2. No worker nodes.
3. No default StorageClass.
4. No accepted GatewayClass.
5. Harbor has only one ready endpoint.
6. `provider-bootstrap-refresher` still deployed.
7. No production Ubuntu host install or Harbor HA backing evidence.

## Limits

- Harbor was evaluated through the local lab endpoint with a local CA; this does
  not prove cloud-node path, trusted DNS or Harbor HA.
- The air-gap bundle is an Ubuntu-only candidate, not a formal production
  release bundle.
- `alert-manager` availability does not prove alert rules, SLO or on-call closure.
