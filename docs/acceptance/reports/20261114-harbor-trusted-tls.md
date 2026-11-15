# 2026-11-14 Harbor trusted TLS + authenticated pull

## Scope

Replaced the lab Harbor server certificate (same CA) with a certificate whose
SAN covers `172.20.0.3`, and verified containerd/kubelet pulls without
`skip_verify`. Combined with the pull-only robot, this proves trusted TLS and
authenticated pulls on the lab Harbor; it is not Harbor HA or a public CA
certificate.

- Harbor: `harbor.hnb.local`, endpoint `172.20.0.3:8443`
- CA: local `hnb-harbor-ca`
- New server SAN: `harbor.hnb.local`, `localhost`, `127.0.0.1`, `172.20.0.3`
- containerd host config: `ca = "/etc/hnb-ca/harbor.crt"` (no `skip_verify`)
- Private project: `hnb-private`
- Pull-only robot: `robot$hnb-private+hnb-pull`

## Changes

- Generated a new server key/certificate signed by the existing lab CA.
- Replaced Harbor's runtime cert at `/data/secret/cert/server.crt` and
  `server.key`, then restarted nginx.
- Changed the kind node `hosts.toml` from `skip_verify = true` to the mounted CA
  path.
- Backed up the previous cert/key and `hosts.toml`.

## Verification

```text
curl --cacert ca.crt https://172.20.0.3:8443/          -> 200
openssl s_client ... -CAfile ca.crt                     -> Verify return code: 0
crictl pull public hnb-offline image                     -> succeeded
kubelet pull private hnb-private/postgresql with pull secret
                                                        -> Pulled in 644ms
```

The private pull ran on the stable functional cluster with a temporary Pod using
`imagePullSecrets: hnb-harbor-pull`, proving both TLS trust and robot auth at
kubelet time. No `skip_verify` was configured on that node.

## Limits

- Single Harbor endpoint; no HA, replication, shared DB/Redis/registry failure
  domain.
- Local CA, not a public/enterprise CA; certificate rotation and robot rotation
  not automated.
- No fresh full install under trusted TLS was repeated after this cert change;
  the private-project install itself predates the trusted-cert probe.
- Kind node is Debian 13, not Ubuntu 24.04.
