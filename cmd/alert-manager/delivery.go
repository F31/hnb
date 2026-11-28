package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	notificationMaxAttempts = 5
	notificationRetryBase   = 30 * time.Second
)

type notificationDispatcher struct {
	db        *sql.DB
	client    *http.Client
	interval  time.Duration
	email     emailSender
	emailFrom string
	workerID  string
}

func newNotificationDispatcher(db *sql.DB, interval time.Duration, email emailSender, emailFrom string) *notificationDispatcher {
	return &notificationDispatcher{db: db, client: newWebhookClient(), interval: interval, email: email, emailFrom: emailFrom,
		workerID: fmt.Sprintf("alert-notifier-%d", time.Now().UnixNano())}
}

func (d *notificationDispatcher) Run(ctx context.Context) {
	if d.interval <= 0 {
		return
	}
	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()
	_, _ = d.db.ExecContext(ctx, `UPDATE notification_jobs SET state='pending', locked_by=NULL, locked_until=NULL WHERE state='sending' AND updated_at < now() - interval '10 minutes'`)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := d.dispatch(ctx); err != nil {
				log.Printf("[notification] dispatch: %v", err)
			}
		}
	}
}

type pendingNotification struct {
	JobID       string
	AlertID     string
	ChannelID   string
	ChannelType string
	ConfigRef   string
	TenantID    string
	Severity    string
	Status      string
	Summary     string
	Labels      []byte
	StartedAt   time.Time
	ResolvedAt  sql.NullTime
}

