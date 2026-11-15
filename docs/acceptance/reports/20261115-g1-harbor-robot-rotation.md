# 2026-11-15 G1 Harbor robot rotation and revocation drill

## Scope

Exercised pull-only Harbor robot rotation, Kubernetes pull-secret update and
revocation on the lab Harbor. This is a functional credential drill, not an
external KMS/Secret manager or production HA certificate.

## Setup

- Harbor: `https://harbor.hnb.local` / `172.20.0.3:8443`, trusted lab CA
- Project: `hnb-private`
- Robot A: `robot$hnb-private+hnb-rotate-a` (id 25)
- Robot B: `robot$hnb-private+hnb-rotate-b` (id 26)
- Both: project-scope repository pull only, 30-day duration
- Test image: `harbor.hnb.local/hnb-private/postgresql@sha256:c6ad...`
- Test workload: `hnb-functional` pod with `imagePullSecrets` and
  `imagePullPolicy: Always`

## Result

- Robot A pull secret: pod pulled image in 328ms.
- Created robot B; deleted robot A (`DELETE /robots/25`, HTTP 200); updated the
  pod secret to B.
- Robot B pull secret: pod pulled image in 111ms.
- Retained robot A secret then forced a pod pull: `ErrImagePull` /
  `ImagePullBackOff`, kubelet received `401 Unauthorized` for the private
  manifest; revoked credential fail-closed.

## Certificate rotation context

The Harbor server certificate was previously replaced with a SAN covering
`172.20.0.3` and nginx restarted; containerd uses the mounted CA without
`skip_verify`. There is still no automated certificate expiry check or
zero-downtime rotation/reload procedure.

## Limits

- Single lab Harbor endpoint; no Harbor HA or second instance.
- Robot rotation is a manual API drill; no external Secret/KMS integration,
  agent credential rotation, or rotation audit webhook.
- Certificate rotation was manual; expiry fail-closed/automated rotation is not
  proven.
- No production evidence.
