# 2026-11-15 G1 registry reference inventory

## Scope

Verified that every image digest in the candidate release lock is resolvable in
the replicated registry. This is a pre-GC reference inventory, not a GC
execution or Harbor HA certificate.

- Lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Registry: `172.20.0.12:5000/hnb-replicated`
- Images: 20
- Missing manifests: 0
- Script: `scripts/production/verify-locked-image-refs.sh`

## Command

```bash
scripts/production/verify-locked-image-refs.sh \
  release.lock-0.1.10-ubuntu-offline.yaml \
  172.20.0.12:5000/hnb-replicated
```

All 20 locked manifests resolved by digest. The script also unsets proxy
variables because the lab host proxy intercepts local registry requests.

## GC attempt

All 20 locked digests were tagged `lock-0.1.10` in the replicated registry before
GC. `registry garbage-collect --delete-untagged` failed while marking
`hnb/alert-manager` (`failed to retrieve tags unknown repository`), so the GC
aborted. A post-attempt scan still resolved all 20 locked digests (`missing=0`),
but this is not a successful post-GC proof.

## Blocker

No successful GC execution, no post-GC proof that referenced digests survive
GC, no source-Harbor HA target, and no retention/reference-protection
configuration review.

## Limits

- Candidate replicated registry, not a formal Harbor HA registry.
- Pre-GC inventory only.
- No tag/deletion/retention policy or concurrent push/GC test.
