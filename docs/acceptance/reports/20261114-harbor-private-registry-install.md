# 2026-11-14 private Harbor TLS/auth functional install

## Scope

Installed from a private Harbor project using a pull-only robot account and a
Kubernetes `imagePullSecret`. This proves the render/installer path works with
authenticated TLS image pulls; it is not Harbor HA or production evidence.

- Cluster: `hnb-harbor-private`, Kubernetes v1.36.1, Debian 13
- Harbor: `https://harbor.hnb.local`, existing trusted TLS
- Project: `hnb-private` (private)
- Robot: `robot$hnb-private+hnb-pull`, pull-only, 365 days
- Pull Secret: `hnb-harbor-pull` (`kubernetes.io/dockerconfigjson`)
- Image base: `harbor.hnb.local/hnb-private`
- Install run: `d35c43511ba0dffe8e61aaa0dc5300b1`

## Implementation

- Added `artifacts.imagePullSecret`, requiring `artifacts.imageRegistry`.
- `RenderLockedChart` injects the named secret into Deployment, StatefulSet,
  DaemonSet, ReplicaSet, Job and CronJob pod templates; existing image pull
  secrets are preserved and duplicates avoided.
- Added a render test proving the secret injection plus private-registry image
  rewrite.
- The tenant config uses `artifacts.mode=offline`, the local bundle, private
  image base and `imagePullSecret=hnb-harbor-pull`.

## Material and auth

- Copied all 20 locked images to the private project by digest.
- `crane manifest` without credentials returned `UNAUTHORIZED` for the private
  project.
- Kubernetes pods pulled all images through `hnb-harbor-pull`; all 19 unique
  running images are `harbor.hnb.local/hnb-private/*`.
- Public host/pod IPv4 egress was blocked during install; Harbor remained
  reachable.

## Install result

- `executionAuthorized=true`, `functionalTest=true`,
  `productionAuthorized=false`
- phases: planning, platform-release, platform-verified,
  database-migration all succeeded
- migration ledgers: 108/107/107
- 19/19 unique workloads Running (one transient duplicate cluster-agent pod
  during rollout); all pods ready
- Portal HTTP 200; admin login and tenant list 200
- no `harbor.hnb.local/hnb/*`, public registry or public chart source reference

Evidence SHA-256:

- install plan `032a76a6…`
- run state `e0787f9f…`

## Limits

- Same Harbor instance/project model; no Harbor HA, replication or independent
  failure domain.
- Pull-only robot and TLS were tested; a later trusted-CA cert probe removed
  `skip_verify`; robot rotation and secret scanning remain unverified.
- Kind node is Debian 13, not Ubuntu 24.04; IPv4-only public block.
- Manual host-cluster agent onboarding.
- No production evidence, SBOM/CVE, conformance, upgrade/rollback/restore,
  RTO/RPO or production authorization.
