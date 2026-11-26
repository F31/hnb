-- 111_slo_snapshots.sql
-- Rolling Operation SLO samples for the tenant SLO dashboard.
BEGIN;

CREATE TABLE IF NOT EXISTS slo_snapshots (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          TEXT NOT NULL,
    active_operations  INTEGER NOT NULL,
    stalled_operations INTEGER NOT NULL,
    compliance_percent DOUBLE PRECISION NOT NULL,
    captured_at        TIMESTAMPTZ NOT NULL,
    UNIQUE (tenant_id, captured_at)
);

CREATE INDEX IF NOT EXISTS idx_slo_snapshots_tenant_time
    ON slo_snapshots (tenant_id, captured_at DESC);

COMMIT;
