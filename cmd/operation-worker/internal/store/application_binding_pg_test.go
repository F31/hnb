package store

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/F31/hnb/cmd/operation-worker/internal/engine"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func TestWriteBackApplicationBindingPostgres(t *testing.T) {
	dsn := os.Getenv("HNB_TEST_DSN")
	targetID := os.Getenv("HNB_TEST_TARGET_ID")
	if dsn == "" || targetID == "" {
		t.Skip("HNB_TEST_DSN and HNB_TEST_TARGET_ID are required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	opID, bindingID := uuid.NewString(), uuid.NewString()
	if _, err := tx.ExecContext(ctx, `INSERT INTO operations (id, tenant_id, operation_type, status, initiated_by, idempotency_key) VALUES ($1, 'default', 'deploy', 'succeeded', 'it', $2)`, opID, "it-op-"+opID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO operation_steps (operation_id, step_name, step_type, status, idempotency_key, step_output, completed_at) VALUES ($1, 'application deploy', 'workload.deploy', 'succeeded', 'it-step', '{"uid":"uid-from-step"}'::jsonb, now())`, opID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO application_delivery_bindings (id, tenant_id, target_id, namespace, release_id, release_version, revision, resource_uid, status, workload_name) VALUES ($1, 'default', $2::uuid, 'hnb-app', $3, '1.0.0', 1, 'pending', 'Planned', 'it-demo')`, bindingID, targetID, "it-binding-"+bindingID); err != nil {
		t.Fatal(err)
	}
	op := &engine.Operation{ID: opID, TenantID: "default", Type: engine.OperationType("deploy"), Status: engine.StatusSucceeded}
	if err := writeBackApplicationBinding(ctx, tx, op, bindingID, 7, 9); err != nil {
		t.Fatal(err)
	}
	var status, resourceUID, operationID string
	var generation, revision int64
	if err := tx.QueryRowContext(ctx, `SELECT status, resource_uid, COALESCE(operation_id::text,''), observation_generation, observation_revision FROM application_delivery_bindings WHERE id=$1`, bindingID).
		Scan(&status, &resourceUID, &operationID, &generation, &revision); err != nil {
		t.Fatal(err)
	}
	if status != "Deploying" || resourceUID != "uid-from-step" || operationID != opID || generation != 7 || revision != 9 {
		t.Fatalf("unexpected deploy write-back: status=%s uid=%s op=%s gen=%d rev=%d", status, resourceUID, operationID, generation, revision)
	}

	op.Type = engine.OperationType("delete")
	if err := writeBackApplicationBinding(ctx, tx, op, bindingID, 8, 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT status, resource_uid, observation_generation, observation_revision FROM application_delivery_bindings WHERE id=$1`, bindingID).
		Scan(&status, &resourceUID, &generation, &revision); err != nil {
		t.Fatal(err)
	}
	if status != "Deleted" || resourceUID != "uid-from-step" || generation != 8 || revision != 10 {
		t.Fatalf("unexpected delete write-back: status=%s uid=%s gen=%d rev=%d", status, resourceUID, generation, revision)
	}
}
