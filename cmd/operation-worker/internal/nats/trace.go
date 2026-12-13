package nats

import (
	"context"
	"encoding/json"
	"net/http"

	natslib "github.com/nats-io/nats.go"

	"github.com/F31/hnb/pkg/observability"
)

// traceIDFromOutboxPayload reads the durable trace carrier written by the
// API/worker outbox. Validation goes through observability so a malformed
// value can never become a fake trace ID.
func traceIDFromOutboxPayload(payload []byte) string {
	var carrier struct {
		TraceID string `json:"traceId"`
	}
	if err := json.Unmarshal(payload, &carrier); err != nil {
		return ""
	}
	ctx := observability.WithRemoteTraceID(context.Background(), carrier.TraceID)
	return observability.TraceID(ctx)
}

// traceContext adopts the trace carried by a JetStream message. NATS headers
// are case-sensitive plain maps, so the extraction path in observability
// deliberately compares header names case-insensitively. A payload-only
// carrier is accepted as a fallback for events produced before headers were
// wired, but it never overrides an actual traceparent on the message.
func traceContext(parent context.Context, header natslib.Header, payloadTraceID string) context.Context {
	ctx := observability.ExtractHTTP(parent, http.Header(header))
	if observability.TraceID(ctx) == "" {
		ctx = observability.WithRemoteTraceID(ctx, payloadTraceID)
	}
	return ctx
}

// injectTraceHeaders writes both the W3C and HNB-native headers into a NATS
// message using exact keys. http.Header.Set canonicalises "traceparent" to
// "Traceparent", which a case-sensitive NATS consumer would miss.
func injectTraceHeaders(header natslib.Header, ctx context.Context) {
	if header == nil {
		return
	}
	out := http.Header{}
	observability.InjectHeaders(ctx, out)
	if v := out.Get("traceparent"); v != "" {
		header.Set("traceparent", v)
	}
	if v := out.Get("X-Trace-Id"); v != "" {
		header.Set("X-Trace-Id", v)
	}
}
