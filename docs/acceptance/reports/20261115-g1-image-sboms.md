# 2026-11-15 G1 candidate image SBOMs

## Scope

Generated SPDX SBOMs for all 20 images in the candidate release lock using
Anchore Syft against the replicated local registry. This is candidate evidence;
the images are from `hnb-replicated`, not the formal Harbor HA source.

- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Registry base: `172.20.0.12:5000/hnb-replicated`
- Tool: `anchore/syft:latest`
- Output: `/root/hnb-cloud/evidence/sbom-0.1.10`
- SBOM manifest SHA-256: `7fe9b2abec38138090684bcd9e9cb1ccfe39df9dd1cd1ef747dbcd5576a2f60b`
- Images: 20; total SBOM bytes: 10,516,891; packages: 1,088 (min 2, max 226 per image)

Each SBOM is `spdx-json` and `sbom-manifest.json` records file, SHA-256, package
count and size for every image.

## Command

```bash
bash scripts/production/generate-image-sboms.sh \
  release.lock-0.1.10-ubuntu-offline.yaml \
  172.20.0.12:5000/hnb-replicated \
  /root/hnb-cloud/evidence/sbom-0.1.10
```

## Blocker

CVE matching and signatures/provenance are still blocked:
`anchore/grype` could not download its vulnerability DB (`unexpected EOF`) in
this lab. No image/Chart/CLI signature was produced. SBOMs are not a formal
release artifact until the formal lock, Harbor HA source, CVE gate and signing
identity are available.

## Limits

- Candidate registry and candidate lock, not formal release assets.
- Syft Go binary warnings may affect package matching; SBOMs must be regenerated
  with the approved tool/flags for production.
- No CVE waiver, license policy, signature or provenance review.
