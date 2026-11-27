-- 112_silence_sync.sql
-- Bind local HNB silences to Alertmanager silences.
BEGIN;

ALTER TABLE IF EXISTS silences
    ADD COLUMN IF NOT EXISTS external_silence_id TEXT,
    ADD COLUMN IF NOT EXISTS synced_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_silences_unsynced
    ON silences (tenant_id, status, starts_at)
    WHERE external_silence_id IS NULL;

COMMIT;
