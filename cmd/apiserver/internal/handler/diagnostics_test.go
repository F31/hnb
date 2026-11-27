package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDiagnosticsSummaryReturnsTenantFactsWithoutSecrets(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectQuery("FROM service_credentials").WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"active", "expiring", "next"}).AddRow(4, 1, now.Add(time.Hour)))
	mock.ExpectQuery("FROM agent_sessions").WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"active", "expiring", "next"}).AddRow(3, 1, now.Add(2*time.Hour)))
	mock.ExpectQuery("FROM service_enrollment_credentials").WithArgs("tenant-a", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("FROM outbox_events").WithArgs("tenant-a").
		WillReturnRows(sqlmock.NewRows([]string{"pending", "failed", "oldest"}).AddRow(5, 1, now.Add(-20*time.Minute)))
	mock.ExpectQuery("FROM runtime_target_observation_cursors").WithArgs("tenant-a").
		WillReturnRows(sqlmock.NewRows([]string{"target", "source", "observed", "updated"}).AddRow("target-a", "agent", now.Add(-15*time.Minute), now.Add(-15*time.Minute)))
	mock.ExpectPing()

	harbor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer harbor.Close()
	handler := NewDiagnosticsHandler(db, func() bool { return true }, harbor.URL)
	handler.now = func() time.Time { return now }
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/diagnostics/summary", nil))
	rec := httptest.NewRecorder()
	handler.Get(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"serviceCredentialsActive":4`, `"pendingEnrollments":2`, `"outboxPending":5`, `"name":"nats","status":"connected"`, `"name":"harbor","status":"healthy"`, `"stale":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, "Bearer") || strings.Contains(body, "password") || strings.Contains(body, "token") {
		t.Fatalf("diagnostics leaked credential-shaped data: %s", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDiagnosticsSummaryRequiresTrustedTenant(t *testing.T) {
	handler := NewDiagnosticsHandler(nil, nil, "")
	rec := httptest.NewRecorder()
	handler.Get(rec, httptest.NewRequest(http.MethodGet, "/api/v1/diagnostics/summary", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
}
