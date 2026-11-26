package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

type sloSnapshotter struct {
	db       *sql.DB
	interval time.Duration
}

func newSLOSnapshotter(db *sql.DB, interval time.Duration) *sloSnapshotter {
	return &sloSnapshotter{db: db, interval: interval}
}

func (s *sloSnapshotter) Run(ctx context.Context) {
	if s.interval <= 0 {
		return
	}
	if err := s.snapshot(ctx); err != nil {
		log.Printf("[slo] initial snapshot: %v", err)
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.snapshot(ctx); err != nil {
				log.Printf("[slo] snapshot: %v", err)
			}
		}
	}
}

func (s *sloSnapshotter) snapshot(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO slo_snapshots (tenant_id, active_operations, stalled_operations, compliance_percent, captured_at)
		SELECT o.tenant_id,
		       count(*),
		       count(*) FILTER (WHERE now() - COALESCE(o.started_at, o.created_at) > COALESCE(c.max_duration, interval '30 minutes')),
		       round((count(*) - count(*) FILTER (WHERE now() - COALESCE(o.started_at, o.created_at) > COALESCE(c.max_duration, interval '30 minutes')))::numeric * 100 / count(*), 2),
		       date_trunc('minute', now())
		FROM operations o
		LEFT JOIN operation_slo_config c ON c.operation_type = o.operation_type
		WHERE o.status NOT IN ('succeeded','failed','cancelled')
		GROUP BY o.tenant_id
		ON CONFLICT (tenant_id, captured_at) DO NOTHING`)
	return err
}
