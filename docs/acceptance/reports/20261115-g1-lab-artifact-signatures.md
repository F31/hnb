# 2026-11-15 G1 lab artifact signatures

## Scope

Signed the clean candidate Chart, candidate lock and SBOM manifest with a local
RSA key and verified the signatures. This is a signing-mechanics drill, not a
trusted production signing identity.

- Key: `/root/hnb-cloud/keys/lab-release-signing.key` (RSA 3072, mode 0600)
- Public key: `/root/hnb-cloud/evidence/signatures-0.1.10/signing-public.pem`
- Artifacts:
  - `hnb-0.1.10-clean.tgz`
  - `release.lock-0.1.10-clean-candidate.yaml`
  - `sbom-manifest.json`
- Signature hashes:
  - chart: `2586cfb8…`
  - lock: `2a64ba88…`
  - SBOM: `4941be48…`

## Command

```bash
scripts/production/sign-release-artifacts.sh \
  /root/hnb-cloud/keys/lab-release-signing.key \
  /root/hnb-cloud/evidence/signatures-0.1.10 \
  hnb-0.1.10-clean.tgz release.lock-0.1.10-clean-candidate.yaml sbom-manifest.json
```

The script uses `openssl dgst -sha256 -sign` and immediately verifies with the
public key. All three signatures verified.

## Blocker

No trusted production signing identity, key custody/HSM, transparency log,
provenance attestation or CVE gate. CVE DB download still fails in the lab.
This cannot be used as a production release signature.

## Limits

- Local RSA key is not a hardware-backed or enterprise signing identity.
- Candidate artifacts only; no formal Harbor HA source or non-implementer
  verification.
- No signature revocation/rotation test.
