package alert

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTargetIsStale(t *testing.T) {
	now := time.Now().UTC()
	if !targetIsStale("offline", sql.NullTime{Valid: true, Time: now}, 300, now) {
		t.Fatal("offline target was not stale")
	}
	if !targetIsStale("online", sql.NullTime{}, 300, now) {
		t.Fatal("target without observation was not stale")
	}
	if targetIsStale("online", sql.NullTime{Valid: true, Time: now.Add(-time.Minute)}, 300, now) {
		t.Fatal("fresh target was stale")
	}
	if !targetIsStale("online", sql.NullTime{Valid: true, Time: now.Add(-10 * time.Minute)}, 300, now) {
		t.Fatal("old target was not stale")
	}
}

func TestOpsAlertEventsCarryTenantAndResourceIdentity(t *testing.T) {
	now := time.Now().UTC()
	target := targetStaleEvent("tenant-a", "target-a", "prod-a", "offline", now)
	if target.Severity != SeverityCritical || target.Fingerprint != "ops-target-stale:target-a" || target.Labels["tenant_id"] != "tenant-a" {
		t.Fatalf("target event = %+v", target)
	}
	node := nodeNotReadyEvent("tenant-a", "target-a", "node-a", "NotReady", "control_plane", now)
	if node.Severity != SeverityCritical || node.Labels["node_status"] != "NotReady" || node.Fingerprint == "" {
		t.Fatalf("node event = %+v", node)
	}
	outbox := outboxBacklogEvent("tenant-a", 101, now)
	if outbox.Fingerprint != "ops-outbox-backlog:tenant-a" || outbox.Labels["backlog_count"] != "101" {
		t.Fatalf("outbox event = %+v", outbox)
	}
	failures := operationFailuresEvent("tenant-a", 3, now)
	if failures.Fingerprint != "ops-operation-failures:tenant-a" || failures.Labels["failure_count"] != "3" {
		t.Fatalf("failure event = %+v", failures)
	}
	consumer := consumerStalledEvent("billing", "HNB_COMMANDS", now.Add(-10*time.Minute), now)
	if consumer.Fingerprint != "ops-consumer-stalled:billing:HNB_COMMANDS" || consumer.Labels["stream_name"] != "HNB_COMMANDS" {
		t.Fatalf("consumer event = %+v", consumer)
	}
}

