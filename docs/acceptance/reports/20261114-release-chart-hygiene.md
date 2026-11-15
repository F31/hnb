# 2026-11-14 release chart hygiene

## Scope

Packaging gate for `deploy/charts/hnb` after adding a release `.helmignore`.
This is not a functional, SBOM or air-gap certification.

- Command: `./scripts/production/check-release-hygiene.sh`
- Chart: `hnb-0.1.10.tgz`
- Entries: 168
- Archive SHA-256: `a3cbd3a156a130f7f7d7af86803fb2b74b572c9c8d452a0e132e5b0f81049c38`

## Result

`PASS` — the chart archive contains no `__pycache__`, `.pyc/.pyo`, test
scripts, `.git`, `.DS_Store`, `.swp` or `.tmp` entries. The previously packaged
`__pycache__` from chart-local Python tests was removed and prevented by
`deploy/charts/hnb/.helmignore`.

The archive still requires SBOM/CVE review, signed provenance, functional
install/upgrade and offline evidence before production release.
