package driver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/F31/hnb/pkg/observability"
)

type stepDurationCapture struct {
	records []observability.StepDurationRecord
}

func (c *stepDurationCapture) RecordProviderStep(_ context.Context, record observability.StepDurationRecord) {
	c.records = append(c.records, record)
}

func captureStepDuration(t *testing.T) *stepDurationCapture {
	t.Helper()
	cap := &stepDurationCapture{}
	observability.SetStepDuration(cap)
	t.Cleanup(func() { observability.SetStepDuration(nil) })
	return cap
}

func oneRecord(t *testing.T, cap *stepDurationCapture) observability.StepDurationRecord {
	t.Helper()
	if len(cap.records) != 1 {
		t.Fatalf("observations = %d, want 1", len(cap.records))
	}
	rec := cap.records[0]
	if rec.Duration <= 0 {
		t.Fatalf("duration = %v, want > 0", rec.Duration)
	}
	if rec.ProviderID != "k8s-prod" || rec.StepType != "deploy" {
		t.Fatalf("attributes = %+v", rec)
	}
	return rec
}

func TestStepDurationRecordedOnSuccess(t *testing.T) {
	cap := captureStepDuration(t)
	execution := testExecution()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(executeResponse{
			SchemaVersion:      contractVersion,
			ExecutionAttemptID: execution.ExecutionAttemptID,
			FencingGeneration:  "42",
			Status:             "succeeded",
		})
	}))
	defer server.Close()
	runner, err := NewHTTPRunner(testProviderConfig(execution.ProviderID, server.URL), server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.Execute(context.Background(), execution); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if rec := oneRecord(t, cap); rec.Status != observability.StatusSucceeded {
		t.Fatalf("status = %q", rec.Status)
	}
}

func TestStepDurationRecordedOnProviderFailure(t *testing.T) {
	cap := captureStepDuration(t)
	execution := testExecution()
	retryable := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(executeResponse{
			SchemaVersion:      contractVersion,
			ExecutionAttemptID: execution.ExecutionAttemptID,
			FencingGeneration:  "42",
			Status:             "failed",
			ErrorCode:          ErrorScopeDenied,
			Error:              "denied",
			Retryable:          &retryable,
		})
	}))
	defer server.Close()
	runner, err := NewHTTPRunner(testProviderConfig(execution.ProviderID, server.URL), server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.Execute(context.Background(), execution); err == nil {
		t.Fatal("expected provider failure")
	}
	if rec := oneRecord(t, cap); rec.Status != observability.StatusFailed {
		t.Fatalf("status = %q", rec.Status)
	}
}

func TestStepDurationRecordedOnTransportError(t *testing.T) {
	cap := captureStepDuration(t)
	execution := testExecution()
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close() // force a connection error
	runner, err := NewHTTPRunner(testProviderConfig(execution.ProviderID, url), http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.Execute(context.Background(), execution); err == nil {
		t.Fatal("expected transport failure")
	}
	if rec := oneRecord(t, cap); rec.Status != observability.StatusTransport {
		t.Fatalf("status = %q", rec.Status)
	}
}

func TestStepDurationRecordedOnProtocolError(t *testing.T) {
	cap := captureStepDuration(t)
	execution := testExecution()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(executeResponse{SchemaVersion: "wrong"})
	}))
	defer server.Close()
	runner, err := NewHTTPRunner(testProviderConfig(execution.ProviderID, server.URL), server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.Execute(context.Background(), execution); err == nil {
		t.Fatal("expected protocol failure")
	}
	if rec := oneRecord(t, cap); rec.Status != observability.StatusProtocol {
		t.Fatalf("status = %q", rec.Status)
	}
}
