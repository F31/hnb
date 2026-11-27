package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/hnb/pkg/alert"
)

type fakeDrillIngestor struct {
	tenantID, source, fingerprint string
	event                         alert.AlertEvent
}

func (f *fakeDrillIngestor) IngestSourceEvent(tenantID, source, fingerprint string, event *alert.AlertEvent) error {
	f.tenantID, f.source, f.fingerprint, f.event = tenantID, source, fingerprint, *event
	return nil
}

func TestAlertDrillHandlerRequiresTokenAndBuildsTenantEvent(t *testing.T) {
	ingestor := &fakeDrillIngestor{}
	recorder := httptest.NewRecorder()
	alertDrillHandler(ingestor, "")(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/alerts/drill", strings.NewReader(`{}`)))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled status=%d", recorder.Code)
	}
	handler := alertDrillHandler(ingestor, "drill-token")
	recorder = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/alerts/drill", strings.NewReader(`{"tenantId":"tenant-a","severity":"critical","summary":"drill firing"}`))
	request.Header.Set("Authorization", "drill-token")
	handler(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing bearer status=%d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/v1/alerts/drill", strings.NewReader(`{"tenantId":"tenant-a","severity":"critical","summary":"drill firing"}`))
	request.Header.Set("Authorization", "Bearer drill-token")
	handler(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if ingestor.tenantID != "tenant-a" || ingestor.source != "drill" || ingestor.fingerprint != "notification-drill" {
		t.Fatalf("ingest identity = %q %q %q", ingestor.tenantID, ingestor.source, ingestor.fingerprint)
	}
	if ingestor.event.Status != alert.StatusFiring || ingestor.event.Severity != alert.SeverityCritical || ingestor.event.Labels["drill"] != "true" {
		t.Fatalf("event = %+v", ingestor.event)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/v1/alerts/drill", strings.NewReader(`{"tenantId":"tenant-a","status":"resolved"}`))
	request.Header.Set("Authorization", "Bearer drill-token")
	handler(recorder, request)
	if recorder.Code != http.StatusOK || ingestor.event.Status != alert.StatusResolved || ingestor.event.ResolvedAt == nil {
		t.Fatalf("resolved status=%d event=%+v", recorder.Code, ingestor.event)
	}
}
