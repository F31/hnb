# 2026-11-15 G1 release chart and bundle hygiene

## Scope

Prepared a clean candidate Chart package from `deploy/charts/hnb` with the
release `.helmignore`, and re-verified the Ubuntu candidate bundle. This is G1
material preparation; it does not certify a formal release.

- Chart output: `/root/hnb-cloud/hnb-0.1.10-clean.tgz`
- Entries: 168
- SHA-256: `6c79aa9de95e41c74e81fe7bf244c43478432032ad89a3c98cd9b3dff15cc4c3`
- Old package: `/root/hnb-cloud/hnb-0.1.10.tgz` contains 171 entries including
  `hnb/__pycache__` and chart-local test files.
- Bundle verify: `bundle-922e67f2940d54a2`, `complete=true`,
  `offlineInstallCertified=false`.

## Commands

```bash
HNB_RELEASE_CHART_OUT=/root/hnb-cloud/hnb-0.1.10-clean.tgz \
  scripts/production/check-release-hygiene.sh

scripts/production/check-release-forbidden-paths.sh \
  /root/hnb-cloud/hnb-0.1.10-clean.tgz

hnbctl bundle verify \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --cache-dir /root/hnb-cloud/airgap-0.1.10/import \
  --manifest /root/hnb-cloud/airgap-0.1.10/import/bundle.json
```

## Result

- Clean chart has no `__pycache__`, `.pyc`, test scripts, VCS or editor files.
- Release-marker scan passes for the clean chart.
- Ubuntu candidate bundle still verifies complete; `offlineInstallCertified=false`.

## Blocker

The clean chart digest (`6c79aa…`) does **not** match the existing
`release.lock-0.1.10-ubuntu-offline.yaml` chart digest (`d74f33…`). A formal
re-lock is required before this clean chart can be used for an install or
upgrade. Formal lock, SBOM/CVE/signature, Harbor HA source and production
evidence remain blocked.

## Limits

- Clean chart is a candidate artifact, not a signed formal release asset.
- Bundle is Ubuntu-only candidate material; no production 3 AZ/air-gap
  certificate.
- The chart package still needs SBOM/CVE/provenance review.
