package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

// runWithLease holds a Postgres advisory lock for the lifetime of one
// background role. Standby replicas retry until the leader exits.
func runWithLease(ctx context.Context, db *sql.DB, key string, run func(context.Context) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	for {
		var acquired bool
		if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, key).Scan(&acquired); err != nil {
			return err
		}
		if acquired {
			defer func() {
				_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, key)
			}()
			log.Printf("[app-market] acquired lease %s", key)
			return run(ctx)
		}
		log.Printf("[app-market] standby for lease %s", key)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(5 * time.Second):
		}
	}
}