func TestOpsEvaluatorQueriesProjectedState(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectQuery("FROM runtime_targets").WillReturnRows(
		sqlmock.NewRows([]string{"tenant_id", "id", "name", "status", "observed_at", "threshold"}).
			AddRow("tenant-a", "target-a", "prod-a", "offline", nil, 300).
			AddRow("tenant-b", "target-b", "prod-b", "online", now.Add(-time.Minute), 300))
	ev := &OpsEvaluator{db: db}
	current := map[string]AlertEvent{}
	if err := ev.evaluateTargets(context.Background(), now, current); err != nil {
		t.Fatal(err)
	}
	if len(current) != 1 || current["tenant-a|ops-target-stale:target-a"].Severity != SeverityCritical {
		t.Fatalf("current = %+v", current)
	}

	mock.ExpectQuery("FROM operations").WillReturnRows(
		sqlmock.NewRows([]string{"tenant_id", "count"}).AddRow("tenant-a", 4))
	if err := ev.evaluateOperationFailures(context.Background(), now, current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["tenant-a|ops-operation-failures:tenant-a"]; !ok {
		t.Fatal("operation failure alert missing")
	}

	mock.ExpectQuery("FROM consumer_checkpoints").WillReturnRows(
		sqlmock.NewRows([]string{"consumer", "stream", "processed"}).AddRow("billing", "HNB_COMMANDS", now.Add(-time.Hour)))
	if err := ev.evaluateConsumerCheckpoints(context.Background(), now, current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["global|ops-consumer-stalled:billing:HNB_COMMANDS"]; !ok {
		t.Fatal("consumer stall alert missing")
	}
	mock.ExpectQuery("FROM runtime_targets rt").WillReturnRows(
		sqlmock.NewRows([]string{"tenant_id", "id", "name", "cni_count"}).AddRow("tenant-a", "target-a", "prod-a", 0))
	if err := ev.evaluateCNI(context.Background(), now, current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["tenant-a|ops-cni-missing:target-a"]; !ok {
		t.Fatal("CNI missing alert missing")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNATSAndHarborHealthNeedSustainedFailure(t *testing.T) {
	now := time.Now().UTC()
	connected := false
	evaluator := NewOpsEvaluator(nil, nil, time.Minute).WithNATSStatus(func() bool { return connected })
	current := map[string]AlertEvent{}
	evaluator.evaluateNATS(now, current)
	if len(current) != 0 {
		t.Fatal("NATS alert fired on first failure")
	}
	evaluator.evaluateNATS(now.Add(31*time.Second), current)
	if _, ok := current["global|ops-nats-disconnected"]; !ok {
		t.Fatal("NATS alert missing after sustained disconnect")
	}
	connected = true
	evaluator.evaluateNATS(now.Add(time.Minute), current)
	current = map[string]AlertEvent{}
	evaluator.evaluateNATS(now.Add(2*time.Minute), current)
	if _, ok := current["global|ops-nats-disconnected"]; ok {
		t.Fatal("NATS alert did not clear after reconnect")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	healthy := NewOpsEvaluator(nil, nil, time.Minute).WithHarborHealth(server.URL)
	healthy.evaluateHarbor(context.Background(), now, current)
	if _, ok := current["global|ops-harbor-unhealthy"]; ok {
		t.Fatal("Harbor alert fired on first failure")
	}
	if err := healthy.evaluateHarbor(context.Background(), now.Add(time.Minute), current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["global|ops-harbor-unhealthy"]; !ok {
		t.Fatal("Harbor alert missing after sustained failure")
	}
}

func TestNATSAndHarborHealthAlertsRequireSustainedFailure(t *testing.T) {
	now := time.Now().UTC()
	connected := false
	evaluator := NewOpsEvaluator(nil, nil, time.Minute).WithNATSStatus(func() bool { return connected })
	current := map[string]AlertEvent{}
	evaluator.evaluateNATS(now, current)
	if len(current) != 0 {
		t.Fatal("NATS alert fired on first failure")
	}
	evaluator.evaluateNATS(now.Add(45*time.Second), current)
	if _, ok := current["global|ops-nats-disconnected"]; !ok {
		t.Fatal("NATS alert missing after sustained failure")
	}
	connected = true
	current = map[string]AlertEvent{}
	evaluator.evaluateNATS(now.Add(time.Minute), current)
	if len(current) != 0 {
		t.Fatal("NATS alert did not clear after reconnect")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	harbor := NewOpsEvaluator(nil, nil, time.Minute).WithHarborHealth(server.URL)
	current = map[string]AlertEvent{}
	harbor.evaluateHarbor(context.Background(), now, current)
	if len(current) != 0 {
		t.Fatal("Harbor alert fired on first failure")
	}
	harbor.evaluateHarbor(context.Background(), now.Add(90*time.Second), current)
	if _, ok := current["global|ops-harbor-unhealthy"]; !ok {
		t.Fatal("Harbor alert missing after sustained failure")
	}
}

func TestOpsEvaluatorRaisesProviderBindingAlerts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectQuery("FROM provider_bindings").WillReturnRows(
		sqlmock.NewRows([]string{"tenant_id", "cluster_id", "provider", "phase", "version", "last_error", "updated_at"}).
			AddRow("tenant-a", "cluster-a", "cilium", "degraded", "v1.20.1", "helm failed", now.Add(-time.Minute)).
			AddRow("tenant-a", "cluster-a", "calico", "installing", "v3.32.1", "", now.Add(-time.Hour)))
	ev := &OpsEvaluator{db: db}
	current := map[string]AlertEvent{}
	if err := ev.evaluateProviderBindings(context.Background(), now, current); err != nil {
		t.Fatal(err)
	}
	if event := current["tenant-a|ops-provider-binding-degraded:cluster-a:cilium"]; event.Severity != SeverityCritical || event.Labels["provider"] != "cilium" {
		t.Fatalf("degraded event = %+v", event)
	}
	if event := current["tenant-a|ops-provider-binding-stuck:cluster-a:calico"]; event.Severity != SeverityWarning || event.Labels["phase"] != "installing" {
		t.Fatalf("stuck event = %+v", event)
	}
}
