package alert

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type AlertDBStore struct {
	db *sql.DB
}

func NewAlertDBStore(db *sql.DB) *AlertDBStore {
	return &AlertDBStore{db: db}
}

func (s *AlertDBStore) CreateRule(rule *AlertRule) error {
	labelsJSON, _ := json.Marshal(rule.Labels)
	annotationsJSON, _ := json.Marshal(rule.Annotations)
	_, err := s.db.Exec(`
		INSERT INTO alert_rules (id, tenant_scope, name, description, source_type, severity, enabled, expression_ref, labels, annotations, created_at)
		VALUES ($1, 'global', $2, NULLIF($3, ''), 'legacy-event', $4, $5, NULLIF($6,''), $7, $8, $9)`,
		rule.ID, rule.Name, rule.Description, string(rule.Severity), rule.Enabled,
		rule.Expr, labelsJSON, annotationsJSON, time.Now())
	return err
}

func (s *AlertDBStore) UpdateRule(rule *AlertRule) error {
	labelsJSON, _ := json.Marshal(rule.Labels)
	annotationsJSON, _ := json.Marshal(rule.Annotations)
	_, err := s.db.Exec(`
		UPDATE alert_rules SET name=$2, description=NULLIF($3,''), severity=$4, enabled=$5,
		       expression_ref=NULLIF($6,''), labels=$7, annotations=$8, updated_at=NOW()
		WHERE id=$1`,
		rule.ID, rule.Name, rule.Description, string(rule.Severity), rule.Enabled,
		rule.Expr, labelsJSON, annotationsJSON)
	return err
}

func (s *AlertDBStore) DeleteRule(id string) error {
	_, err := s.db.Exec(`DELETE FROM alert_rules WHERE id = $1`, id)
	return err
}

func (s *AlertDBStore) GetRule(id string) (*AlertRule, error) {
	var rule AlertRule
	var labelsJSON, annotationsJSON []byte
	var description sql.NullString

	err := s.db.QueryRow(`
		SELECT id, COALESCE(name,''), description, severity, enabled, COALESCE(expression_ref,''),
		       EXTRACT(EPOCH FROM duration), labels, annotations, created_at
		FROM alert_rules WHERE id = $1`, id).
		Scan(&rule.ID, &rule.Name, &description, &rule.Severity, &rule.Enabled,
			&rule.Expr, newDurationScanner(&rule.Duration), &labelsJSON, &annotationsJSON, &rule.CreatedAt)
	if err != nil {
		return nil, err
	}
	if description.Valid {
		rule.Description = description.String
	}
	json.Unmarshal(labelsJSON, &rule.Labels)
	json.Unmarshal(annotationsJSON, &rule.Annotations)
	return &rule, nil
}

