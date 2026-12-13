package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/F31/hnb/cmd/operation-worker/internal/engine"
)

func TestCommitStepSuccessDispatchesDependentStep(t *testing.T) {
	dsn := os.Getenv("HNB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("HNB_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	opID := uuid.NewString()
	preID := uuid.NewString()
	depID := uuid.NewString()
	tenantID := "tenant-dag-test"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations (
			id, tenant_id, operation_type, status, initiated_by,
			correlation_id, idempotency_key, total_steps
		) VALUES ($1, $2, 'deploy', 'queued', 'test', $3, $4, 2)`,
		opID, tenantID, uuid.NewString(), "dag-op:"+opID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operation_steps (
			id, operation_id, plan_step_id, step_name, step_type, idempotency_key
		) VALUES
			($1, $3, 'dag-pre', 'dag pre', 'service.deploy', $4),
			($2, $3, 'dag-dep', 'dag dep', 'service.deploy', $5)`,
		preID, depID, opID, "step:"+preID, "step:"+depID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operation_steps SET depends_on = ARRAY['dag-pre'] WHERE id = $1`, depID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, "DELETE FROM outbox_events WHERE operation_id = $1", opID)
		_, _ = db.ExecContext(ctx, "DELETE FROM operation_read_model WHERE operation_id = $1", opID)
		_, _ = db.ExecContext(ctx, "DELETE FROM operation_audit WHERE operation_id = $1", opID)
		_, _ = db.ExecContext(ctx, "DELETE FROM worker_leases WHERE step_id IN ($1,$2)", preID, depID)
		_, _ = db.ExecContext(ctx, "DELETE FROM operation_steps WHERE operation_id = $1", opID)
		_, _ = db.ExecContext(ctx, "DELETE FROM operations WHERE id = $1", opID)
	})

	store := NewOperationStore(db)
	lease, err := store.AcquireLease(ctx, opID, preID, "worker-dag", 0, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	result := engine.StepResult{
		StepID: preID, OperationID: opID, Status: engine.StepSucceeded,
		StartedAt: now, CompletedAt: now,
	}
	event := OutboxEvent{
		MessageID: uuid.NewString(), MessageType: "hnb.event.operation.step-completed.v1",
		SchemaVersion: "1.0.0", Subject: "hnb.event.operation.step-completed.v1",
		OccurredAt: now, TenantID: tenantID, CorrelationID: uuid.NewString(),
		IdempotencyKey: "step-completed:" + preID, AggregateID: opID,
		OperationID: opID, StepID: preID, ExpectedVersion: 1,
		Payload: map[string]any{"operationId": opID, "stepId": preID, "status": "succeeded"},
	}
	if err := store.CommitStepSuccess(ctx, opID, preID, "step:"+preID, "worker-dag", lease, 0, result, event); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*) FROM outbox_events
		WHERE operation_id = $1 AND step_id = $2
		  AND message_type = 'hnb.command.operation.step-requested.v1'`,
		opID, depID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("dependent dispatch count = %d, want 1", count)
	}
	var payload []byte
	if err := db.QueryRowContext(ctx, `
		SELECT payload FROM outbox_events
		WHERE operation_id = $1 AND step_id = $2
		  AND message_type = 'hnb.command.operation.step-requested.v1'`,
		opID, depID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var dispatched map[string]any
	if err := json.Unmarshal(payload, &dispatched); err != nil {
		t.Fatal(err)
	}
	if dispatched["stepType"] != "service.deploy" || dispatched["operationId"] != opID {
		t.Fatalf("dispatched payload = %#v", dispatched)
	}

	// Re-running the dispatch after the same prerequisite must not add a
	// duplicate command because the outbox unique key is stable.
	if err := dispatchDependentStepRequests(ctx, mustTx(t, db), newOperationForDispatch(opID, tenantID), preID, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT count(*) FROM outbox_events
		WHERE operation_id = $1 AND step_id = $2
		  AND message_type = 'hnb.command.operation.step-requested.v1'`,
		opID, depID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("duplicate dispatch count = %d, want 1", count)
	}
}

func mustTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func newOperationForDispatch(id, tenantID string) *engine.Operation {
	return &engine.Operation{ID: id, TenantID: tenantID, CorrelationID: uuid.NewString()}
}
