# 2026-11-14 offline functional render/preflight

## Scope

Verified that a real LiteHA Chart render can use the local Ubuntu bundle and an
internal registry base while removing source/public image references. This is a
functional-test prerequisite, not an install, air-gap or production certificate.

- Config: `/tmp/hnb-functional-config.yaml`
- Lock: `/root/hnb-cloud/release.lock-0.1.10-ubuntu-offline.yaml`
- Bundle: `/root/hnb-cloud/airgap-0.1.10/import/bundle.json`
- Chart: `hnb-0.1.10.tgz`
- Bindings: `bindings-ha.yaml`
- Image registry base: `harbor.internal/hnb-offline`

## Render

`hnbctl render` succeeded with `installationExecuted=false` and
`stage=full`. Rendered output contains **22 image references / 20 unique
images**, all under `harbor.internal/hnb-offline/` with locked manifest digests.
No `harbor.hnb.local`, `registry.k8s.io`, `ghcr.io`, `docker.io` or `quay.io`
image references were present.

- Rendered SHA-256: `92d4e4874ed6bc07e630523dabe8a377543d4526cedf9e22a6450b912fdb04e8`

## Preflight

`hnbctl preflight` returned `PREFLIGHT_BLOCKED` overall because production
delivery evidence is still missing, but the offline closure check passed:

```text
artifacts.offline-closure pass bundle=bundle-922e67f2940d54a2 entries=580 CHECK_PASSED
delivery.evidence.offline blocked offline delivery lacks dependency closure and no-public-network E2E evidence
```

- Preflight SHA-256: `620a4502fadd1ad12ae07aae4ffe5d75fd3505c1f3b84672e0c59c085c594eb7`

## Follow-up

The install prerequisite was later completed on a clean kind cluster. See
`20261114-offline-functional-install.md`: images were copied to
`harbor.hnb.local/hnb-offline`, the functional install succeeded, and 19/19
pods ran without source/public image references.

Still not proven: Ubuntu `.deb` host compatibility, independent registry
isolation, netns/egress blocking, upgrade/rollback/restore, or production claims.
