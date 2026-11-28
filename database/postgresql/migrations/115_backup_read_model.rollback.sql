-- Rollback: 115_backup_read_model
BEGIN;
DROP TABLE IF EXISTS restore_tasks;
DROP TABLE IF EXISTS backup_tasks;
DROP TABLE IF EXISTS backup_policies;
DROP TABLE IF EXISTS backup_repositories;
COMMIT;
