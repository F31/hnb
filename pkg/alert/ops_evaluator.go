package alert

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	SourceOpsEvaluator      = "ops-evaluator"
	opsOutboxBacklogMinAge  = 5 * time.Minute
	opsOutboxBacklogMinimum = 100
	opsFailureWindow        = 15 * time.Minute
	opsFailureBurstMinimum  = 3
	opsConsumerStaleAfter   = 5 * time.Minute
	opsBindingStuckAfter    = 30 * time.Minute
)

type OpsEvaluator struct {
	db              *sql.DB
	manager         *AlertManager
	interval        time.Duration
	natsConnected   func() bool
	harborHealthURL string
	client          *http.Client
	natsDownSince   time.Time
	harborDownSince time.Time
}

func NewOpsEvaluator(db *sql.DB, manager *AlertManager, interval time.Duration) *OpsEvaluator {
	return &OpsEvaluator{db: db, manager: manager, interval: interval, client: &http.Client{Timeout: 5 * time.Second}}
}

func (e *OpsEvaluator) WithNATSStatus(connected func() bool) *OpsEvaluator {
	e.natsConnected = connected
	return e
}

func (e *OpsEvaluator) WithHarborHealth(url string) *OpsEvaluator {
	e.harborHealthURL = strings.TrimSpace(url)
	return e
}

func (e *OpsEvaluator) Run(ctx context.Context) {
	if e.interval <= 0 {
		return
	}
	if err := e.evaluate(ctx, time.Now().UTC()); err != nil {
		log.Printf("[ops-alert] initial evaluation: %v", err)
	}
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := e.evaluate(ctx, time.Now().UTC()); err != nil {
				log.Printf("[ops-alert] evaluation: %v", err)
			}
		}
	}
}

