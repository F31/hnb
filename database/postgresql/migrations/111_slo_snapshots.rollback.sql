-- 111_slo_snapshots.rollback.sql
BEGIN;
DROP TABLE IF EXISTS slo_snapshots;
COMMIT;
