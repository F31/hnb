package observability

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const (
	testTraceID  = "4bf92f3577b34da6a3ce929d0e0e4736"
	testParentID = "00f067aa0ba902b7"
)

func TestExtractHTTPAcceptsTraceparentAndXTraceID(t *testing.T) {
	for name, header := range map[string]http.Header{
		"traceparent": {"traceparent": []string{"00-" + testTraceID + "-" + testParentID + "-01"}},
		"x-trace-id":  {"X-Trace-Id": []string{testTraceID}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := ExtractHTTP(context.Background(), header)
			if got := TraceID(ctx); got != testTraceID {
				t.Fatalf("trace ID = %q, want %q", got, testTraceID)
			}
			out := http.Header{}
			InjectHeaders(ctx, out)
			parts := strings.Split(out.Get("traceparent"), "-")
			if len(parts) != 4 || parts[1] != testTraceID {
				t.Fatalf("reinjected traceparent = %q", out.Get("traceparent"))
			}
		})
	}
}

func TestWithRemoteTraceIDRejoinsPayloadOnlyCarrier(t *testing.T) {
	// An older outbox event may carry only payload.traceId and no NATS header.
	ctx := WithRemoteTraceID(context.Background(), testTraceID)
	if got := TraceID(ctx); got != testTraceID {
		t.Fatalf("trace ID = %q, want %q", got, testTraceID)
	}
	out := http.Header{}
	InjectHeaders(ctx, out)
	if got := out.Get("X-Trace-Id"); got != testTraceID {
		t.Fatalf("X-Trace-Id = %q, want %q", got, testTraceID)
	}
	if got := ExtractHTTP(context.Background(), out); TraceID(got) != testTraceID {
		t.Fatalf("round-tripped header lost trace ID: %q", TraceID(got))
	}
	if got := WithRemoteTraceID(context.Background(), "not-a-trace-id"); TraceID(got) != "" {
		t.Fatalf("malformed payload trace ID was adopted: %q", TraceID(got))
	}
}