func (e *OpsEvaluator) evaluate(ctx context.Context, now time.Time) error {
	current := map[string]AlertEvent{}
	if err := e.evaluateTargets(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateNodes(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateCNI(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateProviderBindings(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateOutbox(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateOperationFailures(ctx, now, current); err != nil {
		return err
	}
	if err := e.evaluateConsumerCheckpoints(ctx, now, current); err != nil {
		return err
	}
	e.evaluateNATS(now, current)
	if err := e.evaluateHarbor(ctx, now, current); err != nil {
		return err
	}
	active, err := e.manager.ListActiveSourceEvents(ctx, SourceOpsEvaluator)
	if err != nil {
		return err
	}
	for _, event := range active {
		key := event.Labels["tenant_id"] + "|" + event.Fingerprint
		if _, ok := current[key]; ok {
			continue
		}
		resolvedAt := now
		event.Status = StatusResolved
		event.ResolvedAt = &resolvedAt
		if err := e.manager.IngestSourceEvent(event.Labels["tenant_id"], SourceOpsEvaluator, event.Fingerprint, &event); err != nil {
			log.Printf("[ops-alert] resolve %s: %v", event.Fingerprint, err)
		}
	}
	for _, event := range current {
		if err := e.manager.IngestSourceEvent(event.Labels["tenant_id"], SourceOpsEvaluator, event.Fingerprint, &event); err != nil {
			log.Printf("[ops-alert] fire %s: %v", event.Fingerprint, err)
		}
	}
	return nil
}

func (e *OpsEvaluator) evaluateTargets(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT tenant_id, id::text, name, status, observed_at, stale_threshold_seconds
		FROM runtime_targets
		WHERE is_active AND status <> 'decommissioned'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID, targetID, name, status string
		var observedAt sql.NullTime
		var threshold int
		if err := rows.Scan(&tenantID, &targetID, &name, &status, &observedAt, &threshold); err != nil {
			return err
		}
		if !targetIsStale(status, observedAt, threshold, now) {
			continue
		}
		event := targetStaleEvent(tenantID, targetID, name, status, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateNodes(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT rt.tenant_id, rt.id::text, n.name, n.node_status, n.role
		FROM runtime_target_nodes n JOIN runtime_targets rt ON rt.id = n.target_id
		WHERE rt.is_active AND n.node_status <> 'Ready'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID, targetID, name, status, role string
		if err := rows.Scan(&tenantID, &targetID, &name, &status, &role); err != nil {
			return err
		}
		event := nodeNotReadyEvent(tenantID, targetID, name, status, role, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateCNI(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT rt.tenant_id, rt.id::text, rt.name, cs.cni_count
		FROM runtime_targets rt
		JOIN LATERAL (
			SELECT COALESCE(array_length(cni_plugins, 1), 0)::int AS cni_count, observed_at
			FROM capability_snapshots WHERE target_id = rt.id ORDER BY observed_at DESC LIMIT 1
		) cs ON true
		WHERE rt.target_type='kubernetes' AND rt.is_active AND rt.status IN ('online','degraded')
		  AND cs.observed_at >= $1 AND cs.cni_count = 0`, now.Add(-10*time.Minute))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID, targetID, name string
		var count int
		if err := rows.Scan(&tenantID, &targetID, &name, &count); err != nil {
			return err
		}
		event := cniMissingEvent(tenantID, targetID, name, count, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateProviderBindings(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT COALESCE(rt.tenant_id, 'global'), pb.cluster_id, pb.provider, pb.phase, pb.version, COALESCE(pb.last_error, ''), pb.updated_at
		FROM provider_bindings pb
		LEFT JOIN runtime_targets rt ON rt.id::text = pb.cluster_id
		WHERE pb.phase = 'degraded'
		   OR (pb.phase IN ('pending', 'installing') AND pb.updated_at < $1)`, now.Add(-opsBindingStuckAfter))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID, clusterID, provider, phase, version, lastError string
		var updatedAt time.Time
		if err := rows.Scan(&tenantID, &clusterID, &provider, &phase, &version, &lastError, &updatedAt); err != nil {
			return err
		}
		event := providerBindingEvent(tenantID, clusterID, provider, phase, version, lastError, updatedAt, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateOutbox(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT tenant_id, count(*)
		FROM outbox_events
		WHERE status IN ('pending', 'failed') AND occurred_at < $1
		GROUP BY tenant_id HAVING count(*) >= $2`, now.Add(-opsOutboxBacklogMinAge), opsOutboxBacklogMinimum)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID string
		var count int
		if err := rows.Scan(&tenantID, &count); err != nil {
			return err
		}
		event := outboxBacklogEvent(tenantID, count, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateOperationFailures(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT tenant_id, count(*)
		FROM operations
		WHERE status='failed' AND COALESCE(completed_at, updated_at) >= $1
		GROUP BY tenant_id HAVING count(*) >= $2`, now.Add(-opsFailureWindow), opsFailureBurstMinimum)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID string
		var count int
		if err := rows.Scan(&tenantID, &count); err != nil {
			return err
		}
		event := operationFailuresEvent(tenantID, count, now)
		current[tenantID+"|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateConsumerCheckpoints(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	rows, err := e.db.QueryContext(ctx, `
		SELECT consumer_name, stream_name, processed_at
		FROM consumer_checkpoints WHERE processed_at < $1`, now.Add(-opsConsumerStaleAfter))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var consumerName, streamName string
		var processedAt time.Time
		if err := rows.Scan(&consumerName, &streamName, &processedAt); err != nil {
			return err
		}
		event := consumerStalledEvent(consumerName, streamName, processedAt, now)
		current["global|"+event.Fingerprint] = event
	}
	return rows.Err()
}

func (e *OpsEvaluator) evaluateNATS(now time.Time, current map[string]AlertEvent) {
	if e.natsConnected == nil {
		return
	}
	if e.natsConnected() {
		e.natsDownSince = time.Time{}
		return
	}
	if e.natsDownSince.IsZero() {
		e.natsDownSince = now
		return
	}
	if now.Sub(e.natsDownSince) < 30*time.Second {
		return
	}
	event := natsDisconnectedEvent(now)
	current["global|"+event.Fingerprint] = event
}

func (e *OpsEvaluator) evaluateHarbor(ctx context.Context, now time.Time, current map[string]AlertEvent) error {
	if e.harborHealthURL == "" {
		return nil
	}
	u, err := url.Parse(e.harborHealthURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("Harbor health URL must be http(s)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.harborHealthURL, nil)
	if err != nil {
		return err
	}
	resp, err := e.client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			e.harborDownSince = time.Time{}
			return nil
		}
	}
	if e.harborDownSince.IsZero() {
		e.harborDownSince = now
		return nil
	}
	if now.Sub(e.harborDownSince) < time.Minute {
		return nil
	}
	event := harborDownEvent(now)
	current["global|"+event.Fingerprint] = event
	return nil
}

func targetIsStale(status string, observedAt sql.NullTime, thresholdSeconds int, now time.Time) bool {
	if status == "offline" {
		return true
	}
	if !observedAt.Valid {
		return true
	}
	if thresholdSeconds <= 0 {
		thresholdSeconds = 300
	}
	return now.Sub(observedAt.Time) > time.Duration(thresholdSeconds)*time.Second
}

func targetStaleEvent(tenantID, targetID, name, status string, now time.Time) AlertEvent {
	severity := SeverityWarning
	if status == "offline" {
		severity = SeverityCritical
	}
	return AlertEvent{
		Fingerprint: "ops-target-stale:" + targetID,
		RuleName:    "Target Stale",
		Severity:    severity, Status: StatusFiring,
		Message:     fmt.Sprintf("Runtime target %s is %s or has not reported within its freshness threshold", name, status),
		Labels:      map[string]string{"tenant_id": tenantID, "target_id": targetID, "target_name": name, "status": status},
		Annotations: map[string]string{"runbook_url": "/runbooks/slo-capacity-certificate"},
		ResourceRef: targetID, StartedAt: now,
	}
}

func nodeNotReadyEvent(tenantID, targetID, name, status, role string, now time.Time) AlertEvent {
	severity := SeverityWarning
	if role == "control_plane" {
		severity = SeverityCritical
	}
	return AlertEvent{
		Fingerprint: "ops-node-notready:" + targetID + ":" + name,
		RuleName:    "Node NotReady",
		Severity:    severity, Status: StatusFiring,
		Message:     fmt.Sprintf("Node %s in target %s is %s", name, targetID, status),
		Labels:      map[string]string{"tenant_id": tenantID, "target_id": targetID, "node_name": name, "node_status": status, "role": role},
		ResourceRef: targetID, StartedAt: now,
	}
}

func providerBindingEvent(tenantID, clusterID, provider, phase, version, lastError string, updatedAt, now time.Time) AlertEvent {
	kind := "stuck"
	severity := SeverityWarning
	ruleName := "Provider Binding Stuck"
	message := fmt.Sprintf("Provider binding %s on target %s is %s since %s", provider, clusterID, phase, updatedAt.UTC().Format(time.RFC3339))
	if phase == "degraded" {
		kind = "degraded"
		severity = SeverityCritical
		ruleName = "Provider Binding Degraded"
		message = fmt.Sprintf("Provider binding %s on target %s is degraded: %s", provider, clusterID, lastError)
	}
	return AlertEvent{
		Fingerprint: "ops-provider-binding-" + kind + ":" + clusterID + ":" + provider,
		RuleName:    ruleName,
		Severity:    severity, Status: StatusFiring, Message: message,
		Labels:      map[string]string{"tenant_id": tenantID, "target_id": clusterID, "provider": provider, "phase": phase, "version": version},
		Annotations: map[string]string{"runbook_url": "/runbooks/production-lifecycle"},
		ResourceRef: clusterID, StartedAt: now,
	}
}

func outboxBacklogEvent(tenantID string, count int, now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-outbox-backlog:" + tenantID,
		RuleName:    "Outbox Backlog",
		Severity:    SeverityWarning, Status: StatusFiring,
		Message:   fmt.Sprintf("Outbox has %d pending or failed events older than %s", count, opsOutboxBacklogMinAge),
		Labels:    map[string]string{"tenant_id": tenantID, "backlog_count": fmt.Sprintf("%d", count)},
		StartedAt: now,
	}
}

func cniMissingEvent(tenantID, targetID, name string, count int, now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-cni-missing:" + targetID,
		RuleName:    "CNI Missing",
		Severity:    SeverityWarning, Status: StatusFiring,
		Message:     "Target " + name + " has no CNI plugins in its latest capability snapshot",
		Labels:      map[string]string{"tenant_id": tenantID, "target_id": targetID, "target_name": name, "cni_count": fmt.Sprintf("%d", count)},
		ResourceRef: targetID, StartedAt: now,
	}
}

func natsDisconnectedEvent(now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-nats-disconnected",
		RuleName:    "NATS Disconnected",
		Severity:    SeverityCritical, Status: StatusFiring,
		Message:   "alert-manager is disconnected from NATS",
		Labels:    map[string]string{"tenant_id": "global", "component": "nats"},
		StartedAt: now,
	}
}

func harborDownEvent(now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-harbor-unhealthy",
		RuleName:    "Harbor Unhealthy",
		Severity:    SeverityCritical, Status: StatusFiring,
		Message:   "Harbor health probe has failed for more than 1 minute",
		Labels:    map[string]string{"tenant_id": "global", "component": "harbor"},
		StartedAt: now,
	}
}

func operationFailuresEvent(tenantID string, count int, now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-operation-failures:" + tenantID,
		RuleName:    "Provider/Operation Failures",
		Severity:    SeverityWarning, Status: StatusFiring,
		Message:   fmt.Sprintf("%d operations failed in the last %s", count, opsFailureWindow),
		Labels:    map[string]string{"tenant_id": tenantID, "failure_count": fmt.Sprintf("%d", count)},
		StartedAt: now,
	}
}

func consumerStalledEvent(consumerName, streamName string, processedAt, now time.Time) AlertEvent {
	return AlertEvent{
		Fingerprint: "ops-consumer-stalled:" + consumerName + ":" + streamName,
		RuleName:    "JetStream Consumer Stalled",
		Severity:    SeverityWarning, Status: StatusFiring,
		Message:   fmt.Sprintf("Consumer %s on stream %s has not checkpointed since %s", consumerName, streamName, processedAt.UTC().Format(time.RFC3339)),
		Labels:    map[string]string{"tenant_id": "global", "consumer_name": consumerName, "stream_name": streamName},
		StartedAt: now,
	}
}
