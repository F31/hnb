package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSilenceSyncerCreatesAlertmanagerSilence(t *testing.T) {
	var payload struct {
		Matchers []struct {
			Name    string `json:"name"`
			Value   string `json:"value"`
			IsRegex bool   `json:"isRegex"`
			IsEqual bool   `json:"isEqual"`
		} `json:"matchers"`
		StartsAt  time.Time `json:"startsAt"`
		EndsAt    time.Time `json:"endsAt"`
		CreatedBy string    `json:"createdBy"`
		Comment   string    `json:"comment"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/silences" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		json.NewEncoder(w).Encode(map[string]string{"silenceID": "ext-1"})
	}))
	defer server.Close()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectExec("UPDATE silences SET status='expired'").WithArgs("tenant-a").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT id, matchers").WithArgs("tenant-a").WillReturnRows(
		sqlmock.NewRows([]string{"id", "matchers", "starts_at", "ends_at", "reason", "created_by"}).
			AddRow("silence-1", []byte(`[{"name":"alert_id","value":"alert-a"}]`), now.Add(-time.Minute), now.Add(time.Hour), "maintenance", "actor-a"))
	mock.ExpectExec("UPDATE silences SET external_silence_id").WithArgs("silence-1", "ext-1", "tenant-a").WillReturnResult(sqlmock.NewResult(0, 1))

	syncer := newSilenceSyncer(db, server.URL, "tenant-a", "", "", time.Minute)
	if err := syncer.sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if len(payload.Matchers) != 1 || payload.Matchers[0].Name != "alert_id" || !payload.Matchers[0].IsEqual {
		t.Fatalf("matchers = %+v", payload.Matchers)
	}
	if payload.CreatedBy != "hnb:actor-a" || payload.Comment != "HNB silence: maintenance" {
		t.Fatalf("identity/comment = %q %q", payload.CreatedBy, payload.Comment)
	}
}

func TestSilenceSyncerExpiresLocalSilenceWhenExternalDeleted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v2/silence/ext-1" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("external_silence_id IS NOT NULL").WithArgs("tenant-a").WillReturnRows(
		sqlmock.NewRows([]string{"id", "external_silence_id"}).AddRow("silence-1", "ext-1"))
	mock.ExpectExec("UPDATE silences SET status='expired'").WithArgs("silence-1", "tenant-a").WillReturnResult(sqlmock.NewResult(0, 1))

	syncer := newSilenceSyncer(db, server.URL, "tenant-a", "", "", time.Minute)
	if err := syncer.reconcileExternal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
