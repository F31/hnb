package providerruntime

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/F31/hnb/pkg/observability"
)

func TestTracedHandlerCarriesUpstreamTrace(t *testing.T) {
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	const wantTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"

	var seen string
	handler := TracedHandler("provider-test", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = observability.TraceID(r.Context())
		if got := r.Header.Get("X-Trace-Id"); got != wantTraceID {
			t.Fatalf("request X-Trace-Id = %q, want %q", got, wantTraceID)
		}
	}))
	req := httptest.NewRequest(http.MethodPost, "http://provider/execute", nil)
	req.Header.Set("traceparent", traceparent)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if seen != wantTraceID {
		t.Fatalf("handler trace ID = %q, want %q", seen, wantTraceID)
	}
	if got := rec.Header().Get("X-Trace-Id"); got != wantTraceID {
		t.Fatalf("response X-Trace-Id = %q, want %q", got, wantTraceID)
	}
}
