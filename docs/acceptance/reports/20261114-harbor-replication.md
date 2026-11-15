# 2026-11-14 Harbor replication to independent registry

## Scope

Configured a manual Harbor replication policy from the private Harbor project
`hnb-private` to the local independent `registry:2` at `hnb-replicated`, then
triggered and verified a 20/20 image copy. This is replication, not Harbor HA or
a failure-domain test.

- Source: `https://harbor.hnb.local`, project `hnb-private`
- Target registry endpoint: `http://hnb-registry:5000` (Docker registry)
- Target namespace: `hnb-replicated`
- Policy: `private-to-local` (id 1)
- Execution: id 23, manual trigger
- Result: `Succeed`, 20 succeeded / 0 failed / 0 in progress
- Local registry: `172.20.0.12:5000` (host-published `localhost:5001`)

## Implementation

- Attached `hnb-registry` to the Harbor network so core/jobservice can reach it.
- Added `hnb-registry,172.22.0.11` to the core/jobservice `NO_PROXY` env files
  and recreated those containers; the registry target health check became
  `healthy`.
- Registered target `local-registry` (insecure Docker registry) and created a
  project-scoped replication policy with `hnb-private/*` filter and manual
  trigger.
- Triggered one execution and waited for completion.

## Verification

- Execution `23`: `succeed=20`, `total=20`, `failed=0`, status `Succeed`.
- Local registry catalog contains 20 `hnb-replicated/*` repositories.
- Every replicated image resolves at the exact locked manifest digest; no
  missing destination manifests.

## Limits

- Not Harbor HA: one Harbor core/jobservice and one endpoint; no shared DB/Redis
  or registry failover.
- Target is a separate `registry:2` on the same Docker host; not a separate
  failure domain.
- Plain HTTP target, no target authentication, manual policy execution.
- No replication retry/failure injection, bandwidth, or large-scale test.
- No production evidence or non-implementer verification.
