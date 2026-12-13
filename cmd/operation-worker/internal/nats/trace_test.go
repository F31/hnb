package nats

import (
	"context"
	"encoding/json"
	"testing"

	natslib "github.com/nats-io/nats.go"

	"github.com/F31/hnb/pkg/observability"
)

const traceIDFixture = "4bf92f3577b34da6a3ce929d0e0e4736"

func TestTraceCarrierSurvivesOutboxToNatsToWorker(t *testing.T) {
	payload, err := json.Marshal(map[string]any{"traceId": traceIDFixture, "stepId": "step-1"})
	if err != nil {
		t.Fatal(err)
	}
	fromPayload := traceIDFromOutboxPayload(payload)
	if fromPayload != traceIDFixture {
		t.Fatalf("trace from payload = %q, want %q", fromPayload, traceIDFixture)
	}

	header := natslib.Header{}
	injectTraceHeaders(header, observability.WithRemoteTraceID(context.Background(), fromPayload))
	if got := header.Get("traceparent"); got == "" {
		t.Fatal("traceparent header missing from NATS message")
	}
	if got := header.Get("X-Trace-Id"); got != traceIDFixture {
		t.Fatalf("X-Trace-Id = %q, want %q", got, traceIDFixture)
	}

	ctx := traceContext(context.Background(), header, "")
	if got := observability.TraceID(ctx); got != traceIDFixture {
		t.Fatalf("worker trace ID = %q, want %q", got, traceIDFixture)
	}
}

func TestTraceContextFallsBackToPayloadOnlyCarrier(t *testing.T) {
	ctx := traceContext(context.Background(), natslib.Header{}, traceIDFixture)
	if got := observability.TraceID(ctx); got != traceIDFixture {
		t.Fatalf("payload-only trace ID = %q, want %q", got, traceIDFixture)
	}
	if got := traceIDFromOutboxPayload([]byte(`{"traceId":"garbage"}`)); got != "" {
		t.Fatalf("malformed trace ID was accepted: %q", got)
	}
}
