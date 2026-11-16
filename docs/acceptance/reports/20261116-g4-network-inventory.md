# 2026-11-16 G4 live network inventory and diagnostics

## Scope

- Environment: cloud target `host-cluster` (`00000000-0000-4000-8000-00000000000a`)
- Evidence level: functional / lab
- Production authorization: **false**
- Offline install certification: **false**

## Backend

The apiserver now exposes a read-only BFF:

```text
GET /api/v1/resources/clusters/{id}/network
```

It resolves the target through the existing tunnel proxy fanout and reads:

- Gateway API `gatewayclasses`, `gateways`, `httproutes`;
- `networking.k8s.io/v1/networkpolicies`.

The browser never receives target credentials and does not call the target
directly. Cluster access and the `cluster:read` route policy are enforced by the
apiserver.

The cluster-agent proxy allowlist and observer RBAC were extended with read-only:

```text
gateway.networking.k8s.io/gatewayclasses
gateway.networking.k8s.io/gateways
gateway.networking.k8s.io/httproutes
```

## Observed target state

```text
GatewayClass: traefik, Accepted=True
Gateway:      hnb-app/hnb-gateway, Programmed=True
HTTPRoutes:   3, all Accepted=True and ResolvedRefs=True
NetworkPolicy: 0
```

HTTPRoute conditions are read from `status.parents[].conditions`; they are not
fabricated from a top-level condition. The BFF reports diagnostics instead of
treating missing CRDs as success:

- `GATEWAY_API_UNAVAILABLE` when the Gateway API is missing or unreadable;
- `GATEWAY_CLASS_NOT_ACCEPTED`;
- `GATEWAY_NOT_PROGRAMMED`;
- `HTTPROUTE_NOT_READY`;
- `NO_NETWORK_POLICY`.

## NetworkPolicy preview

A server-side preview endpoint validates typed NetworkPolicy input before any
mutation:

```text
POST /api/v1/resources/clusters/{id}/network-policies:preview
```

It rejects invalid names/labels, unsupported policy types and over-broad peers
without a namespace selector (`OVERBROAD_POLICY`). It returns the normalized
manifest, managed-by label, observation of existing ownership and a SHA-256
digest. It never writes to the target.

Cloud verification:

```text
valid scoped policy      HTTP 200, ownership=none, warnings=[]
peer without namespace   HTTP 422, code=VALIDATION_FAILED, violation=OVERBROAD_POLICY
```

This page covered preview only. Apply/delete were subsequently wired through provider-backed Operations; see `20261116-g4-network-policy-lifecycle.md`.

## Portal

A `网关与策略` tab was added to the resource network page. It shows live
GatewayClass, Gateway, HTTPRoute and NetworkPolicy data, the selected cluster,
observation time and diagnostics. The tab remains behind
`VITE_FEATURE_RESOURCE_NETWORK=true` until the lifecycle slices are complete; it
does not use fixture data.

Real-backend Playwright:

```text
web/e2e/real-network-inventory.spec.ts
1 passed
```

It verifies the selected `host-cluster`, accepted `traefik` GatewayClass,
programmed `hnb-app/hnb-gateway`, all three HTTPRoutes, the empty
NetworkPolicy table and refresh.

## Verification

```text
go test ./cmd/apiserver/internal/handler -run TestBuildNetworkInventory  PASS
plugin-resource typecheck                                               PASS
networkApi unit tests (3)                                               PASS
real network inventory Playwright                                      1 passed
```

## Limitations

- This is inventory and diagnostics only; it does not create/update/roll back
  Gateway or HTTPRoute objects.
- NetworkPolicy apply/delete/preview and over-privilege rejection are not wired
  through a provider-backed Operation yet.
- CNI install/upgrade conformance, DNS/TLS probes and external route/backend
  probes are still missing.
- No lifecycle failure/rollback evidence exists for G4.
- The network page feature flag remains off by default.