func (s *AlertDBStore) ListRules() ([]AlertRule, error) {
	rows, err := s.db.Query(`
		SELECT id, COALESCE(name,''), description, severity, enabled, COALESCE(expression_ref,''),
		       EXTRACT(EPOCH FROM duration), labels, annotations, created_at
		FROM alert_rules ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []AlertRule
	for rows.Next() {
		var rule AlertRule
		var labelsJSON, annotationsJSON []byte
		var description sql.NullString
		if err := rows.Scan(&rule.ID, &rule.Name, &description, &rule.Severity, &rule.Enabled,
			&rule.Expr, newDurationScanner(&rule.Duration), &labelsJSON, &annotationsJSON, &rule.CreatedAt); err != nil {
			continue
		}
		if description.Valid {
			rule.Description = description.String
		}
		json.Unmarshal(labelsJSON, &rule.Labels)
		json.Unmarshal(annotationsJSON, &rule.Annotations)
		rules = append(rules, rule)
	}
	return rules, nil
}

func (s *AlertDBStore) CreateEvent(event *AlertEvent) error {
	labelsJSON, _ := json.Marshal(event.Labels)
	annotationsJSON, _ := json.Marshal(event.Annotations)
	_, err := s.db.Exec(`
		INSERT INTO alert_instances (id, tenant_id, rule_id, source, severity, fingerprint, state, summary,
			first_seen_at, last_seen_at, resolved_at, acknowledged_by, labels, source_ref)
		VALUES ($1, COALESCE(NULLIF($2,''),'global'), NULLIF($3,'')::uuid, 'legacy-event', $4,
			$1, $5, $6, $7, $7, $8, NULLIF($9,''), $10, $11)`,
		event.ID, event.Labels["tenant_id"], event.RuleID, string(event.Severity), string(event.Status),
		event.Message, event.StartedAt, event.ResolvedAt, event.AcknowledgedBy, labelsJSON, string(annotationsJSON))
	return err
}

func (s *AlertDBStore) UpsertEvent(tenantID, fingerprint string, event *AlertEvent) error {
	return s.UpsertSourceEvent(context.Background(), tenantID, "alertmanager", fingerprint, event)
}

func (s *AlertDBStore) UpsertSourceEvent(ctx context.Context, tenantID, source, fingerprint string, event *AlertEvent) error {
	labelsJSON, _ := json.Marshal(event.Labels)
	annotationsJSON, _ := json.Marshal(event.Annotations)
	return s.db.QueryRowContext(ctx, `
		INSERT INTO alert_instances (tenant_id, source, severity, fingerprint, state, summary,
			first_seen_at, last_seen_at, resolved_at, labels, source_ref)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, $9, $10)
		ON CONFLICT (tenant_id, fingerprint) WHERE state != 'resolved'
		DO UPDATE SET
			state = CASE WHEN alert_instances.state IN ('acknowledged','silenced') AND EXCLUDED.state = 'firing'
				THEN alert_instances.state ELSE EXCLUDED.state END,
			last_seen_at = EXCLUDED.last_seen_at,
			resolved_at = EXCLUDED.resolved_at,
			severity = EXCLUDED.severity,
			summary = EXCLUDED.summary,
			labels = EXCLUDED.labels,
			occurrence_count = alert_instances.occurrence_count + CASE WHEN EXCLUDED.state = 'firing' THEN 1 ELSE 0 END
		RETURNING id`,
		tenantID, source, string(event.Severity), fingerprint, string(event.Status), event.Message,
		event.StartedAt, event.ResolvedAt, labelsJSON, string(annotationsJSON)).Scan(&event.ID)
}

func (s *AlertDBStore) EnqueueNotificationJobs(ctx context.Context, event *AlertEvent) error {
	if event.Labels["tenant_id"] == "" || event.Status == StatusSilenced {
		return nil
	}
	labels := make(map[string]string, len(event.Labels)+1)
	for key, value := range event.Labels {
		labels[key] = value
	}
	labels["alert_id"] = event.ID
	silenced, err := s.activeSilenceMatches(ctx, event.Labels["tenant_id"], labels)
	if err != nil {
		return err
	}
	if silenced {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.tenant_scope, p.matchers, p.contact_group_id, p.channels, p.recovery_notification
		FROM notification_policies p JOIN contact_groups cg ON cg.id = p.contact_group_id
		WHERE cg.tenant_id = $1
		ORDER BY CASE p.tenant_scope WHEN 'project' THEN 0 WHEN 'tenant' THEN 1 ELSE 2 END, p.created_at`, event.Labels["tenant_id"])
	if err != nil {
		return err
	}
	defer rows.Close()
	var policy NotificationPolicy
	for rows.Next() {
		var matchersJSON, channelsJSON []byte
		if err := rows.Scan(&policy.ID, &policy.TenantScope, &matchersJSON, &policy.ContactGroupID, &channelsJSON, &policy.RecoveryNotification); err != nil {
			return err
		}
		if err := json.Unmarshal(matchersJSON, &policy.Matchers); err != nil {
			continue
		}
		if err := json.Unmarshal(channelsJSON, &policy.Channels); err != nil {
			continue
		}
		if policyMatches(policy.Matchers, labels) {
			break
		}
		policy.ID = ""
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if policy.ID == "" || (event.Status == StatusResolved && !policy.RecoveryNotification) {
		return nil
	}
	priority := 50
	if event.Severity == SeverityCritical {
		priority = 90
	} else if event.Severity == SeverityInfo {
		priority = 20
	}
	snapshot, _ := json.Marshal(map[string]any{
		"policyId": policy.ID, "contactGroupId": policy.ContactGroupID,
		"channels": policy.Channels, "scope": policy.TenantScope,
	})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, channelType := range policy.Channels {
		var channelID string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM notification_channels WHERE tenant_id=$1 AND type=$2 AND enabled LIMIT 1`,
			event.Labels["tenant_id"], channelType).Scan(&channelID); err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return err
		}
		sum := sha256.Sum256([]byte(event.ID + "|" + channelID + "|" + string(event.Status)))
		key := hex.EncodeToString(sum[:])
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO notification_jobs (alert_id, policy_snapshot, channel_id, idempotency_key, priority, scheduled_at, state)
			VALUES ($1, $2, $3, $4, $5, now(), 'pending')
			ON CONFLICT (idempotency_key) DO NOTHING`,
			event.ID, snapshot, channelID, key, priority); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *AlertDBStore) activeSilenceMatches(ctx context.Context, tenantID string, labels map[string]string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT matchers FROM silences
		WHERE tenant_id=$1 AND status='active' AND starts_at<=now() AND ends_at>now()`, tenantID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var matchers []NotificationMatcher
		if err := json.Unmarshal(raw, &matchers); err != nil {
			continue
		}
		if policyMatches(matchers, labels) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *AlertDBStore) ListActiveSourceEvents(ctx context.Context, source string) ([]AlertEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, severity, state, summary, labels, COALESCE(source_ref,'{}'), first_seen_at, fingerprint
		FROM alert_instances WHERE source=$1 AND state!='resolved' ORDER BY first_seen_at`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []AlertEvent
	for rows.Next() {
		var event AlertEvent
		var tenantID, labelsJSON, annotationsJSON []byte
		if err := rows.Scan(&event.ID, &tenantID, &event.Severity, &event.Status, &event.Message, &labelsJSON, &annotationsJSON, &event.StartedAt, &event.Fingerprint); err != nil {
			return nil, err
		}
		json.Unmarshal(labelsJSON, &event.Labels)
		json.Unmarshal(annotationsJSON, &event.Annotations)
		if event.Labels == nil {
			event.Labels = map[string]string{}
		}
		event.Labels["tenant_id"] = string(tenantID)
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *AlertDBStore) ListAlertDeliveries(ctx context.Context, tenantID, alertID string) ([]AlertDelivery, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT dr.id, n.type, dr.destination_masked, dr.state, dr.attempt_count,
		       COALESCE(dr.last_error_class,''), dr.created_at, dr.delivered_at
		FROM delivery_records dr
		JOIN notification_jobs j ON j.id = dr.job_id
		JOIN notification_channels n ON n.id = j.channel_id
		JOIN alert_instances a ON a.id = j.alert_id
		WHERE a.id=$1 AND a.tenant_id=$2
		ORDER BY dr.created_at DESC`, alertID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var deliveries []AlertDelivery
	for rows.Next() {
		var item AlertDelivery
		var deliveredAt sql.NullTime
		if err := rows.Scan(&item.ID, &item.ChannelType, &item.DestinationMasked, &item.State, &item.AttemptCount,
			&item.LastErrorClass, &item.CreatedAt, &deliveredAt); err != nil {
			return nil, err
		}
		if deliveredAt.Valid {
			value := deliveredAt.Time
			item.DeliveredAt = &value
		}
		deliveries = append(deliveries, item)
	}
	return deliveries, rows.Err()
}

func (s *AlertDBStore) UpdateEvent(event *AlertEvent) error {
	_, err := s.db.Exec(`
		UPDATE alert_instances SET state=$2, resolved_at=$3, acknowledged_by=NULLIF($4,''), assignee_id=NULLIF($5,''), updated_at=now() WHERE id=$1`,
		event.ID, string(event.Status), event.ResolvedAt, event.AcknowledgedBy, event.AssigneeID)
	return err
}

func (s *AlertDBStore) GetEvent(id string) (*AlertEvent, error) {
	var event AlertEvent
	var labelsJSON, annotationsJSON []byte
	var resolvedAt sql.NullTime
	var acknowledgedBy sql.NullString

	err := s.db.QueryRow(`
		SELECT a.id, COALESCE(a.rule_id::text,''), COALESCE(r.name,''), a.severity, a.state,
		       a.summary, a.labels, COALESCE(a.source_ref,'{}'), 0, a.first_seen_at,
		       a.resolved_at, a.acknowledged_by, a.assignee_id,
		       COALESCE(a.resource_ref,''), COALESCE(a.operation_id::text,''), COALESCE(a.runbook_ref,'')
		FROM alert_instances a LEFT JOIN alert_rules r ON r.id=a.rule_id WHERE a.id = $1`, id).
		Scan(&event.ID, &event.RuleID, &event.RuleName, &event.Severity, &event.Status,
			&event.Message, &labelsJSON, &annotationsJSON, &event.Value, &event.StartedAt,
			&resolvedAt, &acknowledgedBy, &event.AssigneeID, &event.ResourceRef, &event.OperationID, &event.RunbookRef)
	if err != nil {
		return nil, err
	}
	if resolvedAt.Valid {
		event.ResolvedAt = &resolvedAt.Time
	}
	if acknowledgedBy.Valid {
		event.AcknowledgedBy = acknowledgedBy.String
	}
	json.Unmarshal(labelsJSON, &event.Labels)
	json.Unmarshal(annotationsJSON, &event.Annotations)
	return &event, nil
}

func (s *AlertDBStore) ListEvents(severity Severity, status Status, limit int) ([]AlertEvent, error) {
	query := `SELECT a.id, COALESCE(a.rule_id::text,''), COALESCE(r.name,''), a.severity, a.state,
		a.summary, a.labels, '{}'::jsonb, 0, a.first_seen_at, a.resolved_at, a.acknowledged_by,
		COALESCE(a.assignee_id,''), COALESCE(a.resource_ref,''), COALESCE(a.operation_id::text,''), COALESCE(a.runbook_ref,'')
		FROM alert_instances a LEFT JOIN alert_rules r ON r.id=a.rule_id WHERE 1=1`
	args := []any{}
	argIdx := 1

	if severity != "" {
		query += fmt.Sprintf(" AND severity=$%d", argIdx)
		args = append(args, string(severity))
		argIdx++
	}
	if status != "" {
		query += fmt.Sprintf(" AND a.state=$%d", argIdx)
		args = append(args, string(status))
		argIdx++
	}
	query += " ORDER BY first_seen_at DESC"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, limit)
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []AlertEvent
	for rows.Next() {
		var event AlertEvent
		var labelsJSON, annotationsJSON []byte
		var resolvedAt sql.NullTime
		var acknowledgedBy sql.NullString
		if err := rows.Scan(&event.ID, &event.RuleID, &event.RuleName, &event.Severity, &event.Status,
			&event.Message, &labelsJSON, &annotationsJSON, &event.Value, &event.StartedAt,
			&resolvedAt, &acknowledgedBy, &event.AssigneeID, &event.ResourceRef, &event.OperationID, &event.RunbookRef); err != nil {
			continue
		}
		if resolvedAt.Valid {
			event.ResolvedAt = &resolvedAt.Time
		}
		if acknowledgedBy.Valid {
			event.AcknowledgedBy = acknowledgedBy.String
		}
		json.Unmarshal(labelsJSON, &event.Labels)
		json.Unmarshal(annotationsJSON, &event.Annotations)
		events = append(events, event)
	}
	return events, nil
}

func (s *AlertDBStore) SilenceEvent(ctx context.Context, tenantID, alertID, actor, reason string, now, endsAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE alert_instances SET state='silenced', version=version+1, updated_at=$1 WHERE id=$2 AND tenant_id=$3 AND state!='resolved'`, now, alertID, tenantID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	matchers, _ := json.Marshal([]map[string]any{{"name": "alert_id", "value": alertID}})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO silences (tenant_id, matchers, starts_at, ends_at, reason, created_by, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $3, $3)`, tenantID, matchers, now, endsAt, reason, actor); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *AlertDBStore) CreateNotification(n *Notification) error {
	return errors.New("legacy notification persistence is retired; use canonical notification policies and jobs")
}

func (s *AlertDBStore) ListNotifications(eventID string) ([]Notification, error) {
	return []Notification{}, nil
}

func (s *AlertDBStore) Migrate() error {
	var canonical bool
	if err := s.db.QueryRow(`SELECT to_regclass('alert_rules') IS NOT NULL
		AND to_regclass('alert_instances') IS NOT NULL
		AND to_regclass('notification_policies') IS NOT NULL
		AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='alert_rules' AND column_name='metric_kind')`).Scan(&canonical); err != nil {
		return fmt.Errorf("verify canonical alert migrations: %w", err)
	}
	if !canonical {
		return errors.New("canonical alert migrations are not installed")
	}
	return nil
}

var _ AlertStore = (*AlertDBStore)(nil)

type durationScanner struct{ value *string }

func newDurationScanner(value *string) durationScanner { return durationScanner{value: value} }

func (s durationScanner) Scan(src any) error {
	var seconds float64
	switch value := src.(type) {
	case float64:
		seconds = value
	case []byte:
		if _, err := fmt.Sscan(string(value), &seconds); err != nil {
			return err
		}
	case string:
		if _, err := fmt.Sscan(value, &seconds); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported duration seconds type %T", src)
	}
	*s.value = time.Duration(seconds * float64(time.Second)).String()
	return nil
}
