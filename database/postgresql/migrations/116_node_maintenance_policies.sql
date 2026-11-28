-- Migration: 116_node_maintenance_policies
-- Description: Per-cluster node maintenance policy for drain and rolling upgrades.
BEGIN;

CREATE TABLE IF NOT EXISTS cluster_node_maintenance_policies (
    cluster_id           UUID PRIMARY KEY REFERENCES runtime_targets(id) ON DELETE CASCADE,
    max_unavailable      INTEGER NOT NULL DEFAULT 1 CHECK (max_unavailable = 1),
    drain_timeout_seconds INTEGER NOT NULL DEFAULT 600 CHECK (drain_timeout_seconds BETWEEN 60 AND 86400),
    require_pdb_ack      BOOLEAN NOT NULL DEFAULT true,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMIT;
