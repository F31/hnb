# 2026-11-14 replicated-registry failover install

## Scope

Installed a fresh cluster from the **replicated** independent registry
`hnb-replicated` while the source Harbor endpoint was blocked at the node host
and pod layers. This proves the replicated artifact set is usable when the
source Harbor is unavailable. It is not Harbor HA or endpoint failover.

- Cluster: `hnb-repl-failover`, Kubernetes v1.36.1, Debian 13
- Source Harbor: `harbor.hnb.local:8443` (`172.20.0.3`), blocked
- Replicated registry: `172.20.0.12:5000/hnb-replicated` (`registry:2`)
- Replication source: manual Harbor policy execution `23`, `Succeed 20/20`
- Install run: `8662298441e9ea0d1e2f27fc98bf763f`
- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`

## Preconditions

- Harbor replication had already copied all 20 images from private project
  `hnb-private` to `hnb-replicated`; every destination manifest resolved at the
  locked digest.
- The failover cluster blocked public IPv4 and the source Harbor `172.20.0.3`;
  `172.20.0.12:5000/hnb-replicated` remained reachable.
- `crictl pull` of a replicated apiserver image succeeded before install.

## Install

```bash
hnbctl install -f deployment-repl-failover.yaml \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --execute --functional-test \
  --chart-package hnb-0.1.10.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations
```

Result:

- `executionAuthorized=true`, `functionalTest=true`,
  `productionAuthorized=false`
- phases: planning, platform-release, platform-verified,
  database-migration all succeeded
- migration ledgers: 108/107/107
- 19/19 pods Running after manual host-cluster agent onboarding
- all 19 running images are `172.20.0.12:5000/hnb-replicated/*`; no source
  Harbor, public registry or chart source reference
- Portal HTTP 200; admin login and tenant list 200

A first attempt with `--workload statefulset/postgresql --workload
statefulset/nats` timed out in `platform-verified`; the retry without explicit
workload waits succeeded. The migration path already waits for database service
endpoints. This is a lab-retry note, not a production readiness claim.

Evidence SHA-256:

- install plan `12f7399a…`
- run state `1b644375…`

## Limits

- Source Harbor was network-blocked, not stopped/crashed; no endpoint failover
  or DNS takeover.
- Replicated registry is `registry:2` on the same Docker host, not a second
  Harbor or a separate failure domain.
- No Harbor shared DB/Redis/registry HA, no replication retry/failure injection.
- Kind node is Debian 13, not Ubuntu 24.04; IPv4-only isolation.
- Manual agent onboarding; no production evidence or non-implementer install.
