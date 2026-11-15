# 2026-11-15 G1 clean-chart candidate re-lock

## Scope

Repinned the Ubuntu candidate lock to the clean Chart archive and rendered it
successfully. This is a candidate re-lock, not a formal release lock.

- Source lock: `release.lock-0.1.10-ubuntu-offline.yaml`
- Clean Chart: `/root/hnb-cloud/hnb-0.1.10-clean.tgz`
- Chart SHA-256: `6c79aa9de95e41c74e81fe7bf244c43478432032ad89a3c98cd9b3dff15cc4c3`
- Candidate output: `/root/hnb-cloud/release.lock-0.1.10-clean-candidate.yaml`
- Render output: `/tmp/clean-chart-rendered.yaml`
- Rendered unique images: 20

## Command

```bash
python3 scripts/production/repin-lock-chart.py \
  --lock release.lock-0.1.10-ubuntu-offline.yaml \
  --chart /root/hnb-cloud/hnb-0.1.10-clean.tgz \
  --output /root/hnb-cloud/release.lock-0.1.10-clean-candidate.yaml

hnbctl render -f deployment-functional.yaml \
  --lock release.lock-0.1.10-clean-candidate.yaml \
  --chart-package /root/hnb-cloud/hnb-0.1.10-clean.tgz \
  --bindings bindings.yaml \
  --output /tmp/clean-chart-rendered.yaml
```

`hnbctl render` succeeded and produced 20 unique images. `hnbctl validate` on
the lab config was blocked by a missing local credential file
(`credential file 0 must exist`), not by the lock/chart.

## Blocker

This is not a formal release:
- no formal Harbor HA source or signed provenance;
- no SBOM/CVE/signature gate;
- no fresh install/upgrade using the clean candidate;
- config validation needs a private credential fixture.

## Limits

- Candidate lock only; `status=candidate`.
- Chart/CLI/image/migration identity is retained from the candidate lock.
- No production evidence.
