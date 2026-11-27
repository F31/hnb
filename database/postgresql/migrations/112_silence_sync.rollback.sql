-- 112_silence_sync.rollback.sql
BEGIN;
DROP INDEX IF EXISTS idx_silences_unsynced;
ALTER TABLE IF EXISTS silences
    DROP COLUMN IF EXISTS external_silence_id,
    DROP COLUMN IF EXISTS synced_at;
COMMIT;
