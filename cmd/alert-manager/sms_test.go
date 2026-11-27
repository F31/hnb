package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeliverSMSClassifiesGatewayResponses(t *testing.T) {
	var received map[string]any
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer ok.Close()
	configRef := `{"url":"` + ok.URL + `","to":["+15550001"]}`
	payload := alertNotificationPayload{AlertID: "a1", TenantID: "tenant-a", Severity: "critical", Status: "firing", Summary: "node down"}
	class, code, err := deliverSMS(context.Background(), &http.Client{Timeout: time.Second}, configRef, payload)
	if err != nil || class != "success" || code != http.StatusAccepted {
		t.Fatalf("class=%s code=%d err=%v", class, code, err)
	}
	if received["alertId"] != "a1" || received["tenantId"] != "tenant-a" {
		t.Fatalf("payload = %+v", received)
	}
	if _, err := parseSMSConfig(`{"url":"file:///etc/passwd","to":["+1"]}`); err == nil {
		t.Fatal("non-http SMS URL accepted")
	}
}
