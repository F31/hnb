# External identity (OIDC/LDAP/SSO) configuration contract

Status: **contract + functional reference, not a live IdP integration**.
`productionAuthorized=false`. This closes HARD-004 task 4.1 (configuration and
group/role mapping contract). The live login/logout/refresh handshake and tenant
isolation tests are task 4.2 and are **not** claimed here.

## Two different OIDC directions

This repository has two OIDC surfaces that must not be confused:

| Surface | File | Direction |
|---|---|---|
| Platform consumes an external IdP | `deploy/rbac/external-idp-contract.yaml` | IdP → platform login (this doc) |
| Platform is an issuer for Kubernetes | `deploy/rbac/oidc-config-reference.yaml` | platform JWT → kube-apiserver |

## Contract (Go, stdlib-only)

`pkg/iam/external_identity.go` is the source of truth. It defines:

- `ProviderKind` closed set: `oidc`, `ldap`, `sso` (Dex/Keycloak compatible).
- `ClaimSet`: configurable `subject` / `tenant` / `groups` claim names so Dex
  and Keycloak can both be wired without a fork.
- `GroupRoleMapping`: one IdP group → one platform `roleId` at a `scope`
  (`global`/`workspace`/`cluster`/`project`) with a concrete `scopeId` for
  non-global scopes.
- `ExternalIdentityConfig.Validate(knownRoles)`: fail-closed configuration
  check; `Resolve(groups)`: deterministic, deny-by-default group→role mapping;
  `NewLoginAllowed(...)`: IdP-unavailable new-login fail-closed semantics.

## Fail-closed rules

A provider config is rejected if any of the following holds:

- unknown provider kind, empty provider name, missing audience or clientID;
- `clientSecretRef` is not a `scheme://reference` (inline credential, empty,
  base64/hex, or `?token=` are all refused);
- OIDC issuer is not `https` (LDAP/SSO issuers must still be a valid URL);
- any of the three required claims is missing; `sessionTTLSeconds <= 0`;
- no group mappings, a wildcard (`*`) group or wildcard `scopeId`, a duplicate
  group, an unknown `roleId`, an invalid scope, or a `scopeId` on a global
  mapping (or missing on a non-global one).

Group resolution never guesses: unmapped groups yield no binding, and an empty
result means the caller must deny. Output is sorted so IdP group order cannot
change the authorization decision.

## Failure mode (design.md)

When the IdP is unavailable or unreachable, already-established sessions
continue until their TTL, but **new logins are denied**. The session-layer TTL
continuation is out of scope for this contract; `NewLoginAllowed` only governs
new logins.

## Boundary

- No network call, token signature verification, or session issuance here.
- No real Dex/Keycloak/LDAP server was contacted to produce this contract.
- This does not make any gate `certified`: HARD-004 stays `blocked`, and the
  platform remains `productionAuthorized=false`.
