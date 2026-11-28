-- Migration: 117_notification_job_claims
-- Description: Lease notification jobs so HA dispatchers do not duplicate delivery.
BEGIN;
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS locked_by TEXT;
ALTER TABLE notification_jobs ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_notification_jobs_claim ON notification_jobs(state, scheduled_at) WHERE state = 'pending';
COMMIT;
