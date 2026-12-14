# External identity (OIDC/LDAP/SSO) configuration contract

Status: **decision contract + functional reference, not a live IdP integration**.
`productionAuthorized=false`. This closes HARD-004 task 4.1 (configuration and
group/role mapping contract) and task 4.2 (login/logout/refresh + tenant
isolation decision contract and tests). The **live** IdP handshake -- the
authorization-code exchange, JWKS discovery and end-session call -- is not
performed here and remains the honest boundary of both tasks.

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
continue until their TTL, but **new logins are denied**. `NewLoginAllowed`
governs new logins; the session-layer decisions below govern the rest.

## Session lifecycle decision contract (task 4.2)

`pkg/iam/external_session.go` (stdlib-only, no network) turns the 4.1 contract
into a fail-closed state machine. `pkg/iam/external_session_test.go` exercises
every decision with positive and negative controls. These are the decisions a
live handshake MUST enforce -- they are not a claim that a handshake ran.

- **States** (`SessionState` closed set): `active → (refreshing → active)* →
  revoked | expired`. `revoked` and `expired` are terminal.
- **Login** (`EvaluateLogin`): denies when the IdP is unavailable/unreachable,
  the config fails 4.1 `Validate`, a claim is missing/over-long/wildcard, the
  claim issuer differs from the configured issuer, no group maps to a role, or
  the assertion is stale. On success it mints a session bound to exactly one
  subject + tenant with the resolved role bindings.
- **Refresh** (`EvaluateRefresh` + `CompleteRefresh`): requires a **fresh IdP
  assertion** that matches the established subject/tenant/issuer exactly -- a
  different tenant's token cannot refresh this session (the cross-tenant
  refresh attack). The expiry slides forward but is capped at
  `authTime + MaxExternalSessionLifetime` (12h); no unbounded sliding window.
  `CompleteRefresh` re-checks the binding against the pre-refresh session so a
  mid-flight tamper cannot be activated. There is no offline refresh: an IdP
  outage lets an existing session resume only until its TTL.
- **Logout** (`EvaluateLogout`): revocation is terminal and idempotent; a
  revoked session can never be refreshed or resume.
- **Tenant isolation** (`EnforceTenantIsolation`): the acting subject and tenant
  must match the session binding exactly; empty/wildcard tenant, cross-tenant
  access, subject drift and non-active sessions are all denied.

## Boundary

- No network call, token signature verification, or session issuance here.
- No real Dex/Keycloak/LDAP server was contacted to produce this contract, and
  no live authorization-code / JWKS / end-session exchange was tested.
- These are fail-closed **decision unit tests**, not a live conformance run and
  not production evidence: HARD-004 stays `blocked` and the platform remains
  `productionAuthorized=false`.
