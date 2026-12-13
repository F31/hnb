---
schemaVersion: hnb.runbook/v1
id: RB-ROLLBACK-001
title: Rollback
status: blocked
scope: "platform release rollback and application resource rollback after a failed change"
owner: platform
requires:
  - maintenance-window
  - previous-release-lock
  - recorded-backup-digest
blockers:
  - "no production rollback authorization route: the CLI requires --functional-test for a rollback"
  - "irreversible migrations are rejected, never reversed; only an approved forward-fix exists"
  - "PLC-004: no approved production RTO/RPO for the data half of a rollback"
evidence:
  - level: functional
    report: docs/acceptance/reports/20261018-s3-4.8-rollback.md
    observedAt: "2026-10-18"
    limitations: "real provider resources, but a single reversible patch release; no platform Operation link"
  - level: functional
    report: docs/acceptance/reports/20261114-offline-functional-rollback.md
    observedAt: "2026-11-14"
    limitations: "kind cluster, functionalTest=true, reversible patch release only"
  - level: functional
    report: docs/acceptance/reports/20261114-rto-rpo-drill.md
    observedAt: "2026-11-14"
    limitations: "source of the 33 s restore figure; functionalTest=true, marker-derived"
---

# Rollback Runbook

> Status: **blocked for production**. Rollback is implemented and exercised on
> functional clusters, but there is no production rollback authorization route:
> `hnbctl upgrade --rollback` refuses to run without `--functional-test`. Treat
> every rollback as a new change with its own approval, not as "undo".

## Preconditions

1. The previous release lock, Chart package, migration set and bindings are still
   available. A rollback to material you no longer have is not a plan.
2. The backup digest is recorded and the backup is verified. Rollback of code and
   rollback of data are separate decisions; a schema change cannot be undone by
   redeploying the old image.
3. `--db-compatible` is passed only after the schema compatibility was actually
   checked. The flag is a declaration by the operator, not a check by the tool.
4. The platform API answers (`--api-reachable`). `hnbctl platform rollback`
   creates a server-authoritative Operation; with the API down there is nothing
   to create it.
5. You know which class of rollback this is: application resource, platform
   release, or data restore. They have different blast radii and different
   evidence.

## Abort conditions

- The upgrade applied an irreversible migration and no approved forward-fix
  exists. `PlanRollback` rejects irreversible migrations, claim shrink and
  re-backing steps; do not try to work around the rejection.
- The lock digest, Chart digest or image digests do not match the approved
  rollback target. A partial downgrade is worse than a complete one.
- No verified backup digest is available and the change touched data.
- The platform API is unreachable, or the Operation would overwrite a terminal
  Operation. Rollback is a new Operation; a terminal one is history.
- The failure is still ongoing and its cause is unknown. Rolling back before the
  cause is understood usually reproduces it on the older version.

## Procedure

1. Classify and record the decision: application resource, platform release, or
   data restore. Write down which one and why; mixing them in one window is the
   usual way a rollback becomes an outage.

2. Application resource rollback (one workload, real provider path):

   ```bash
   hnbctl application rollback --help
   ```

   Confirm the new ReplicaSet is actually ready. `AvailableReplicas` alone is not
   enough: the 4.8 drill found that a bad image looked successful while the old
   pods were still serving. The fixed wait requires observed generation at or
   beyond the desired one, updated replicas, ready replicas and available
   replicas all at desired, and zero unavailable, within a bounded timeout.

3. Platform release rollback (server-authoritative, new Operation):

   ```bash
   hnbctl platform rollback --current-lock release-b.lock.yaml \
     --release-lock release-a.lock.yaml --api-reachable --db-compatible \
     --backup-digest <digest> --format json
   ```

   Record the Operation ID, correlation ID and idempotency key. Do not retry by
   editing the existing Operation.

4. Profile-level rollback on the functional route (the only route the CLI
   currently authorizes):

   ```bash
   hnbctl upgrade --to <previous-profile> --rollback --execute --functional-test \
     -f hnb.yaml --chart-package hnb-<version>.tgz --bindings bindings.yaml \
     --migrations-dir migrations --runs-dir <runs> --backup-verified
   ```

   Without `--functional-test` the command fails by design. There is no
   production equivalent yet; do not read a functional success as authorization.

5. Data: use `docs/runbooks/backup-restore.md`. Restore from the verified backup,
   never from a hand-edited dump, and keep the data-loss window in the record.

## Verify

- The running release reports the previous version and the migration baseline
  matches that release, not the failed one.
- Every workload has the desired generation fully rolled out: ready, updated and
  available replicas at desired, zero unavailable.
- Portal, API login, identity renewal, target freshness, storage and Gateway
  probes pass on the older version.
- Operations created during the failed change are terminal or explicitly
  resumed; none is left half-applied.
- The audit trail shows the rollback Operation and its approval; the failed
  Operation is still present and unmodified.

## Evidence

- `docs/acceptance/reports/20261018-s3-4.8-rollback.md` — real provider rollback
  from a bad image digest, plus the `waitRolledOut` fix that stopped reporting a
  partially rolled-out release as successful.
- `docs/acceptance/reports/20261114-offline-functional-rollback.md` — resource
  rollback of a reversible patch release on kind, with the CLI guard that
  requires `--functional-test`.
- `docs/runbooks/production-lifecycle.md` §3 — the platform-level commands and
  the "rollback is a new Operation" rule.

These prove the mechanics on reversible changes. Neither is a production
rollback certificate, and neither covers an irreversible schema change.

## Current limits

- No production rollback authorization route. The guard is the honest state of
  the product, not a missing flag.
- Irreversible migrations are rejected; the only path forward is an approved
  forward-fix, which this runbook does not replace.
- No measured production RTO for the data half of a rollback; the 33 s figure
  elsewhere in this tree is a functional drill with a marker-derived timer.
- A rollback does not restore object storage or JetStream streams; they have no
  backup path (see `docs/runbooks/backup-restore.md`).
