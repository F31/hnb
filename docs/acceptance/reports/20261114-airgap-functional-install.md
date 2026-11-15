# 2026-11-14 host-egress-blocked functional install

## Scope

Installed the local bundle/Chart into a fresh kind cluster while the node's
**host OUTPUT egress** to public addresses was blocked. Internal Harbor and the
Kubernetes/pod/service CIDRs remained reachable. This is an air-gap-like
functional test, not a certified restricted-network installation.

- Cluster: `hnb-airgap`, Kubernetes v1.36.1, Debian 13 node
- Install run: `03e665bfa1018e8bdb6028062b6e004c`
- Internal registry base: `harbor.hnb.local/hnb-offline`
- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`

## Egress block

Node OUTPUT rules allowed loopback, established/related, `172.20.0.0/16`,
`10.244.0.0/16`, `10.96.0.0/12`, then dropped everything else.

- `curl https://1.1.1.1` timed out; public DNS failed.
- `curl -k https://172.20.0.3:8443/` returned 200.
- `crictl pull` of a locked image from `harbor.hnb.local/hnb-offline` succeeded.
- Reproducer: `scripts/lab/block-kind-public-egress.sh hnb-airgap-control-plane`.

## Install

```bash
hnbctl install -f deployment-airgap.yaml \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --execute --functional-test \
  --chart-package hnb-0.1.10.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations \
  --workload statefulset/postgresql --workload statefulset/nats
```

Result:

- `executionAuthorized=true`, `functionalTest=true`,
  `productionAuthorized=false`
- phases: planning, platform-release, platform-verified,
  database-migration all succeeded
- migration ledgers: 108/107/107
- 19/19 pods Running after explicit host-cluster agent onboarding
- all 19 running images are `harbor.hnb.local/hnb-offline/*`; no source
  `harbor.hnb.local/hnb/*`, public registry or public chart/OS source
- Portal HTTP 200; admin login and tenant list 200

Evidence SHA-256:

- install plan `3e75f398…`
- run state `4fc4b5b5…`

## Limits

- Only node host OUTPUT was blocked; pod FORWARD egress was not isolated in this
  run. A later run added both host OUTPUT and pod FORWARD isolation; see
  `20261114-airgap-pod-egress-install.md`. Public DNS was not a separate DNAT
  test.
- `hnb-offline` is a second project on the same Harbor instance, not an
  independent registry; Harbor HA/failure isolation is not tested.
- Kind node is Debian 13, not Ubuntu 24.04; `.deb` closure is a separate
  container check.
- `cluster-agent` onboarding was manual/lab-only.
- No production evidence, SBOM/CVE, conformance, upgrade/restore in this run,
  RTO/RPO or production authorization.
