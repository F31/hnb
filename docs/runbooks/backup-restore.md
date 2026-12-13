---
schemaVersion: hnb.runbook/v1
id: RB-RESTORE-001
title: Backup and restore
status: blocked
scope: "three PostgreSQL planes (hnb_platform, hnb_market, hnb_artifact) and identity material"
owner: platform
requires:
  - maintenance-window
  - recorded-backup-digest
blockers:
  - "no production restore executor; hnbctl recovery restore is functional-test only"
  - "no continuous archiving: the recovery point is the last pg_dump, default interval 24h"
  - "PLC-004: no approved production RTO/RPO"
evidence:
  - level: functional
    report: docs/acceptance/reports/20261016-backup-restore-drill.md
    observedAt: "2026-10-16"
    limitations: "single host, scratch-database round-trip, 130 tables; no production target"
  - level: functional
    report: docs/acceptance/reports/20261114-rto-rpo-drill.md
    observedAt: "2026-11-14"
    limitations: "functionalTest=true, productionAuthorized=false, marker-derived timings"
---

# Backup and Restore Runbook

> Status: **blocked for production**. A functional round-trip is proven: a dump
> restores into a scratch database with the same table count. What is missing is
> a production restore executor and an approved RTO/RPO. `hnbctl recovery
> restore` refuses to run without `--functional-test`, and that flag means
> exactly what it says.

## Preconditions

1. `backup-worker` is running with `DB_DSN` pointing at **one** database. The
   worker dumps a single DSN (`DumpPostgres`); covering the three planes needs
   three configured instances, not one job.
2. You have the artifact manifest, its digest, and the file. A dump without a
   recorded digest is not a backup, it is a file.
3. Defaults are known before you plan a window: `BACKUP_INTERVAL` is `24h` and
   `BACKUP_RETENTION` is `7d`. The recovery point is therefore the last
   successful dump, not the last committed transaction. There is no WAL
   archiving and no PITR anywhere in this tree.
4. Identity material (KMS/issuer keys, bootstrap credential) is backed up
   separately at mode `0600`. Restoring databases without it leaves the API
   unable to verify the tokens it issued.
5. The target environment is fenced: no new Operations, agents held, console
   writes disabled for the affected planes.
6. A scratch database/server is available. Restoring directly over a live
   database is not a procedure, it is an outage you cannot undo.

## Abort conditions

- Manifest digest does not match the artifact, or `hnbctl recovery verify` fails.
- The backup is older than the RPO you intend to claim. With a 24h interval and
  no archiving, the honest claim is "up to 24h of loss", and only if the dump
  completed after the last known good state.
- The live schema is ahead of the backup (migrations applied after the dump) and
  no approved forward-fix exists. A logical restore would silently delete
  columns that newer code writes.
- JetStream stream state diverged from `outbox_events` and no stream reset is
  authorized. Restoring PostgreSQL rewinds the outbox but not the broker.
- Identity material is missing or unreadable. Stop: a database-only restore
  produces an installation that cannot authenticate anyone.

## Procedure

The low-level `createdb`/`psql` sequence lives in `docs/restore-runbook.md`.
This runbook is the operator layer around it: gates, order, and what must be
verified before the result is called a restore.

1. Verify inputs without mutating anything:

   ```bash
   hnbctl recovery verify -f hnb.yaml --receipt <receipt> \
     --backup-manifest <recovery-backup.json> --backup-dir <backup-dir> --format json
   ```

2. Restore each plane into a **scratch** database first and compare counts
   (tables, and the rows the drill checks: `operations`, `provider_manifests`,
   `platform_schema_migrations`). Do not proceed on a count mismatch.

3. Restore identity material from its `0600` copy and confirm the issuer and KMS
   material load. If the keys were regenerated instead of restored, every
   existing token becomes invalid; that is a different change with its own
   rollback.

4. Switch the planes in dependency order: platform, market, artifact. Keep
   agents fenced until the control plane and identity answer.

5. Reconcile the message plane: replay the outbox forward from the restored
   watermark, or reset the affected streams with explicit authorization. Record
   the data-loss window either way.

6. Re-enroll agents. A restore rewinds `agent_sessions` to an older state, so
   sessions issued after the dump no longer exist; agents must re-enroll or
   rotate with `ForceReenroll`. Confirm a retired target does not come back.

## Verify

- Table counts and the named row counts match the source snapshot.
- `platform_schema_migrations` contains exactly the migrations the target
  release expects; a missing row means the restore is older than the binary.
- Portal and API login return 200 with identity material loaded.
- Operations are in terminal states or have an explicit resume plan; no
  Operation is half-applied.
- Outbox drains and the backlog window is recorded.
- Target inventory is `FRESH` and every agent session is accounted for
  (restored, re-enrolled, or deliberately revoked).
- Audit rows present before the dump are still present.

## Evidence

- `docs/acceptance/reports/20261016-backup-restore-drill.md` — logical PG
  round-trip and identity-material integrity; `130` tables in, `130` out, into a
  scratch database, then dropped.
- `docs/acceptance/reports/20261114-full-functional-restore.md` — full
  functional restore on kind; `functionalTest=true`, no production target.
- `docs/acceptance/reports/20261114-rto-rpo-drill.md` — `rtoSeconds 33`,
  `rpoSeconds 24`, marker-derived, `productionAuthorized=false`.

None of these is a production RTO/RPO. Quote them as "the procedure works",
never as "restore takes 33 seconds in production".

## Current limits

- No WAL archiving, no PITR, no incremental backup: RPO is the dump interval
  (`24h` default) and retention is `7d`.
- One DSN per worker: a single instance does not cover the three planes.
- Object storage and JetStream streams are not backed up by this path at all.
- No production restore executor and no production restore drill; PLC-004 and
  PLC-009 remain partial.
- `docs/restore-runbook.md` used to claim an "hourly pg_dump cron job"; the
  code default is a 24h interval inside the worker, with no cron. The document
  now points here instead of asserting a schedule nobody configured.
