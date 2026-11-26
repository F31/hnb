package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNotificationRetryDelayBacksOffAndCaps(t *testing.T) {
	if got := notificationRetryDelay(1); got != 30*time.Second {
		t.Fatalf("first retry = %s", got)
	}
	if got := notificationRetryDelay(2); got != time.Minute {
		t.Fatalf("second retry = %s", got)
	}
	if got := notificationRetryDelay(20); got != 30*time.Minute {
		t.Fatalf("retry cap = %s", got)
	}
}

func TestDeliverWebhookClassifiesResponses(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer ok.Close()
	class, code, err := deliverWebhook(context.Background(), &http.Client{Timeout: time.Second}, ok.URL, []byte(`{"event_id":"a"}`))
	if err != nil || class != "success" || code != http.StatusAccepted {
		t.Fatalf("success webhook: class=%s code=%d err=%v", class, code, err)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer down.Close()
	class, code, err = deliverWebhook(context.Background(), &http.Client{Timeout: time.Second}, down.URL, []byte(`{}`))
	if err == nil || class != "transient_failure" || code != http.StatusServiceUnavailable {
		t.Fatalf("retryable webhook: class=%s code=%d err=%v", class, code, err)
	}

	if _, _, err := deliverWebhook(context.Background(), http.DefaultClient, "file:///etc/passwd", nil); err == nil {
		t.Fatal("non-http webhook URL was accepted")
	}
	if got := maskedDestination(ok.URL); got == "" {
		t.Fatal("webhook destination was not masked to host")
	}
}

func TestWebhookTransportRejectsLoopbackAndLinkLocal(t *testing.T) {
	for _, address := range []string{"127.0.0.1:80", "[::1]:443", "169.254.169.254:80"} {
		if err := validateOutboundAddress(address); err == nil {
			t.Fatalf("unsafe address accepted: %s", address)
		}
	}
	if err := validateOutboundAddress("8.8.8.8:443"); err != nil {
		t.Fatalf("public address rejected: %v", err)
	}
}