func (d *notificationDispatcher) dispatch(ctx context.Context) error {
	channelTypes := "'portal', 'webhook', 'sms'"
	if d.email != nil {
		channelTypes += ", 'email'"
	}
	if _, err := d.db.ExecContext(ctx, fmt.Sprintf(`
		UPDATE notification_jobs j SET state='sending', locked_by=$1,
		       locked_until=now() + interval '5 minutes', updated_at=now()
		WHERE j.id IN (
			SELECT candidate.id FROM notification_jobs candidate
			JOIN notification_channels n ON n.id = candidate.channel_id AND n.enabled
			WHERE candidate.state = 'pending' AND candidate.scheduled_at <= now() AND n.type IN (%s)
			ORDER BY candidate.priority DESC, candidate.created_at
			LIMIT 20
			FOR UPDATE SKIP LOCKED
		)`, channelTypes), d.workerID); err != nil {
		return err
	}
	rows, err := d.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT j.id, j.alert_id, j.channel_id, n.type, n.config_ref,
		       a.tenant_id, a.severity, a.state, a.summary, a.labels, a.first_seen_at, a.resolved_at
		FROM notification_jobs j
		JOIN notification_channels n ON n.id = j.channel_id AND n.enabled
		JOIN alert_instances a ON a.id = j.alert_id
		WHERE j.state = 'sending' AND j.locked_by = $1 AND n.type IN (%s)
		ORDER BY j.priority DESC, j.created_at
		LIMIT 20`, channelTypes), d.workerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending []pendingNotification
	for rows.Next() {
		var item pendingNotification
		if err := rows.Scan(&item.JobID, &item.AlertID, &item.ChannelID, &item.ChannelType, &item.ConfigRef,
			&item.TenantID, &item.Severity, &item.Status, &item.Summary, &item.Labels, &item.StartedAt, &item.ResolvedAt); err != nil {
			return err
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range pending {
		if err := d.deliver(ctx, item); err != nil {
			log.Printf("[notification] deliver job %s: %v", item.JobID, err)
		}
	}
	return nil
}

func (d *notificationDispatcher) deliver(ctx context.Context, item pendingNotification) error {
	var payload alertNotificationPayload
	payload.EventID, payload.AlertID, payload.TenantID = item.AlertID, item.AlertID, item.TenantID
	payload.Severity, payload.Status, payload.Summary, payload.StartedAt = item.Severity, item.Status, item.Summary, item.StartedAt
	json.Unmarshal(item.Labels, &payload.Labels)
	if item.ResolvedAt.Valid {
		payload.ResolvedAt = &item.ResolvedAt.Time
	}
	body, _ := json.Marshal(payload)
	destination := "portal"
	if item.ChannelType == "webhook" {
		destination = maskedDestination(item.ConfigRef)
	} else if item.ChannelType == "email" {
		destination = "email"
		if cfg, err := parseEmailConfig(item.ConfigRef); err == nil {
			if recipients, err := validateEmailRecipients(cfg.To); err == nil {
				destination = emailDestinationMasked(recipients)
			}
		}
	} else if item.ChannelType == "sms" {
		destination = smsDestinationMasked(item.ConfigRef)
	}
	recordID, attempts, err := d.ensureDelivery(ctx, item, destination)
	if err != nil {
		return err
	}
	if attempts >= notificationMaxAttempts {
		d.finishDelivery(ctx, recordID, item.JobID, "failed", "permanent_failure", 0, attempts, false)
		return fmt.Errorf("notification retry budget exhausted")
	}
	class, code := "success", 0
	switch item.ChannelType {
	case "webhook":
		class, code, err = deliverWebhook(ctx, d.client, item.ConfigRef, body)
	case "email":
		class, code, err = d.deliverEmail(ctx, item, payload)
	case "sms":
		class, code, err = deliverSMS(ctx, d.client, item.ConfigRef, payload)
	}
	if err != nil {
		retry := class == "transient_failure" && attempts+1 < notificationMaxAttempts
		d.finishDelivery(ctx, recordID, item.JobID, "failed", class, code, attempts, retry)
		return err
	}
	d.finishDelivery(ctx, recordID, item.JobID, "delivered", class, code, attempts, false)
	return nil
}

func (d *notificationDispatcher) ensureDelivery(ctx context.Context, item pendingNotification, destination string) (string, int, error) {
	var id string
	var attempts int
	err := d.db.QueryRowContext(ctx, `SELECT id, attempt_count FROM delivery_records WHERE job_id=$1 ORDER BY created_at LIMIT 1`, item.JobID).Scan(&id, &attempts)
	if err == nil {
		_, err = d.db.ExecContext(ctx, `UPDATE delivery_records SET state='sending' WHERE id=$1`, id)
		return id, attempts, err
	}
	if err != sql.ErrNoRows {
		return "", 0, err
	}
	err = d.db.QueryRowContext(ctx, `
		INSERT INTO delivery_records (job_id, channel_type, destination_masked, state)
		VALUES ($1, $2, $3, 'sending') RETURNING id`, item.JobID, item.ChannelType, destination).Scan(&id)
	return id, 0, err
}

func (d *notificationDispatcher) finishDelivery(ctx context.Context, deliveryID, jobID, state, resultClass string, responseCode, attempts int, retry bool) {
	recordState := state
	jobState := state
	var retryAt time.Time
	if retry {
		recordState = "pending"
		jobState = "pending"
		retryAt = time.Now().UTC().Add(notificationRetryDelay(attempts + 1))
	}
	_, err := d.db.ExecContext(ctx, `
		UPDATE delivery_records SET state=$2, attempt_count=attempt_count+1,
			accepted_at=CASE WHEN $2='delivered' THEN now() ELSE accepted_at END,
			delivered_at=CASE WHEN $2='delivered' THEN now() ELSE delivered_at END,
			last_error_class=CASE WHEN $2='delivered' THEN NULL ELSE $3 END,
			next_attempt_at=CASE WHEN $4 THEN $5 ELSE NULL END
		WHERE id=$1`, deliveryID, recordState, resultClass, retry, retryAt)
	if err != nil {
		log.Printf("[notification] update delivery %s: %v", deliveryID, err)
	}
	_, err = d.db.ExecContext(ctx, `
		UPDATE notification_jobs SET state=$2, scheduled_at=CASE WHEN $3 THEN $4 ELSE scheduled_at END, locked_by=NULL, locked_until=NULL, updated_at=now() WHERE id=$1`,
		jobID, jobState, retry, retryAt)
	if err != nil {
		log.Printf("[notification] update job %s: %v", jobID, err)
	}
	_, err = d.db.ExecContext(ctx, `
		INSERT INTO delivery_attempts (delivery_id, attempted_at, result_class, response_code, duration)
		VALUES ($1, now(), $2, NULLIF($3,0), '')`, deliveryID, resultClass, responseCode)
	if err != nil {
		log.Printf("[notification] record attempt %s: %v", deliveryID, err)
	}
}

func notificationRetryDelay(attempt int) time.Duration {
	delay := notificationRetryBase
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= 30*time.Minute {
			return 30 * time.Minute
		}
	}
	return delay
}

func newWebhookClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		return validateOutboundAddress(address)
	}}
	transport.DialContext = dialer.DialContext
	return &http.Client{
		Timeout: 10 * time.Second, Transport: transport,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many webhook redirects")
			}
			return nil
		},
	}
}

func validateOutboundAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("webhook resolved to an invalid address")
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return fmt.Errorf("webhook destination %s is not permitted", ip)
	}
	return nil
}

func deliverWebhook(ctx context.Context, client *http.Client, configRef string, body []byte) (string, int, error) {
	target, err := webhookURL(configRef)
	if err != nil {
		return "permanent_failure", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return "permanent_failure", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "transient_failure", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "success", resp.StatusCode, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return "transient_failure", resp.StatusCode, fmt.Errorf("webhook returned %d", resp.StatusCode)
	}
	return "permanent_failure", resp.StatusCode, fmt.Errorf("webhook returned %d", resp.StatusCode)
}

func webhookURL(configRef string) (string, error) {
	var config struct {
		URL string `json:"url"`
	}
	if strings.HasPrefix(strings.TrimSpace(configRef), "{") {
		if err := json.Unmarshal([]byte(configRef), &config); err != nil {
			return "", err
		}
	} else {
		config.URL = strings.TrimSpace(configRef)
	}
	u, err := url.Parse(config.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("webhook channel config_ref must be an http(s) URL")
	}
	return u.String(), nil
}

func maskedDestination(configRef string) string {
	target, err := webhookURL(configRef)
	if err != nil {
		return "invalid-webhook-url"
	}
	u, _ := url.Parse(target)
	return u.Host
}
