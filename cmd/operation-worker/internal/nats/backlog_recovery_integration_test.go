package nats

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	natslib "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/F31/hnb/cmd/operation-worker/internal/engine"
)

// harnessDrainBound is the test's own fail-fast deadline, not a published
// platform recovery SLO. A production bound needs a measured capacity envelope
// (8.3/8.5) and G0.5 approval; this test only proves the drain and dedupe paths
// are exercised when real PostgreSQL and NATS are supplied.
const harnessDrainBound = 12 * time.Second

type countingRunner struct {
	mu    sync.Mutex
	calls int
	delay time.Duration
}

func (r *countingRunner) Execute(
	ctx context.Context,
	_ engine.ExecutionContext,
) (map[string]string, string, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, "", ctx.Err()
	case <-time.After(r.delay):
		return map[string]string{"status": "ok"}, "completed", nil
	}
}

func (r *countingRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func waitForBacklog(t *testing.T, deadline time.Time, stableFor time.Duration, check func() bool, msg string) {
	t.Helper()
	stableSince := time.Time{}
	for {
		if check() {
			if stableSince.IsZero() {
				stableSince = time.Now()
			}
			if time.Since(stableSince) >= stableFor {
				return
			}
		} else {
			stableSince = time.Time{}
		}
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func queryInt(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var got int
	if err := db.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestBacklogRecoveryDrainsWithoutDuplicateSideEffects(t *testing.T) {
	dsn := os.Getenv("HNB_TEST_POSTGRES_DSN")
	natsURL := os.Getenv("HNB_TEST_NATS_URL")
	if dsn == "" || natsURL == "" {
		t.Skip("HNB_TEST_POSTGRES_DSN and HNB_TEST_NATS_URL are required; a skip is not a pass")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	nc, err := natslib.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	worker, err := NewWorker(db, nc, 1200*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.ensureStreams(ctx); err != nil {
		t.Fatal(err)
	}
	productionConsumer, err := worker.ensureConsumer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	productionInfo, err := productionConsumer.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	consumerName := "hnb-backlog-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	config := productionInfo.Config
	config.Name = consumerName
	config.Durable = consumerName
	config.DeliverPolicy = jetstream.DeliverNewPolicy
	consumer, err := worker.js.CreateOrUpdateConsumer(ctx, commandStream, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = worker.js.DeleteConsumer(context.Background(), commandStream, consumerName) })

	runner := &countingRunner{delay: 80 * time.Millisecond}
	worker.runner = runner

	operationID := uuid.NewString()
	stepID := uuid.NewString()
	idempotencyKey := "step:" + stepID
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations (
			id, tenant_id, project_id, environment_id, operation_type,
			status, initiated_by, idempotency_key, total_steps
		) VALUES ($1, 'tenant-backlog', 'project-backlog', 'environment-backlog', 'deploy',
			'queued', 'test', $2, 1)`, operationID, "operation:"+operationID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operation_steps (
			id, operation_id, step_name, step_type, provider_id,
			idempotency_key, checkpoint, step_input
		) VALUES ($1, $2, 'deploy', 'deploy', 'provider-test', $3, 'resume', $4::jsonb)`,
		stepID, operationID, idempotencyKey, `{"image":"example:v1"}`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM worker_leases WHERE step_id = $1`, stepID)
		_, _ = db.Exec(`DELETE FROM outbox_events WHERE operation_id = $1`, operationID)
		_, _ = db.Exec(`DELETE FROM operation_read_model WHERE operation_id = $1`, operationID)
		_, _ = db.Exec(`DELETE FROM operations WHERE id = $1`, operationID)
	})

	request := stepRequestMessage{
		OperationID:     operationID,
		StepID:          stepID,
		StepType:        "deploy",
		IdempotencyKey:  idempotencyKey,
		ExpectedVersion: 0,
	}
	requestPayload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	correlationID := uuid.NewString()
	outboxMessageID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO outbox_events (
			message_id, message_type, schema_version, subject, tenant_id,
			project_id, environment_id, correlation_id, idempotency_key,
			operation_id, step_id, expected_version, payload
		) VALUES ($1, $2, '1.0.0', $2, 'tenant-backlog',
			'project-backlog', 'environment-backlog', $3, $4,
			$5, $6, 1, $7::jsonb)`,
		outboxMessageID, stepRequestedSubject, correlationID,
		"backlog-request:"+stepID, operationID, stepID, requestPayload); err != nil {
		t.Fatal(err)
	}

	// The consumer exists but is not consuming: commands accumulate in JetStream.
	relay, err := NewOutboxRelay(db, nc, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	published, err := relay.publishOne(ctx)
	if err != nil || !published {
		t.Fatalf("outbox relay did not drain the stopped consumer's command: published=%v err=%v", published, err)
	}
	if status := queryString(t, db, "SELECT status FROM outbox_events WHERE message_id = $1", outboxMessageID); status != "published" {
		t.Fatalf("outbox status=%s, want published", status)
	}

	// A second delivery with a different Nats-Msg-Id bypasses JetStream's
	// duplicate window, so suppression must come from the step state machine.
	duplicateEnvelope, err := json.Marshal(eventEnvelope{
		MessageID:       uuid.NewString(),
		MessageType:     stepRequestedSubject,
		SchemaVersion:   "1.0.0",
		OccurredAt:      time.Now().UTC(),
		TenantID:        "tenant-backlog",
		ProjectID:       "project-backlog",
		EnvironmentID:   "environment-backlog",
		CorrelationID:   correlationID,
		IdempotencyKey:  idempotencyKey,
		OperationID:     operationID,
		StepID:          stepID,
		ExpectedVersion: 0,
		Payload:         requestPayload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := worker.js.Publish(ctx, stepRequestedSubject, duplicateEnvelope, jetstream.WithMsgID(uuid.NewString())); err != nil {
		t.Fatal(err)
	}

	stoppedFor := 100 * time.Millisecond
	time.Sleep(stoppedFor)
	deadline := time.Now().Add(harnessDrainBound)
	drainStarted := time.Now()
	consumeContext, err := consumer.Consume(func(msg jetstream.Msg) {
		worker.handleMessage(ctx, msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer consumeContext.Stop()

	waitForBacklog(t, deadline, 200*time.Millisecond, func() bool {
		status := queryString(t, db, "SELECT status FROM operation_steps WHERE id = $1", stepID)
		return status == string(engine.StepSucceeded)
	}, "backlogged step did not succeed before the harness drain bound")
	waitForBacklog(t, deadline, 200*time.Millisecond, func() bool {
		info, err := consumer.Info(ctx)
		return err == nil && info.NumPending == 0 && info.NumAckPending == 0
	}, "backlogged commands were not acknowledged before the harness drain bound")

	if elapsed := time.Since(drainStarted); elapsed > harnessDrainBound {
		t.Fatalf("drain took %s, harness bound is %s", elapsed, harnessDrainBound)
	}
	if calls := runner.count(); calls != 1 {
		t.Fatalf("duplicate commands produced %d executions, want 1", calls)
	}
	if leases := queryInt(t, db, "SELECT count(*) FROM worker_leases WHERE step_id = $1", stepID); leases != 1 {
		t.Fatalf("duplicate commands produced %d leases, want 1", leases)
	}
	if completions := queryInt(t, db,
		"SELECT count(*) FROM outbox_events WHERE idempotency_key = $1 AND message_type = $2",
		"step-completed:"+stepID, stepCompletedSubject); completions != 1 {
		t.Fatalf("duplicate commands produced %d completion events, want 1", completions)
	}
	if version := queryInt(t, db, "SELECT version FROM operation_steps WHERE id = $1", stepID); version != 1 {
		t.Fatalf("step version=%d, want 1", version)
	}

	// A late duplicate after success must also be acknowledged without a new
	// provider call or completion event.
	if _, err := worker.js.Publish(ctx, stepRequestedSubject, duplicateEnvelope, jetstream.WithMsgID(uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	waitForBacklog(t, deadline, 200*time.Millisecond, func() bool {
		info, err := consumer.Info(ctx)
		return err == nil && info.NumPending == 0 && info.NumAckPending == 0
	}, "late duplicate was not acknowledged")
	if calls := runner.count(); calls != 1 {
		t.Fatalf("late duplicate produced %d executions, want 1", calls)
	}
	if completions := queryInt(t, db,
		"SELECT count(*) FROM outbox_events WHERE idempotency_key = $1 AND message_type = $2",
		"step-completed:"+stepID, stepCompletedSubject); completions != 1 {
		t.Fatalf("late duplicate produced %d completion events, want 1", completions)
	}
}

func queryString(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	var got string
	if err := db.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}
