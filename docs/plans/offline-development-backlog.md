
## 2026-11-28 consolidation

- Go suites pass for apiserver, platform-api, app-market, lifecycle provider,
  retained-volume provider, cluster-agent, hnbctl, and shared `pkg/*` modules.
- Resource UI: 17 test files / 84 tests pass; typecheck and build pass.
- Topology preflight shell tests, provider-manifest contract/bootstrap tests pass.
- Chart suite: 32/32 pass after fixing probe-test scope, karmada Secret mode/
  fsGroup inheritance, and the retained-volume provider chart security context.
- Still blocked on real cloud access: 3 AZ/5-node HA3N, live Cilium, Harbor,
  monitoring, backup/restore, and 60s/72h E2E.

# Offline development backlog

- Date: 2026-11-27
- Scope: work that can be implemented and tested without real cloud hosts or 3 AZ
- Real-environment tasks are explicitly excluded

## Completed in this offline wave

- [x] Fused-3 preflight (`HNB_TOPOLOGY=fused3`)
- [x] HA3N preflight (`HNB_TOPOLOGY=ha3n`, `HNB_MIN_WORKERS=N`)
- [x] Offline fake-kubectl topology tests
- [x] Read-only deployment topology page
- [x] Node read model exposes zone/workloadHost/fused
- [x] Console information architecture migration 113

## Next offline tasks

### Foundation / topology

- [x] TopologySpec persistence (draft GET/PUT with optimistic specVersion)
- [x] Topology plan/action API (read-only)
- [x] Topology apply spec + operation binding (manual AddNodes submission)
- [x] Topology preflight API used by the page (read-only checks from node read model)
- [x] Add-worker entry from topology plan (reuses AddNodeDrawer)
- [x] Complete Add-worker wizard with taints and spec/operation binding
- [x] Add-worker node labels/zones and kubeadm --node-labels
- [ ] Placement policy editor for control-plane taint/tolerations
- [x] Management-fleet read model + UI
- [x] Management-fleet deployment profile (candidate; external PG/NATS; evidence blocked)

### Cluster / node

- [x] Node Pod count + ephemeral storage + zone/workloadHost/fused read model
- [x] Node physical disk/NIC inventory via Prometheus node_exporter (requires central labels)
- [x] Drain/PDB preflight via cluster-agent tunnel + UI
- [x] Node maintenance policy persistence + UI (serial-only)
- [x] Add/remove/replace node dry-run plan + offline tests
- [x] Rolling upgrade plan/dry-run API + UI + offline tests (no execution)

### Network

- [x] ClusterwidePolicy apply/delete Intent/provider/BFF (Cilium CRD)
- [x] ClusterwidePolicy Portal inventory/apply/delete
- [x] ClusterwidePolicy policy trace BFF/UI
- [ ] Live Cilium CCNP/policy-trace E2E path
- [ ] Policy trace read-only API/UI
- [x] CNI health timestamp update (`last_health_at`)
- [ ] CNI provider conformance record and health phase tests
- [ ] External backend HTTP probe design/local tests

### Storage

- [x] Snapshot ReadyToUse wait with timeout/error semantics
- [x] Retained-volume manual-release preflight (BFF dry-run)
- [x] Dedicated retained-volume provider (manualRelease; sanitize fail-closed)
- [x] Retained-volume sanitize safety model (fail closed)
- [ ] PV NFS source expansion only with explicit tests

### Backup / recovery

- [x] Backup policy/task/repository/restore read model + cluster-scoped BFF/UI
- [x] Backup plan/dry-run for etcd/PG/NATS/Harbor (plan only, no execution)
- [x] Restore plan and verification model (dry-run, no execution)
- [ ] Offline job/plan tests

### Observability / support

- [x] Prometheus/Alertmanager/Grafana/Loki deployment values and ServiceMonitor manifests
- [ ] Real Prometheus/Alertmanager/Grafana/Loki deployment and retention/query validation
- [x] Default node/PVC/disk/PG Prometheus alerts
- [x] Support bundle HTTPS transfer, checksum, retention/expiry metadata
- [ ] Diagnostics fact retention and redaction tests

### Harbor / app market

- [x] Unified image/package/Helm OCI metadata view + validation
- [x] Release publish/promote/yank and draft-only immutable tests
- [x] Harbor tenant/project/robot isolation mapping + tests
- [x] Market install/upgrade/uninstall dry-run API + tests

### Release / provider

- [x] Provider manifest multi-action conformance evidence merge
- [x] Provider manifest action bootstrap/diff
- [x] Provider token renewal source (staged Secret refresh sidecar)
- [x] Contract tests for provider manifest vs compatibility matrix
- [x] Release lock topology declarations + config compatibility gate

## P1 (after foundation)

- HPA/VPA/KEDA
- GitOps/CI-CD
- Canary/blue-green
- Fleet app release
- Edge offline cache
- AI/data services
