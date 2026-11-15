# 2026-11-14 offline functional install (internal Harbor + local bundle)

## Scope

Functional-test only. Public internet remained available, but the install used
only the local bundle, local Chart/migrations and the internal Harbor project
`harbor.hnb.local/hnb-offline`. This is not air-gap certification and not a
production authorization.

- Kind cluster: `hnb-functional`
- Node OS: Debian GNU/Linux 13 (trixie), amd64
- Kubernetes: v1.36.1
- Internal registry base: `harbor.hnb.local/hnb-offline`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`
- Lock: `/root/hnb-cloud/release.lock-0.1.10-ubuntu-offline.yaml`
- Chart: `hnb-0.1.10.tgz`
- Bindings: `/root/hnb-s4-candidate/bindings.yaml`
- Migrations: `/root/hnb-cloud/migrations`
- Install run: `a90e1d8b17bf8494ef59ee263b259403`

## Material

- Created Harbor project `hnb-offline`.
- Copied all 20 locked images from `harbor.hnb.local/hnb/*` to
  `harbor.hnb.local/hnb-offline/*` by manifest digest.
- Verified every copied manifest is resolvable.
- Kind node `crictl pull` succeeded for a locked image through the internal
  registry path.

Rendered release contained 20 unique images, all under
`harbor.hnb.local/hnb-offline/` with locked manifest digests. No source
`harbor.hnb.local/hnb/`, `registry.k8s.io`, `ghcr.io`, `docker.io` or `quay.io`
image reference appeared.

## Install

First attempt exposed a migration race: the platform apply returned before the
PostgreSQL pod was Ready, and the migration port-forward timed out while the
pod was Pending. Added `waitForServiceReady`, which polls service endpoints
before forwarding. A second attempt on the old cluster succeeded; a fresh
kind cluster then succeeded on the **first** install attempt.

Command:

```bash
hnbctl install -f deployment-functional.yaml \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --execute --functional-test \
  --chart-package hnb-0.1.10.tgz \
  --bindings bindings.yaml \
  --migrations-dir migrations \
  --workload statefulset/postgresql --workload statefulset/nats
```

Result:

- `executionAuthorized=true`
- `functionalTest=true`
- `productionAuthorized=false`
- phases: planning, platform-release, platform-verified,
  database-migration all succeeded
- migration ledger counts: platform 108, market 107, artifact 107 (322 total)

## Runtime checks

- 19/19 `hnb-system` pods Running; all images are
  `harbor.hnb.local/hnb-offline/*`.
- Portal returned HTTP 200.
- Admin login returned a token; `GET /api/v1/tenants` returned 200 and the
  default tenant.
- Alert-manager recovered after migrations on its own retry.
- The host `cluster-agent` was not part of the install input token flow. It was
  explicitly enabled and its missing token was filled by seeding a
  `host-cluster` target and minting an onboarding token; the agent then connected
  to the tunnel server. This onboarding step is manual/lab-only.

## Evidence

- Install plan SHA-256:
  `7c155fa172901c0cd58c20bd2750af6509b8a43f7dd0375024006a5f99b6f71c`
- Run state SHA-256:
  `0e6860f6fee5bd552772a40463fefbc84ff61d225525d79bd131ebfae0cacd4f`
- Prior render evidence:
  `docs/acceptance/reports/20261114-offline-functional-render.md`

## Not proven

- Kind node is Debian 13, not Ubuntu 24.04; the Ubuntu `.deb` closure was not
  exercised.
- `hnb-offline` is a second project on the same Harbor instance, not an
  independent registry; Harbor HA/failure isolation is not tested.
- No egress deny/netns/sandbox blocked public network.
- No offline upgrade, rollback, restore executor or disaster-recovery drill.
- No non-implementer clean install, SBOM/CVE gate, conformance or production
  certificate.
