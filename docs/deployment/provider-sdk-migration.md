# Provider SDK migration and rollback (HARD-005 / 5.6)

Status: **procedure**, not evidence. This document describes how to move a
provider from an independent process onto the shared runtime SDK
(`pkg/providerruntime`) and how to roll that move back. It does **not** certify
that any provider was migrated, consolidated, or accepted in production; the
live conformance run and HARD-005 evidence remain separate, open acceptance
items. The in-process compatibility suite (5.5) is a contract check, not a
production conformance registration.

## Why migrate

An independent provider process reimplements the cross-cutting path — token
verification, tracing, the execution envelope, idempotency/fencing anchors,
health/readiness/metrics routes, and multi-role supervision. Divergence there
is silent: a provider can answer 200 with a malformed envelope and still pass a
naive health probe. The SDK makes that path a shared, tested contract so every
provider is measured against the same v2 envelope and the same fail-closed
rules.

## What the SDK owns after migration

| Concern | Independent process (before) | SDK (after) |
| --- | --- | --- |
| Token audience | provider-local check | `LoadServiceAuthenticatorFromEnv(expectedAudience)`, exact audience required |
| Key manifest | optional / provider-local | `API_TOKEN_KEY_MANIFEST_FILE` required, startup refuses without it |
| Tracing | provider-local or absent | `InitTracing` / `TracedHandler` |
| Execution envelope | provider-specific JSON | v2 `ExecuteResponse` (`contract.go`), `schemaVersion = ContractVersion` |
| Failure encoding | hand-rolled status/error | `WriteExecuteFailure`: `status=failed`, `errorCode`, `retryable` derived from HTTP status |
| Health routes | provider-specific | `HealthMux`: `/healthz`, `/readyz`, `/metrics` |
| Role supervision | one process per role or bespoke | `RunRoles` (fail-closed) or `RunRolesIsolated` (per-role outcome, no peer cancellation) |

## v1 → v2 wire contract mapping

The old `cmd/provider-conformance` runner still drives the v1 wire shape
(snake_case fields, `X-Fencing-Token` header, a `/version` route). The SDK
expects the v2 shape. A provider that answers only v1 will fail the shared
compatibility suite. Map explicitly:

| v1 element | v2 replacement | Note |
| --- | --- | --- |
| `step_id` | `executionAttemptId` | echoed unchanged on every response |
| `idempotency_key` (body) | `idempotencyKey` (camelCase body) | echoed unchanged |
| `fencing_generation` (number) + `X-Fencing-Token` header | `fencingGeneration` (string, in envelope) | echoed unchanged; no separate header authority |
| `operator`/version probe on `/version` | `schemaVersion` + `providerVersion` in the envelope | `/version` is not part of `HealthMux` |
| `outputs` | `outputs` (v2, `omitempty`) | success only |
| ad-hoc error body | `error`, `errorCode`, `retryable` | `retryable` is mandatory on failures; 5xx true, 4xx false |
| `status: ok` | `status: succeeded` | exact spelling; any other value fails the check |

The compatibility suite (`pkg/providerruntime/conformance.go`) verifies these
in-process from captured responses: success/failure envelopes, anchor
round-trip, status-derived retryable, and the three health routes. A manifest
must declare at least one action to pass `CheckManifestActions`.

## Migration procedure (independent process → SDK)

1. **Freeze the wire contract.** Record the provider's current request/response
   shape and action list. Confirm the consumer (worker HTTP driver) can accept
   the v2 envelope before changing the server.
2. **Add the SDK module.** Require `github.com/F31/hnb/pkg/providerruntime`
   (see the generated `go.mod` from `cmd/provider-scaffold`). Keep `GOWORK=off`
   builds in mind: the SDK carries IAM/Prometheus dependencies, so a tool that
   must stay dependency-free should not import it.
3. **Replace bootstrap.** Swap provider-local auth/tracing for
   `LoadServiceAuthenticatorFromEnv` + `InitTracing` + `TracedHandler`. Supply
   the exact audience and a key manifest; startup must fail closed if either is
   missing.
4. **Route failures through the SDK.** Replace every hand-rolled error writer
   with `WriteExecuteFailure`. Never set `status`/`errorCode`/`retryable` by
   hand — the checker rejects drift.
5. **Wire health routes.** Use `HealthMux(readyFn)` so `/healthz`, `/readyz`
   and `/metrics` are identical across providers.
6. **Choose supervision.** Single-role providers use `RunRoles` (any failure
   stops the process). Small profiles hosting several roles in one binary use
   `RunRolesIsolated`: give each role a distinct identity; a failed or disabled
   role reports a per-role outcome and must not cancel its peers.
7. **Run the compatibility suite.** `cmd/provider-scaffold` generates a
   provider skeleton whose `provider_test.go` already calls
   `RunCompatibilitySuite`. Add the same test to a hand-migrated provider and
   run `go test ./...`. A red suite blocks promotion.
8. **Dual-run, then cut over.** Where the consumer supports it, run old and new
   providers behind a switch and compare envelopes and audit records. Cut over
   only after the new provider satisfies auth, idempotency, fencing, error and
   manifest requirements in the target environment.
9. **Live conformance (still open).** Register/refresh conformance in the real
   environment and attach evidence. Passing the in-process suite is necessary
   but not sufficient; it is not a conformance registration.

## Rollback procedure (SDK → independent process)

1. **Flip the consumer back** to the previous provider endpoint/identity before
   touching the binary. The SDK binary may keep running with no traffic.
2. **Restore the v1 wire shape** on the old process: snake_case fields,
   `X-Fencing-Token` header, `/version` route, and its ad-hoc error body. Do not
   point a v2-only consumer at a v1 provider.
3. **Restore isolated role processes** for a previously consolidated binary:
   each role resumes its own process identity and audit record. Verify no
   role's identity was reused across the switch (identity reuse collapses the
   audit trail the isolation contract protects).
4. **Revoke/rotate tokens** if the SDK bootstrap and the old process used
   different audiences or key manifests; do not reuse a key manifest across the
   two auth models without verifying the audience.
5. **Re-run conformance registration** against the restored provider and record
   the rollback in the acceptance register. A rollback is a new state to be
   evidenced, not a return to a previously certified one.

## Fail-closed boundary

- The compatibility suite is **in-process**: it drives `httptest` handlers and
  captured envelopes and never dials a live provider. It proves the provider
  code speaks the SDK contract; it does not prove deployment, registration, or
  production acceptance.
- An empty suite never passes, a failure without `errorCode`/`retryable` never
  passes, and an envelope that drops an execution anchor never passes. These are
  negative-controlled by `pkg/providerruntime/conformance_test.go` and locked by
  `scripts/validate_provider_sdk.py`.
- The gate is static (source needles). It detects drift in the contract and the
  wiring; it does not execute a provider and cannot substitute for a live drill.

## Related

- `docs/deployment/observability-tracing.md` — tracing wired through the SDK.
- `cmd/provider-scaffold/README`-equivalent: `cmd/provider-scaffold` renders the
  skeleton and its generated compatibility harness.
- `cmd/provider-conformance` — the v1 HTTP runner; its v1 shape is the source
  of the mapping table above.
