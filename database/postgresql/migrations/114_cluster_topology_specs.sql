-- Migration: 114_cluster_topology_specs
-- Description: Persist the desired deployment topology draft used by the
-- console topology planner. This is a draft; execution still goes through
-- RuntimeIntent/Operation.
BEGIN;

CREATE TABLE IF NOT EXISTS cluster_topology_specs (
    cluster_id   UUID PRIMARY KEY REFERENCES runtime_targets(id) ON DELETE CASCADE,
    topology     TEXT NOT NULL CHECK (topology IN ('separated', 'fused3', 'ha3n')),
    min_workers  INTEGER NOT NULL DEFAULT 2 CHECK (min_workers BETWEEN 2 AND 64),
    spec_version BIGINT NOT NULL DEFAULT 1 CHECK (spec_version >= 1),
    updated_by   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMIT;
