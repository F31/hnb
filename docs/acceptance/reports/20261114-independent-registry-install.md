# 2026-11-14 independent-registry functional install

## Scope

Installed from a separate local Docker registry with the source Harbor blocked.
This proves the rendered release and image content do not depend on
`harbor.hnb.local/hnb`; it is not a Harbor HA/independent-Harbor test.

- Cluster: `hnb-independent`, Kubernetes v1.36.1, Debian 13 node
- Registry: `registry:2` container `hnb-registry`, `172.20.0.12:5000`, plain HTTP
- Image base: `172.20.0.12:5000/hnb`
- Install run: `9d6ab44a35b8eea3b4295d237144f6ba`
- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`

## Material isolation

- Copied all 20 locked images by manifest digest from the source Harbor to the
  local registry (374 MiB).
- Verified every destination manifest resolves.
- Kind node containerd `hosts.toml` points `172.20.0.12:5000` at plain HTTP.
- Blocked IPv4 host OUTPUT and pod FORWARD to public addresses; additionally
  dropped traffic to the source Harbor `172.20.0.3`.
- Pod probe results:

```text
1.1.1.1:443:blocked
172.20.0.3:8443:blocked
172.20.0.12:5000:open
10.96.0.1:443:open
```

## Install

```bash
hnbctl install -f deployment-independent.yaml \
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
- all 19 running images are `172.20.0.12:5000/hnb/*`; no source Harbor,
  `registry.k8s.io`, `ghcr.io`, `docker.io` or `quay.io` reference
- Portal HTTP 200; admin login and tenant list 200

Evidence SHA-256:

- install plan `d40de75d…`
- run state `363fe9b9…`

## Limits

- The independent registry is `registry:2`, not Harbor; no Harbor project,
  replication, TLS, authentication, HA or failure-domain behavior was tested.
- Registry is on the same Docker host and kind network; it is not a separate
  failure domain.
- Plain HTTP with containerd host override; lab-only trust configuration.
- IPv4 only; kind node is Debian 13, not Ubuntu 24.04.
- `cluster-agent` onboarding was manual; no production evidence, SBOM/CVE,
  conformance, upgrade/rollback/restore, RTO/RPO or production authorization.
