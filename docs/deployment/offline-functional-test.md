# Offline functional test with internal Harbor + local bundle

This route proves the installer can run with local material and an internal
registry while public internet remains available. It is **not** air-gap or
production certification.

Output invariants:

- `functionalTest=true`
- `productionAuthorized=false`
- `offlineInstallCertified=false`

## Configuration

```yaml
spec:
  mode: existing
  profile: LiteHA
  artifacts:
    mode: offline
    bundlePath: /var/lib/hnb/material-cache/bundle.json
    imageRegistry: harbor.internal/hnb-offline
    imagePullSecret: hnb-harbor-pull   # optional, private registry
```

`imageRegistry` is a registry/repository base, not a URL: no scheme, tag or
digest. Every locked image is rewritten to
`<imageRegistry>/<lock-image-name>@<locked-manifest-digest>`. The source
registry must not appear in rendered manifests. `imagePullSecret`, when set,
requires `imageRegistry` and is injected into every rendered workload pod
template.

## Preparation (online allowed)

```bash
# Copy locked images to the internal registry (online preparation only).
crane copy harbor.hnb.local/hnb/apiserver@sha256:... \
  harbor.internal/hnb-offline/apiserver@sha256:...

# Build/import local material.
hnbctl prepare -f hnb.yaml --lock release.lock.yaml --cache-dir /var/lib/hnb/cache
hnbctl bundle prepare/verify/import ...

# Persist the verified import beside its blobs.
hnbctl bundle verify --lock release.lock.yaml \
  --cache-dir /var/lib/hnb/material-cache \
  --manifest /var/lib/hnb/material-cache/bundle.json
```

## Execution

Use `--functional-test`. It requires `artifacts.mode=offline`, a complete
verified bundle, `artifacts.imageRegistry`, local Chart, bindings and migrations.

```bash
hnbctl install -f hnb.yaml --execute --functional-test \
  --chart-package /var/lib/hnb/material-cache/hnb-0.1.10.tgz \
  --bindings bindings-internal.yaml \
  --migrations-dir /var/lib/hnb/material-cache/migrations \
  --runs-dir /var/lib/hnb/runs
```

The install gate still refuses the production route for LiteHA/offline until
delivery evidence exists. `--functional-test` is an explicit non-production
execution path; it is not an evidence bypass.

## No-public-dependency check

Run the install in an isolated network namespace that routes only to the
internal registry, Kubernetes API and DNS. Keep the host's public SSH connection
outside the namespace. Record network probes and `kubectl get pods -o jsonpath`
image sources. Any public registry, chart repository or OS download is a test
failure even though internet is available.

The lab reproducer blocks node host IPv4 OUTPUT and pod IPv4 FORWARD to public
addresses while allowing internal Harbor and cluster CIDRs:

```bash
scripts/lab/block-kind-public-egress.sh <kind-node-container>
```

## Verified functional runs

- Install (Harbor): run `a90e1d8b…`; 19/19 pods, migration ledgers
  108/107/107, Portal/API 200. See
  `docs/acceptance/reports/20261114-offline-functional-install.md`.
- Synthetic upgrade `0.1.10 -> 0.1.11`: run `716e85d2…`; 19/19, ledgers
  unchanged. See `docs/acceptance/reports/20261114-offline-functional-upgrade.md`.
- Reversible rollback to `0.1.10`: run `61579a47…`, 19/19. See
  `docs/acceptance/reports/20261114-offline-functional-rollback.md`.
- Host + pod IPv4 egress-blocked install: run `22a7bf57…`, 19/19, all images
  internal. See `docs/acceptance/reports/20261114-airgap-pod-egress-install.md`.
- Independent `registry:2` install with source Harbor blocked: run
  `9d6ab44a…`, 19/19, all images from the local registry. See
  `docs/acceptance/reports/20261114-independent-registry-install.md`.
- Private Harbor project with TLS and pull-only robot: `imagePullSecret`
  injection, anonymous pull UNAUTHORIZED, run `d35c4351…`, 19/19 unique
  workloads. A follow-up replaced the server cert with SAN `172.20.0.3` and
  verified a kubelet pull with CA trust (no `skip_verify`). See
  `docs/acceptance/reports/20261114-harbor-private-registry-install.md` and
  `docs/acceptance/reports/20261114-harbor-trusted-tls.md`.

## Upgrade and rollback

The target lock/bundle must be imported and target images copied to the same
internal registry before the maintenance window. `RenderLockedChart` applies the
same `imageRegistry` rewrite to the target profile. Same-profile patch upgrades
do not require a profile path. Rollback is functional-test only and is refused
for irreversible migrations or re-backing. See
`docs/acceptance/reports/20261114-offline-functional-upgrade.md` and
`docs/acceptance/reports/20261114-offline-functional-rollback.md`.

## Restore

`recovery restore` implements a functional restore for an existing cluster:

- `recovery verify` for read-only local input checks.
- `recovery restore` verifies a `functional-restore/v1` manifest and target
  cluster UID, then restores PostgreSQL, optionally JetStream and the
  identity/KMS/TLS/provider/admin Secret set.
- `scope=postgresql-only` or `scope=full`; execution requires
  `--execute --functional-test --yes`.
- Output is `functionalTest=true`, `productionAuthorized=false`.

See `docs/acceptance/reports/20261114-functional-postgresql-restore.md` and
`docs/acceptance/reports/20261114-full-functional-restore.md`. External KMS/HSM,
object storage, cross-site recovery and production RTO/RPO remain unproven.

## RTO/RPO drill

`recovery restore` accepts `--rto-budget`, `--rpo-budget` and
`--last-write-at`. A controlled PostgreSQL drill achieved RTO 33s and RPO 24s
within 10m budgets. See `docs/acceptance/reports/20261114-rto-rpo-drill.md`.
RPO is marker/operator derived, not production acknowledgement accounting.

## Ubuntu `.deb` closure

`make production-deb-closure DEB_DIR=<source-dir>` installs the staged `.deb`
set in a fresh `ubuntu:24.04` container with `--network none`. The 2026-11-14
run installed all 117 packages with `dpkg_exit:0`, `dpkg --audit` clean, and
kubeadm/kubelet/kubectl 1.36.6, containerd 2.2.1 and crictl 1.36.0 available.
This is a package-closure check, not a real Ubuntu host/kubeadm/kernel test.
See `docs/acceptance/reports/20261114-ubuntu-deb-closure.md`.
