# HNB Restore Runbook (manual PostgreSQL procedure)

> Status: low-level procedure only. It is **not** a production restore plan.
> The operator layer (gates, order, identity material, message-plane
> reconciliation) lives in `docs/runbooks/backup-restore.md`; read that first.
> There is no production restore executor: `hnbctl recovery restore` refuses to
> run without `--functional-test`.

## Prerequisites
- PostgreSQL 16 client tools installed
- Access to the target database
- A backup artifact and its manifest, with a recorded digest

## Restore Procedure

### 1. Identify the backup
```bash
ls -la backups/
# Pick the desired backup file: hnb-20260727T120000Z.sql.gz
```

### 2. Restore to a new database
```bash
# Create target database
createdb hnb-restore-test

# Restore
gunzip -c backups/hnb-20260727T120000Z.sql.gz | psql hnb-restore-test
```

For a custom-format dump (`pg_dump -Fc`, what `backup-worker` produces):
```bash
pg_restore --no-owner --no-privileges -d hnb-restore-test backups/postgres-<stamp>.dump
```

### 3. Verify restoration
```bash
psql hnb-restore-test -c "SELECT count(*) FROM operations;"
psql hnb-restore-test -c "SELECT count(*) FROM provider_manifests;"
psql hnb-restore-test -c "SELECT count(*) FROM platform_schema_migrations;"
```

### 4. Rollback (if needed)
```bash
# Drop the restored database
dropdb hnb-restore-test

# Re-run restore with a different backup
```

## Recovery Time Objective (RTO)
- Target: < 30 minutes for a full restore (aspirational, not measured in production)
- Measured: the only measured number is a functional drill
  (`docs/acceptance/reports/20261114-rto-rpo-drill.md`, `rtoSeconds 33`,
  `functionalTest=true`). Do not quote it as a production RTO.

## Recovery Point Objective (RPO)
- Bound: the backup interval, **not** an hour. `backup-worker` defaults to
  `BACKUP_INTERVAL=24h` with `BACKUP_RETENTION=7d`, and there is no WAL
  archiving or PITR. Data loss after a loss of the database is therefore up to
  one interval, and only if the last dump completed.
- Not covered: NATS JetStream streams and object storage. See
  `docs/runbooks/backup-restore.md`.
