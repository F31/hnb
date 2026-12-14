# 2026-12-14 clean-target PostgreSQL restore drill (HARD-003 / 3.10)

## What this is

A **real** clean-target restore drill for the three PostgreSQL planes, executed
against a dedicated, throwaway PostgreSQL 16 instance. Source and target were
**separate databases** on that instance; the target held no restored table
before the replay. The run produced a machine-readable observation bundle at
`docs/acceptance/restore-drill-evidence.json`, re-graded by the HARD-003 gate.

This is a **functional/lab** drill, not a production SLO certificate.
`level=functional`, `productionAuthorized=false`. It proves the restore
procedure works end to end; it does **not** make any restore grade `success`.

## Environment

- Instance: fresh `postgres:16` container, `PostgreSQL 16.16 (Debian 16.16-1.pgdg13+1)`.
- Isolation mode: `distinct-database`.
- Source databases: `platform`, `market`, `artifact`.
- Clean targets: `platform_scratch`, `market_scratch`, `artifact_scratch`
  (dropped and recreated empty before the drill; `targetTableBeforeRestore=0`).
- Declared budget: RTO `900s`, RPO `3600s`.
- Harness: `pkg/core/backup/postgres/restoredrill_evidence_test.go`
  (`//go:build restoredrill`, refuses to run without `HNB_PG_DRILL_DSN`).

## Procedure

For each plane, in order:

1. Create the source database with a `drill_rows` table of 250 rows carrying
   `tenant` and `payload` columns; recreate the scratch database empty.
2. `BackupPlane` → `pg_dump` custom-format artifact; `Verify` recomputes the
   digest and checks the `PGDMP` magic and the PITR probe (archiving off, so not ready).
3. Tamper with the last byte of a copy of the dump; `Verify` must reject it
   with `ErrDumpUnverified` (all three planes: `tamperRejected=true`).
4. Restore the pristine dump into the scratch database with `Isolated=true`;
   query `count(*)` on the scratch table.
5. Grade the restore with `backup.EvaluateRestore` against the declared budget.

## Observed result

| Plane | Backup ID | Rows expected | Rows observed | Tamper rejected | Verdict |
|---|---|---:|---:|---|---|
| platform | `pg-platform-20261214T142401Z-551d97` | 250 | 250 | yes | `check_failed` |
| market | `pg-market-20261214T142401Z-5d7149` | 250 | 250 | yes | `check_failed` |
| artifact | `pg-artifact-20261214T142400Z-903641` | 250 | 250 | yes | `check_failed` |

`overall`: `planesRecovered=3/3`, `tamperRejected=true`, `verdictsFailClosed=true`,
`drillAssertionsPassed=true`.

## Why the verdict is still failed (not a false green)

`EvaluateRestore` produced `reason=check_failed` on every plane: `data_integrity`
and `rto` passed, but `tenant_identity`, `secrets`, `audit_continuity` and `rpo`
remain `failed`. Those four are the HARD-003 3.8 semantic checks; the executors
report them failed on purpose because no production observation feeds them.
The drill's own assertions passed (data recovered into a clean target, tamper
rejected, isolation held) — that is what this evidence certifies. It does not
certify a successful restore, and the gate re-derives the verdict from the
recorded checks so a hand-written "passed" cannot slip through.

## Reproduction

```sh
# build (WSL has psql/pg_dump but no Go, so cross-compile from the host)
cd pkg/core && GOOS=linux GOARCH=amd64 go test -c -tags restoredrill \
  -o ../../.restoredrill.test ./backup/postgres

# launch an isolated instance, then run the harness against it
HNB_PG_DRILL_DSN='postgresql://postgres:test123@127.0.0.1:55433/postgres' \
HNB_DRILL_EVIDENCE_OUT=/mnt/e/projects/hnb/docs/acceptance/restore-drill-evidence.json \
  ./.restoredrill.test -test.run TestCleanTargetRestoreDrillEvidence -test.v

python3 scripts/validate_backup_execution.py   # re-grades the JSON evidence
```

## Limits

- PostgreSQL logical planes only. etcd, JetStream, Harbor, secrets and PVC
  executors still have no clean-target run recorded.
- Semantic checks stay fail-closed; no tenant-identity/audit/RPO production
  observation exists, and RPO is still the dump interval, not a transaction.
- No WAL archiving, HA failover, cross-site recovery, external KMS or production
  authorization. The `productionAuthorized` flag remains false; the hardening
  change is not archived.
