package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type silenceMatcher struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
}

type silenceSyncer struct {
	db       *sql.DB
	baseURL  string
	tenantID string
	username string
	password string
	interval time.Duration
	client   *http.Client
}

func newSilenceSyncer(db *sql.DB, baseURL, tenantID, username, password string, interval time.Duration) *silenceSyncer {
	return &silenceSyncer{
		db: db, baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), tenantID: tenantID,
		username: username, password: password, interval: interval,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *silenceSyncer) Run(ctx context.Context) {
	if s.baseURL == "" || s.tenantID == "" || s.interval <= 0 {
		return
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	s.cycle(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cycle(ctx)
		}
	}
}

func (s *silenceSyncer) cycle(ctx context.Context) {
	if err := s.sync(ctx); err != nil {
		log.Printf("[silence-sync] sync: %v", err)
	}
	if err := s.reconcileExternal(ctx); err != nil {
		log.Printf("[silence-sync] reconcile: %v", err)
	}
}

func (s *silenceSyncer) sync(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE silences SET status='expired', updated_at=now()
		WHERE tenant_id=$1 AND status='active' AND ends_at <= now()`, s.tenantID); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, matchers, starts_at, ends_at, reason, created_by
		FROM silences
		WHERE tenant_id=$1 AND status='active' AND starts_at <= now() AND ends_at > now() AND external_silence_id IS NULL
		ORDER BY created_at LIMIT 20`, s.tenantID)
	if err != nil {
		return err
	}
	type pendingSilence struct {
		id, reason, createdBy string
		matchers              []silenceMatcher
		startsAt, endsAt      time.Time
	}
	var pending []pendingSilence
	for rows.Next() {
		var item pendingSilence
		var raw []byte
		if err := rows.Scan(&item.id, &raw, &item.startsAt, &item.endsAt, &item.reason, &item.createdBy); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(raw, &item.matchers); err != nil || len(item.matchers) == 0 {
			continue
		}
		pending = append(pending, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range pending {
		if err := s.postSilence(ctx, item.id, item.matchers, item.startsAt, item.endsAt, item.reason, item.createdBy); err != nil {
			log.Printf("[silence-sync] silence %s: %v", item.id, err)
		}
	}
	return nil
}

var errExternalSilenceNotFound = errors.New("external silence not found")

func (s *silenceSyncer) reconcileExternal(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, external_silence_id
		FROM silences
		WHERE tenant_id=$1 AND status='active' AND ends_at > now() AND external_silence_id IS NOT NULL
		ORDER BY created_at LIMIT 50`, s.tenantID)
	if err != nil {
		return err
	}
	type syncedSilence struct{ id, externalID string }
	var synced []syncedSilence
	for rows.Next() {
		var item syncedSilence
		if err := rows.Scan(&item.id, &item.externalID); err != nil {
			rows.Close()
			return err
		}
		synced = append(synced, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range synced {
		status, err := s.externalStatus(ctx, item.externalID)
		if errors.Is(err, errExternalSilenceNotFound) || (err == nil && status == "expired") {
			if _, err := s.db.ExecContext(ctx, `UPDATE silences SET status='expired', updated_at=now() WHERE id=$1 AND tenant_id=$2`, item.id, s.tenantID); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			log.Printf("[silence-sync] external silence %s: %v", item.externalID, err)
		}
	}
	return nil
}

func (s *silenceSyncer) externalStatus(ctx context.Context, externalID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/api/v2/silence/"+url.PathEscape(externalID), nil)
	if err != nil {
		return "", err
	}
	if s.username != "" {
		req.SetBasicAuth(s.username, s.password)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errExternalSilenceNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Alertmanager silence API returned %d", resp.StatusCode)
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", err
	}
	return result.Status, nil
}

func (s *silenceSyncer) postSilence(ctx context.Context, id string, matchers []silenceMatcher, startsAt, endsAt time.Time, reason, createdBy string) error {
	type alertmanagerMatcher struct {
		Name    string `json:"name"`
		Value   string `json:"value"`
		IsRegex bool   `json:"isRegex"`
		IsEqual bool   `json:"isEqual"`
	}
	normalized := make([]alertmanagerMatcher, 0, len(matchers))
	for _, matcher := range matchers {
		normalized = append(normalized, alertmanagerMatcher{Name: matcher.Name, Value: matcher.Value, IsRegex: matcher.IsRegex, IsEqual: true})
	}
	body, err := json.Marshal(map[string]any{
		"matchers": normalized, "startsAt": startsAt.UTC(), "endsAt": endsAt.UTC(),
		"createdBy": "hnb:" + createdBy, "comment": "HNB silence: " + reason,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/v2/silences", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.username != "" {
		req.SetBasicAuth(s.username, s.password)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Alertmanager silence API returned %d", resp.StatusCode)
	}
	var result struct {
		SilenceID string `json:"silenceID"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || result.SilenceID == "" {
		return fmt.Errorf("Alertmanager silence response has no silenceID")
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE silences SET external_silence_id=$2, synced_at=now(), updated_at=now()
		WHERE id=$1 AND tenant_id=$3`, id, result.SilenceID, s.tenantID)
	return err
}
