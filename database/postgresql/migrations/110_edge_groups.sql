-- 110: EdgeGroup identity, generation fencing, and batch enrollment membership.
-- Dependencies: 010_runtime_target_engine (runtime_targets), 005_identity_core (tenants)

BEGIN;

CREATE TABLE IF NOT EXISTS edge_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    generation BIGINT NOT NULL DEFAULT 1 CHECK (generation > 0),
    offline_grace_seconds INTEGER NOT NULL DEFAULT 300 CHECK (offline_grace_seconds BETWEEN 0 AND 86400),
    cache_policy TEXT NOT NULL DEFAULT 'retain' CHECK (cache_policy IN ('retain', 'purge')),
    retired_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS edge_group_members (
    group_id UUID NOT NULL REFERENCES edge_groups(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES runtime_targets(id) ON DELETE CASCADE,
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, target_id)
);

CREATE INDEX IF NOT EXISTS idx_edge_group_members_target ON edge_group_members(target_id);

ALTER TABLE service_enrollment_credentials
    ADD COLUMN IF NOT EXISTS edge_group_id UUID REFERENCES edge_groups(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS edge_group_generation BIGINT CHECK (edge_group_generation IS NULL OR edge_group_generation > 0);

ALTER TABLE service_enrollment_credentials
    ADD CONSTRAINT service_enrollment_edge_group_pair
    CHECK ((edge_group_id IS NULL AND edge_group_generation IS NULL) OR
           (edge_group_id IS NOT NULL AND edge_group_generation IS NOT NULL));

COMMIT;
