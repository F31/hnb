# Production LiteHA preflight

`scripts/production/preflight-liteha.sh` is a read-only gate for the first
production profile: **LiteHA + in-cluster-ha + air-gap**. It never installs,
mutates, or certifies. A non-zero exit means the environment is not ready for
production evidence.

## Usage

```bash
export KUBECONFIG=/path/to/management-cluster
export HARBOR_URL=https://harbor.example.com
export HNBCTL=./cmd/hnbctl/hnbctl
export HNB_AIRGAP_LOCK=/srv/hnb/release.lock.yaml
export HNB_AIRGAP_BUNDLE=/srv/hnb/bundle.json
export HNB_AIRGAP_CACHE=/srv/hnb/material-cache
./scripts/production/preflight-liteha.sh
```

Fused-3 topology:

```bash
# Every control-plane node must also be a workload host.
kubectl label node <node> hnb.io/workload-host=true
export HNB_TOPOLOGY=fused3
./scripts/production/preflight-liteha.sh
```

For Fused-3, the control-plane NoSchedule taint must be absent (or a complete
toleration policy must be separately proven), and all three hosts must still be
in distinct failure domains. `scripts/production/preflight-liteha-topology-test.sh`
tests the topology-only branch without contacting a cluster.
`HNB_PREFLIGHT_TOPOLOGY_ONLY=1` is available for early topology checks.

3+N single-cluster topology:

```bash
export HNB_TOPOLOGY=ha3n
export HNB_MIN_WORKERS=2   # N>1; extra workers/fusion hosts beyond 3 control planes
./scripts/production/preflight-liteha.sh
```

HA3N accepts dedicated workers or additional `hnb.io/workload-host=true` fusion
hosts. It requires >=3 control planes, >=N additional workload hosts and >=3
failure domains. It does not move PG/NATS/etcd; the three data-plane replicas
remain on the control-plane nodes.

Required checks:

- separated topology: at least 3 control-plane nodes and 3 workers;
- Fused-3 topology: at least 3 control-plane nodes, every control-plane node
  labeled `hnb.io/workload-host=true`, no control-plane NoSchedule taint, and no
  mixed worker count shortcut;
- HA3N topology: at least 3 control-plane nodes and N>1 additional dedicated
  worker or labeled workload-host nodes, still with >=3 failure domains;
- all nodes on Ubuntu 24.04 and amd64 for the current LiteHA candidate;
- at least 3 distinct `topology.kubernetes.io/zone` values;
- CNPG `instances/ready` >= 3/3;
- JetStream `replicas/ready` >= 3/3;
- a default StorageClass and an accepted GatewayClass;
- Harbor reachable through trusted TLS, with >= 2 ready endpoints or an
  externally HA endpoint;
- a verified air-gap bundle/lock/cache closure;
- an available `alert-manager` deployment;
- no lab `provider-bootstrap-refresher`.

## Interpretation

- `FAIL` is a production blocker and must be fixed or explicitly excluded from
  the support matrix.
- `WARN` needs an approved exception before GA.
- `PASS` only proves the checked preconditions. It does not prove HA failover,
  backup/restore, business probes, or offline installation; those require the
  drills in `openspec/changes/deliver-production-liteha-closure/tasks.md`.

## Current lab result

The 2026-11-14 run against the lab management cluster is recorded in
`docs/acceptance/reports/20261114-production-liteha-preflight.md`. It is
**BLOCKED** and must not be used as production evidence.
