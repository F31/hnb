-- Rollback: 117_notification_job_claims
BEGIN;
DROP INDEX IF EXISTS idx_notification_jobs_claim;
ALTER TABLE notification_jobs DROP COLUMN IF EXISTS locked_until;
ALTER TABLE notification_jobs DROP COLUMN IF EXISTS locked_by;
COMMIT;
