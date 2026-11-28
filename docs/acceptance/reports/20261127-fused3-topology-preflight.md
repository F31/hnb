# Fused-3 Topology Preflight Code Slice

- Date: 2026-11-27
- Evidence level: lab/code
- Production authorized: false
- Real cluster E2E: not executed

## Scope

- Added `HNB_TOPOLOGY=fused3` to `scripts/production/preflight-liteha.sh`.
- Fused-3 requires:
  - >=3 control-plane nodes;
  - every control-plane node labeled `hnb.io/workload-host=true`;
  - no mixed dedicated-worker shortcut;
  - no control-plane NoSchedule taint;
  - >=3 distinct failure domains/zones;
  - same Ubuntu 24.04/amd64 baseline as LiteHA.
- Added offline topology-only test script:
  `scripts/production/preflight-liteha-topology-test.sh`.
- Added `HNB_TOPOLOGY=ha3n` with `HNB_MIN_WORKERS` for 3+N single-cluster
  evolution; dedicated workers and extra `hnb.io/workload-host=true` fusion
  hosts are both counted. PG/NATS/etcd remain on the three control-plane nodes.
- Node read model/API/UI now exposes `zone`, `workloadHost` and `fused`; the
  read-only deployment topology page shows fused-node and zone counts.
- cluster-agent now reports Pod count and allocatable ephemeral storage; the node
  list shows Pod count and zone. Physical disk/device and NIC device inventory
  remains unavailable.
- Added `GET /api/v1/resources/clusters/{id}/topology/preflight` and a page
  panel for separated/Fused3/HA3N checks. It evaluates the node read model only;
  control-plane taint, live quorum and PG/NATS state stay `unknown`.
- Added `cluster_topology_specs` migration 114 and draft
  `GET/PUT /topology/spec` with optimistic `specVersion`; the topology page
  saves a draft only, no execution path yet.
- Added read-only `GET /topology/plan` and a plan panel. Add-worker actions
  open the existing AddNodeDrawer; labels/zones, apply and spec/operation
  binding are not automated yet.
- Added `ProfileFused3` as a topology-qualified candidate profile:
  - same capability vector as LiteHA;
  - distinct `topology=fused3` digest;
  - `fused-3.yaml` overlay;
  - evidence matrix status is still `blocked`.

## Validation

```text
preflight topology-only tests  PASS (11 cases)
hnbctl profile/overlay tests   PASS
bash -n preflight              PASS
git diff --check               PASS
```

## Limitations

- No real three-host Fused-3 or HA3N cluster was used.
- No single-host failure, two-host quorum-loss, resource contention, or 3-zone
  evidence exists.
- Fused3 remains blocked in `CurrentEvidence`; rendering an uncertified Fused3
  package is refused.
- Control-plane taint removal and system-reserved/PriorityClass policy must be
  validated in the real environment.
