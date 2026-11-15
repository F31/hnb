# 2026-11-14 LiteHA air-gap material preparation attempt

## Scope

Attempted to turn the lab `release.lock-0.1.10` into a verified offline
material cache and bundle for the production preflight. This is **not** an
offline installation or production certification.

- Built `hnbctl` from the working tree (`0.2.0 candidate`).
- Corrected a lab-only lock copy for the postgresql manifest identity.
- Prepared offline material from the trusted Harbor and local release package.

## Findings

1. `release.lock-0.1.10.yaml` recorded the postgresql **index** digest as
   `manifestDigest`. The lock must record the selected `linux/amd64` manifest
   (`sha256:c6ad138b…`), otherwise prepare fails closed.
2. The lab release directory contains multiple `hnbctl` binaries. The lock
   expects `hnbctl-ha` (`sha256:87ce5fe3…`), while `/root/hnb-cloud/hnbctl` is
   `sha256:7d00b73d…`; prepare correctly rejected the wrong binary.
3. Migration material is namespaced by owner. The old prepare path passed only
   the basename, so duplicate `001_*.sql` names could resolve to the wrong
   owner. Fixed in `cmd/hnbctl/internal/toolkit/prepare.go` with safe
   `owner/name` resolution and traversal rejection; tests added.
4. After these corrections, `prepare` verified **443 artifacts / 406,961,977
   bytes** into the private cache (389 MiB).
5. `bundle prepare` correctly failed closed:

```text
TARGET_ACTION_UNSUPPORTED: BUNDLE_CLOSURE_INCOMPLETE:
release lock is missing: pause sandbox image, ubuntu-24.04/amd64 OS
dependency index, rocky-10.1/amd64 OS dependency index
```

## Follow-up: Ubuntu-only candidate bundle

After the initial fail-closed result, a **Ubuntu 24.04/amd64-only candidate**
was staged. This is narrower than the original Ubuntu/Rocky lock and does not
certify Rocky.

- Staged 117 real `.deb` packages (183 MiB) from the Ubuntu 24.04 and
  `pkgs.k8s.io` v1.36 channels; `kubeadm/kubelet/kubectl` are 1.36.6.
- Generated index `ubuntu-24.04-amd64.index.json`
  (`sha256:2d49fa272a50e0ed2313b6dcbcfc5d06b2e7be769c9f61ff32b8a9f414224c48`)
  with a reproducible `scripts/production/index-ubuntu-debs.py`. Every staged
  package is declared as a root and no dependency edges are emitted; this is
  conservative for material presence, not an apt dependency proof.
- Pinned `registry.k8s.io/pause:3.10` at the amd64 manifest digest
  `sha256:7c38f24774e3cbd906d2d33c38354ccf787635581c122965132c9bd309754d4a`;
  allowed the verified CDN redirect origins in the candidate lock.
- `prepare` completed with **549 MiB** of verified material.
- `bundle prepare` completed: `bundle-922e67f2940d54a2`.
- `bundle verify` returned `complete=true`, `offlineInstallCertified=false`.
- `bundle import` completed (550 MiB) and the imported lock/manifest verified
  again with `complete=true`.

This is a real local material closure for the Ubuntu-only candidate, **not** an
offline install. The candidate lock lives outside the repository at
`/root/hnb-cloud/release.lock-0.1.10-ubuntu-offline.yaml`. SBOM, conformance,
Rocky support, restricted-network install/upgrade/restore and production
certification remain open.

## Result

`partial` — an Ubuntu-only candidate bundle is verified/imported, but no
offline installation or production certification exists. Rocky 10.1/amd64,
SBOM, conformance, restricted-network install/upgrade/restore and the 3 AZ
production environment remain open.

Do not claim air-gap readiness. The next step is to run the verified imported
bundle in a restricted-network installer environment, then repeat the material
and installation gates for any remaining supported OS.
