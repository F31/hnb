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
   successful dump, not the last committed transaction: nothing in this tree
   configures `archive_mode`, so the PITR executor below has no archive to read.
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
- `docs/acceptance/reports/20261214-clean-target-restore-drill.md` — real
  clean-target PG restore into a distinct database, 250/250 rows per plane,
  tamper rejected, verdict kept `check_failed`; machine bundle at
  `docs/acceptance/restore-drill-evidence.json` (functional, not production).

None of these is a production RTO/RPO. Quote them as "the procedure works",
never as "restore takes 33 seconds in production".

## Current limits

- No WAL archiving is configured by anything in this tree, so the deployed
  recovery point is the dump interval (`24h` default), not a transaction; there
  is no incremental backup and retention is `7d`.
- One DSN per worker: a single instance does not cover the three planes.
- JetStream has a contract-level executor (`pkg/core/backup/nats`, HARD-003 3.5)
  but no production wiring and no real-server drill, so no stream is actually
  captured by the deployed worker. The same is true for Harbor (3.6 below).
- No production restore executor and no production restore drill; PLC-004 and
  PLC-009 remain partial.
- The etcd engine has an executor and an integrity check
  (`pkg/core/backup/etcd`, HARD-003 3.3), but it has never run against a real
  etcd cluster from this repository. Its restore reports the semantic checks
  (tenant identity, secrets, audit continuity, RPO) as failed on purpose: the
  check framework (HARD-003 3.8) exists and is graded fail-closed, but the real
  observations only a clean-target drill can produce are still absent (3.10),
  so an etcd restore cannot grade successful yet.
- The PostgreSQL planes have a logical executor (`pkg/core/backup/postgres`,
  HARD-003 3.4a): one artifact per plane, digest + `PGDMP` magic verified, and a
  real PostgreSQL 16 rehearsal that dumps all three planes, refuses tampered
  bytes and replays each dump into an isolated scratch database. It is still a
  **logical** dump: RPO is the dump interval, and PITR is not available from it.
  The engine records `wal_level`/`archive_mode`/`archive_command` next to every
  artifact and refuses a PITR request instead of replaying a dump.
- Physical base backup + WAL replay (HARD-003 3.4b) ships as a separate kind,
  `postgres-physical` (`pkg/core/backup/postgres/physical.go`), because a
  cluster-wide base backup is not a plane artifact. It refuses to start unless
  `wal_level` is replica/logical, `archive_mode` is on/always, an
  `archive_command` exists and the source is not in recovery. The recovery
  anchor (start LSN + timeline) is read from `backup_label`, not from the
  clock; the staged data directory records its target in
  `postgresql.auto.conf` plus `recovery.signal`. The drill
  (`physical_pgdrill_test.go`, `HNB_PG_PHYSICAL_DRILL=1`) takes a real base
  backup on PostgreSQL 16, replays to an LSN captured between two writes and
  asserts -- by querying the recovered database -- that the first write is
  present and the second is not. That is still a **drill**: no production
  archive has been configured, so production RPO remains the 24h dump interval
  and `productionAuthorized` stays `false`.
- The NATS JetStream engine (`pkg/core/backup/nats`, HARD-003 3.5) has a
  standard-library-only executor that drives the `nats` CLI: one artifact per
  stream, selected by request scope. It probes the live stream state before
  capture, recomputes the digest and re-opens the tar on verify, cross-checks
  the tar member set and the artifact-to-stream binding, and refuses a restore
  against the live or same server. Only the server host is written to the
  sidecar -- a token/password in the CLI URL is never persisted. It has **never
  run against a real NATS server from this repository**: the drill
  (`nats_drill_test.go`, `-tags natsdrill`, `HNB_NATS_DRILL_URL` +
  `HNB_NATS_DRILL_RESTORE_URL`) skips by default. Its restore reports the 3.8
  semantic checks as failed on purpose, so a JetStream restore cannot grade
  successful yet.
- The Harbor engine (`pkg/core/backup/harbor`, HARD-003 3.6) binds both restore
  halves into ONE bundle artifact: a `pg_dump` of the core metadata database and
  a tar of the registry object storage. Either half alone restores a broken
  Harbor, so the pair is hashed independently and cross-checked against the
  sidecar, and retention keeps or expires them together. A request scope is
  refused (cluster-wide), credentials/DSNs never reach the sidecar (bare host
  only), and a restore needs isolated scratch targets distinct from the live
  sources. It has **never run against a real Harbor**: the drill
  (`harbor_drill_test.go`, `-tags harbordrill`, `HNB_HARBOR_DRILL_DSN` +
  `HNB_HARBOR_DRILL_OBJECTS` + scratch targets) skips by default, and the
  default object CLI snapshots a filesystem registry (no S3 adapter yet). Its
  restore reports the 3.8 semantic checks as failed on purpose.
- The secrets engine (`pkg/core/backup/secrets`, HARD-003 3.7) drives the `age`
  CLI: one artifact per secret by scope, and it never writes secret values
  itself -- the plaintext is handed to `age`, removed before promotion, and only
  the armored ciphertext is archived. The encryption key is a `scheme://`
  reference passed on the command line; neither key nor value reaches the
  sidecar, which rejects any inline credential on read. Verify recomputes the
  digest and cross-checks the backup-id→secret binding. It has **never run
  against a real age key/KMS**: the drill (`secrets_drill_test.go`,
  `-tags secretsdrill`, `HNB_SECRETS_DRILL_RECIPIENT` +
  `HNB_SECRETS_DRILL_IDENTITY`) skips by default. Its restore reports the 3.8
  semantic checks as failed on purpose.
- The check framework for restore verification (3.8) and retention decisions
  (3.9) is implemented and fail-closed. The clean-target restore drill (3.10)
  now runs for the three PostgreSQL planes
  (`docs/acceptance/reports/20261214-clean-target-restore-drill.md`): data is
  recovered into a distinct database and the verdict is re-graded by the gate.
  Still, no engine carries real production observations for tenant identity,
  secrets resolvability, audit continuity or RPO, so those checks remain failed
  and no restore grades `success`; expiry candidates are reported, never
  executed. etcd, NATS, Harbor and secrets still have no recorded clean-target
  run.
- `docs/restore-runbook.md` used to claim an "hourly pg_dump cron job"; the
  code default is a 24h interval inside the worker, with no cron. The document
  now points here instead of asserting a schedule nobody configured.
