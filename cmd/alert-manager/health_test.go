package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestReadinessReportsPostgresAndNATS(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectPing()
	recorder := httptest.NewRecorder()
	readinessHandler(db, func() bool { return true })(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Status     string            `json:"status"`
		Components map[string]string `json:"components"`
	}
	json.Unmarshal(recorder.Body.Bytes(), &response)
	if response.Status != "ready" || response.Components["postgres"] != "ok" || response.Components["nats"] != "ok" {
		t.Fatalf("response = %+v", response)
	}

	mock.ExpectPing().WillReturnError(errors.New("postgres down"))
	recorder = httptest.NewRecorder()
	readinessHandler(db, func() bool { return false })(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable || json.Unmarshal(recorder.Body.Bytes(), &response) != nil || response.Status != "not_ready" {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Components["postgres"] != "unavailable" || response.Components["nats"] != "disconnected" {
		t.Fatalf("components = %+v", response.Components)
	}
}
