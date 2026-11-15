# 2026-11-14 host + pod egress-blocked functional install

## Scope

Fresh kind install with IPv4 host OUTPUT and pod FORWARD egress blocked to
public addresses. Internal Harbor and cluster CIDRs remained reachable. This is
the strongest air-gap-like functional install performed so far; it is not a
production or independent-registry certificate.

- Cluster: `hnb-airgap-pod`, Kubernetes v1.36.1, Debian 13 node
- Install run: `22a7bf57c1683f18f8bfbef1fd39147e`
- Registry base: `harbor.hnb.local/hnb-offline`
- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`

## Egress isolation

Allowed IPv4 host OUTPUT to loopback, established/related, `172.20.0.0/16`,
`10.244.0.0/16`, `10.96.0.0/12`, then dropped the rest. Allowed pod FORWARD to
pod/pod, Harbor `172.20.0.0/16`, service `10.96.0.0/12`, established/related,
then dropped other pod traffic.

Probe pod using a locked postgres image:

```text
1.1.1.1:443:blocked
172.20.0.3:8443:open
10.96.0.1:443:open
```

Host-level checks:

- `curl https://1.1.1.1` timed out.
- `curl -k https://172.20.0.3:8443/` returned 200.
- `crictl pull` of a locked image from `harbor.hnb.local/hnb-offline` succeeded.
- Reproducer: `scripts/lab/block-kind-public-egress.sh hnb-airgap-pod-control-plane`.

## Install

Installed after both egress blocks were in place:

```bash
hnbctl install -f deployment-airgap-pod.yaml \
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
- 19/19 pods Running after manual host-cluster agent onboarding
- all 19 running images are `harbor.hnb.local/hnb-offline/*`; no source
  `harbor.hnb.local/hnb/*` or public registry reference
- Portal HTTP 200; admin login and tenant list 200

Evidence SHA-256:

- install plan `03cf7af9…`
- run state `6592c7a6…`

## Limits

- Blocks IPv4 only; IPv6 public egress was not independently blocked/tested.
- `hnb-offline` is a second project on the same Harbor instance, not an
  independent registry or Harbor HA failure-domain test.
- Kind node is Debian 13, not Ubuntu 24.04; `.deb` closure is separate.
- `cluster-agent` onboarding was manual/lab-only.
- No production evidence, SBOM/CVE, conformance, upgrade/rollback/restore in
  this run, RTO/RPO or production authorization.
