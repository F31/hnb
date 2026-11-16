# 2026-11-15 G0 preflight recalibration

## Scope

Cloud `host-cluster` (3 control-plane, 1 zone). This report records two G0
prerequisites that were made real; it does not close G0.

## Default StorageClass

```text
name: hlvm-b
uid: 36eef37a-cdea-4cea-9899-e7c6649296f7
provisioner: topolvm.io
volumeBindingMode: WaitForFirstConsumer
allowVolumeExpansion: true
annotation: storageclass.kubernetes.io/is-default-class=true
```

Verified with `kubectl get storageclass` and the LiteHA preflight.

## Accepted GatewayClass

```text
name: traefik
uid: ef2f143b-dfd4-40ce-9773-f800306eb2e6
controller: traefik.io/gateway-controller
Accepted: True
```

The preflight GatewayClass check was corrected to evaluate the nested
`status.conditions` value with a Go template. It previously reported a false
failure against an accepted class.

## Current preflight

```text
summary: failures=5 warnings=0
result: BLOCKED
```

Passing:

- 3 control-plane;
- Ubuntu 24.04 / amd64;
- default StorageClass `hlvm-b`;
- accepted GatewayClass `traefik`;
- CNPG 3/3;
- JetStream 3/3;
- alert-manager available.

Remaining failures:

1. 0 worker nodes (requires >=3).
2. 1 failure domain (requires 3 zones).
3. Harbor URL not provided / no trusted TLS or HA proof.
4. air-gap bundle/lock/cache not provided.
5. `provider-bootstrap-refresher` still deployed.

## Limitations

- This is functional/lab evidence for two prerequisites, not production evidence.
- The cluster is still single-zone, control-plane-only and not LiteHA production-ready.
- Harbor remains a temporary single endpoint.
