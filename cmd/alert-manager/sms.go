package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type smsChannelConfig struct {
	URL string   `json:"url"`
	To  []string `json:"to"`
}

func parseSMSConfig(configRef string) (smsChannelConfig, error) {
	var cfg smsChannelConfig
	if err := json.Unmarshal([]byte(configRef), &cfg); err != nil {
		return cfg, fmt.Errorf("SMS channel config_ref must be JSON: %w", err)
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return cfg, fmt.Errorf("SMS channel url must be http(s)")
	}
	if len(cfg.To) == 0 {
		return cfg, fmt.Errorf("SMS channel has no recipients")
	}
	return cfg, nil
}

func smsDestinationMasked(configRef string) string {
	cfg, err := parseSMSConfig(configRef)
	if err != nil {
		return "invalid-sms-config"
	}
	u, _ := url.Parse(cfg.URL)
	return u.Host
}

func deliverSMS(ctx context.Context, client *http.Client, configRef string, payload alertNotificationPayload) (string, int, error) {
	cfg, err := parseSMSConfig(configRef)
	if err != nil {
		return "permanent_failure", 0, err
	}
	body, err := json.Marshal(map[string]any{
		"to": cfg.To, "severity": payload.Severity, "status": payload.Status,
		"summary": payload.Summary, "alertId": payload.AlertID, "tenantId": payload.TenantID,
	})
	if err != nil {
		return "permanent_failure", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(body))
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
		return "transient_failure", resp.StatusCode, fmt.Errorf("SMS gateway returned %d", resp.StatusCode)
	}
	return "permanent_failure", resp.StatusCode, fmt.Errorf("SMS gateway returned %d", resp.StatusCode)
}
