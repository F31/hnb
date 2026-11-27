package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"sort"
	"strings"
	"time"
)

type alertNotificationPayload struct {
	EventID    string            `json:"event_id"`
	AlertID    string            `json:"alert_id"`
	TenantID   string            `json:"tenant_id"`
	Severity   string            `json:"severity"`
	Status     string            `json:"status"`
	Summary    string            `json:"summary"`
	Labels     map[string]string `json:"labels"`
	StartedAt  time.Time         `json:"started_at"`
	ResolvedAt *time.Time        `json:"resolved_at,omitempty"`
}

type emailChannelConfig struct {
	To            []string `json:"to"`
	SubjectPrefix string   `json:"subjectPrefix,omitempty"`
}

type emailSender interface {
	Send(context.Context, string, []string, string, string) (string, int, error)
}

type smtpEmailSender struct {
	address  string
	username string
	password string
	tlsMode  string
	dialer   *net.Dialer
}

func newSMTPEmailSender(address, username, password, tlsMode string) *smtpEmailSender {
	return &smtpEmailSender{
		address: strings.TrimSpace(address), username: username, password: password,
		tlsMode: strings.ToLower(strings.TrimSpace(tlsMode)),
		dialer:  &net.Dialer{Timeout: 10 * time.Second},
	}
}

func (s *smtpEmailSender) Send(ctx context.Context, from string, to []string, subject, body string) (string, int, error) {
	if s.tlsMode != "" && s.tlsMode != "starttls" && s.tlsMode != "none" {
		return "permanent_failure", 0, fmt.Errorf("unsupported SMTP TLS mode %q", s.tlsMode)
	}
	conn, err := s.dialer.DialContext(ctx, "tcp", s.address)
	if err != nil {
		return "transient_failure", 0, err
	}
	defer conn.Close()
	deadline := time.Now().Add(30 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	host, _, err := net.SplitHostPort(s.address)
	if err != nil {
		return "permanent_failure", 0, err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return smtpFailure(err)
	}
	defer client.Close()
	if strings.ToLower(s.tlsMode) == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return "permanent_failure", 0, fmt.Errorf("SMTP server does not offer STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return smtpFailure(err)
		}
	}
	if s.username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, host)); err != nil {
			return smtpFailure(err)
		}
	}
	if err := client.Mail(from); err != nil {
		return smtpFailure(err)
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return smtpFailure(err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return smtpFailure(err)
	}
	message := "From: " + from + "\r\n" +
		"To: " + strings.Join(to, ", ") + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" + body
	if _, err := io.WriteString(w, message); err != nil {
		w.Close()
		return smtpFailure(err)
	}
	if err := w.Close(); err != nil {
		return smtpFailure(err)
	}
	if err := client.Quit(); err != nil {
		return smtpFailure(err)
	}
	return "success", 250, nil
}

func smtpFailure(err error) (string, int, error) {
	if protocolErr, ok := err.(*textproto.Error); ok {
		if protocolErr.Code >= 500 {
			return "permanent_failure", protocolErr.Code, err
		}
		return "transient_failure", protocolErr.Code, err
	}
	return "transient_failure", 0, err
}

func parseEmailConfig(configRef string) (emailChannelConfig, error) {
	var cfg emailChannelConfig
	if err := json.Unmarshal([]byte(configRef), &cfg); err != nil {
		return cfg, fmt.Errorf("email channel config_ref must be JSON: %w", err)
	}
	if len(cfg.To) == 0 {
		return cfg, fmt.Errorf("email channel has no recipients")
	}
	return cfg, nil
}

func validateEmailRecipients(addresses []string) ([]string, error) {
	result := make([]string, 0, len(addresses))
	for _, address := range addresses {
		parsed, err := mail.ParseAddress(strings.TrimSpace(address))
		if err != nil {
			return nil, fmt.Errorf("invalid email recipient: %w", err)
		}
		result = append(result, parsed.Address)
	}
	return result, nil
}

func emailDestinationMasked(addresses []string) string {
	domains := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if at := strings.LastIndex(address, "@"); at >= 0 {
			domains = append(domains, address[at+1:])
		}
	}
	sort.Strings(domains)
	return strings.Join(domains, ",")
}

func emailSubject(prefix string, payload alertNotificationPayload) string {
	prefix = strings.TrimSpace(prefix)
	subject := fmt.Sprintf("[%s] %s: %s", strings.ToUpper(payload.Severity), payload.Status, payload.Summary)
	if prefix != "" {
		subject = prefix + " " + subject
	}
	subject = strings.ReplaceAll(subject, "\r", " ")
	subject = strings.ReplaceAll(subject, "\n", " ")
	if len(subject) > 200 {
		subject = subject[:200]
	}
	return subject
}

func emailBody(payload alertNotificationPayload) string {
	var body strings.Builder
	fmt.Fprintf(&body, "Alert: %s\n", payload.Summary)
	fmt.Fprintf(&body, "Severity: %s\n", payload.Severity)
	fmt.Fprintf(&body, "Status: %s\n", payload.Status)
	fmt.Fprintf(&body, "Tenant: %s\n", payload.TenantID)
	fmt.Fprintf(&body, "Alert ID: %s\n", payload.AlertID)
	fmt.Fprintf(&body, "Started: %s\n", payload.StartedAt.UTC().Format(time.RFC3339))
	if payload.ResolvedAt != nil {
		fmt.Fprintf(&body, "Resolved: %s\n", payload.ResolvedAt.UTC().Format(time.RFC3339))
	}
	body.WriteString("Labels:\n")
	keys := make([]string, 0, len(payload.Labels))
	for key := range payload.Labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(&body, "  %s=%s\n", key, payload.Labels[key])
	}
	return body.String()
}

func (d *notificationDispatcher) deliverEmail(ctx context.Context, item pendingNotification, payload alertNotificationPayload) (string, int, error) {
	if d.email == nil {
		return "permanent_failure", 0, fmt.Errorf("email delivery is not configured")
	}
	cfg, err := parseEmailConfig(item.ConfigRef)
	if err != nil {
		return "permanent_failure", 0, err
	}
	recipients, err := validateEmailRecipients(cfg.To)
	if err != nil {
		return "permanent_failure", 0, err
	}
	from := d.emailFrom
	if from == "" {
		return "permanent_failure", 0, fmt.Errorf("SMTP_FROM is not configured")
	}
	class, code, err := d.email.Send(ctx, from, recipients, emailSubject(cfg.SubjectPrefix, payload), emailBody(payload))
	if err != nil {
		log.Printf("[notification] email job %s: %v", item.JobID, err)
	}
	return class, code, err
}
