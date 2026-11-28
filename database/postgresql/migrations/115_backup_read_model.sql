-- Migration: 115_backup_read_model
-- Description: Backup repository, policy, task, and restore read model. Execution
-- remains outside the console until a backup engine is registered.
BEGIN;

CREATE TABLE IF NOT EXISTS backup_repositories (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cluster_id       UUID NOT NULL REFERENCES runtime_targets(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    access_url       TEXT NOT NULL,
    region           TEXT NOT NULL DEFAULT '',
    bucket           TEXT NOT NULL DEFAULT '',
    availability     TEXT NOT NULL DEFAULT 'unavailable' CHECK (availability IN ('available', 'unavailable')),
    force_path_style BOOLEAN NOT NULL DEFAULT false,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (cluster_id, name)
);
CREATE INDEX IF NOT EXISTS idx_backup_repositories_cluster ON backup_repositories(cluster_id);

CREATE TABLE IF NOT EXISTS backup_policies (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cluster_id    UUID NOT NULL REFERENCES runtime_targets(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('enabled', 'disabled', 'unknown')),
    backup_method TEXT NOT NULL DEFAULT '',
    next_backup_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (cluster_id, name)
);
CREATE INDEX IF NOT EXISTS idx_backup_policies_cluster ON backup_policies(cluster_id);

CREATE TABLE IF NOT EXISTS backup_tasks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cluster_id       UUID NOT NULL REFERENCES runtime_targets(id) ON DELETE CASCADE,
    backup_file_name TEXT NOT NULL DEFAULT '',
    source_cluster   TEXT NOT NULL DEFAULT '',
    backup_policy    TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('running', 'success', 'failed', 'pending')),
    progress         INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    exec_type        TEXT NOT NULL DEFAULT 'scheduled' CHECK (exec_type IN ('scheduled', 'manual')),
    start_time       TIMESTAMPTZ,
    end_time         TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_backup_tasks_cluster_start ON backup_tasks(cluster_id, start_time DESC);

CREATE TABLE IF NOT EXISTS restore_tasks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cluster_id       UUID NOT NULL REFERENCES runtime_targets(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    target_cluster   TEXT NOT NULL DEFAULT '',
    target_namespace TEXT NOT NULL DEFAULT '',
    restored_file    TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('running', 'success', 'failed', 'pending')),
    progress         INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    description      TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_restore_tasks_cluster_created ON restore_tasks(cluster_id, created_at DESC);

COMMIT;
