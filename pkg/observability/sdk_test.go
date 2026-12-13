package observability

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// installRecorder swaps the global provider for one backed by an in-memory
// exporter. No Collector and no network are involved, so every assertion here
// runs offline. The cleanup restores the no-op provider.
func installRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return rec
}

func TestInitDefaultIsNoopWithNoNetwork(t *testing.T) {
	shutdown, err := Init(context.Background(), Config{})
	if err != nil {
		t.Fatalf("Init noop: %v", err)
	}
	ctx, span := tracer("probe").Start(context.Background(), "op")
	span.End()
	if sc := trace.SpanContextFromContext(ctx); sc.TraceFlags().IsSampled() {
		t.Fatal("a no-op provider marked a span sampled")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("noop shutdown: %v", err)
	}
}

func TestConfigActiveRequiresEndpointAndEnable(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"zero value", Config{}, false},
		{"endpoint only disabled", Config{Endpoint: "localhost:4317", Enabled: false}, false},
		{"enabled no endpoint", Config{Enabled: true}, false},
		{"enabled with endpoint", Config{Enabled: true, Endpoint: "localhost:4317"}, true},
	}
	for _, c := range cases {
		if got := c.cfg.Active(); got != c.want {
			t.Errorf("%s: Active = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestConfigFromEnvKillSwitchWins(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "collector:4317")
	t.Setenv("HNB_OTEL_ENABLED", "false")
	if got := ConfigFromEnv(); got.Active() {
		t.Fatal("HNB_OTEL_ENABLED=false must override a configured endpoint")
	}
	t.Setenv("HNB_OTEL_ENABLED", "true")
	if got := ConfigFromEnv(); !got.Active() {
		t.Fatal("explicit enable with endpoint must be active")
	}
}

func TestConfigFromEnvInvalidRatioFallsBackToOne(t *testing.T) {
	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "not-a-number")
	if got := ConfigFromEnv().SampleRatio; got != 1 {
		t.Fatalf("invalid sampler arg = %v, want 1", got)
	}
}

func TestStripScheme(t *testing.T) {
	cases := map[string]string{
		"http://collector:4317":   "collector:4317",
		"https://collector:4317/": "collector:4317",
		"collector:4317":          "collector:4317",
		"  collector:4317/  ":     "collector:4317",
	}
	for in, want := range cases {
		if got := stripScheme(in); got != want {
			t.Errorf("stripScheme(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStartServerSpanUsesIncomingTraceparent(t *testing.T) {
	rec := installRecorder(t)
	const upstream = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	req.Header.Set("traceparent", "00-"+upstream+"-00f067aa0ba902b7-01")

	_, span := StartServerSpan(req, "apiserver", "http.request")
	span.End()

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	if got := spans[0].SpanContext().TraceID().String(); got != upstream {
		t.Fatalf("trace id = %s, want upstream %s", got, upstream)
	}
	if spans[0].SpanKind() != trace.SpanKindServer {
		t.Fatalf("span kind = %v, want server", spans[0].SpanKind())
	}
	if got := spans[0].Attributes()[0].Value.AsString(); got != "apiserver" {
		t.Fatalf("hnb.component = %q", got)
	}
}

func TestStartServerSpanAcceptsCanonicalXTraceID(t *testing.T) {
	rec := installRecorder(t)
	const upstream = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	req.Header.Set("X-Trace-Id", strings.ToUpper(upstream[:8]+"-"+upstream[8:12]+"-"+upstream[12:16]+"-"+upstream[16:20]+"-"+upstream[20:]))

	_, span := StartServerSpan(req, "apiserver", "http.request")
	span.End()

	spans := rec.Ended()
	if len(spans) != 1 || spans[0].SpanContext().TraceID().String() != upstream {
		t.Fatalf("spans = %+v, want trace id %s", spans, upstream)
	}
}

func TestStartServerSpanRejectsMalformedTraceID(t *testing.T) {
	installRecorder(t)
	// A malformed X-Trace-Id is not adopted. OTel then starts a fresh root
	// trace, which is the correct behaviour: the assertion is that the bad
	// value does not *determine* the trace ID, not that no ID exists. Two
	// independent requests must therefore get two different root IDs.
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/v1/intents", nil)
		req.Header.Set("X-Trace-Id", "trace-12345")
		scopedReq, span := StartServerSpan(req, "apiserver", "http.request")
		id := TraceID(scopedReq.Context())
		span.End()
		if _, err := trace.TraceIDFromHex(id); err != nil {
			t.Fatalf("root trace id %q is not a valid OTel trace ID: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("malformed X-Trace-Id produced the same root id twice: %s", id)
		}
		seen[id] = true
	}
}

func TestExtractWorksBeforeInitIsCalled(t *testing.T) {
	// A component may construct its HTTP server without ever calling Init
	// (tests, embedding, a library consumer). Propagation must still work: an
	// OTel global no-op propagator would otherwise drop every traceparent.
	// This test runs with the package's default (uninitialised) propagator.
	installPropagator() // idempotent; models first-use installation
	const upstream = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	req.Header.Set("traceparent", "00-"+upstream+"-00f067aa0ba902b7-01")
	scopedReq, span := StartServerSpan(req, "apiserver", "http.request")
	span.End()
	if got := TraceID(scopedReq.Context()); got != upstream {
		t.Fatalf("trace ID = %q, want %q", got, upstream)
	}
}

func TestInjectHeadersSynthesizesTraceparentUnderNoop(t *testing.T) {
	// With the default no-op provider there is no valid span context, so the
	// OTel propagator emits nothing. The header helper must still write a
	// well-formed W3C traceparent for the BFF->provider hop.
	const upstream = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	req.Header.Set("X-Trace-Id", upstream)
	scopedReq, span := StartServerSpan(req, "apiserver", "http.request")
	defer span.End()

	out := httptest.NewRequest("POST", "http://platform-api/v1/intents", nil)
	InjectHeaders(scopedReq.Context(), out.Header)
	tp := out.Header.Get("traceparent")
	parts := strings.Split(tp, "-")
	if len(parts) != 4 || parts[0] != "00" || parts[1] != upstream || len(parts[2]) != 16 {
		t.Fatalf("traceparent = %q, want 00-%s-<16hex>-01", tp, upstream)
	}
	if got := out.Header.Get("X-Trace-Id"); got != upstream {
		t.Fatalf("X-Trace-Id = %q, want %q", got, upstream)
	}
}

func TestInjectHeadersEmitsBothFormats(t *testing.T) {
	rec := installRecorder(t)
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	scopedReq, span := StartServerSpan(req, "apiserver", "http.request")
	ctx := scopedReq.Context()
	defer span.End()

	out := httptest.NewRequest("POST", "http://platform-api/v1/intents", nil)
	InjectHeaders(ctx, out.Header)

	if tp := out.Header.Get("traceparent"); tp == "" {
		t.Fatal("traceparent header not injected")
	}
	if got := out.Header.Get("X-Trace-Id"); got != TraceID(ctx) {
		t.Fatalf("X-Trace-Id = %q, want %q", got, TraceID(ctx))
	}
	if len(rec.Ended()) != 0 {
		t.Fatal("injecting headers must not end a span")
	}
}

func TestNewClientSpanParentsToServerSpan(t *testing.T) {
	rec := installRecorder(t)
	req := httptest.NewRequest("GET", "/v1/intents", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	serverReq, serverSpan := StartServerSpan(req, "apiserver", "http.request")
	serverCtx := serverReq.Context()
	_, clientSpan := NewClientSpan(serverCtx, "apiserver", "platform-api.call")
	clientSpan.End()
	serverSpan.End()

	spans := rec.Ended()
	if len(spans) != 2 {
		t.Fatalf("ended spans = %d, want 2", len(spans))
	}
	client, server := spans[0], spans[1]
	if client.SpanContext().TraceID() != server.SpanContext().TraceID() {
		t.Fatal("client and server spans must share a trace ID")
	}
	if client.Parent().SpanID() != server.SpanContext().SpanID() {
		t.Fatal("client span must be parented to the server span")
	}
	if client.SpanKind() != trace.SpanKindClient {
		t.Fatalf("client span kind = %v", client.SpanKind())
	}
}

func TestNewTelemetryContextEmitsTime(t *testing.T) {
	ctx := WithTelemetry(context.Background(), "t", "c", "o", "r")
	tc := NewTelemetryContext(ctx, "unit")
	if tc.Timestamp == "" {
		t.Fatal("timestamp must always be populated")
	}
	if _, err := time.Parse(time.RFC3339, tc.Timestamp); err != nil {
		t.Fatalf("timestamp %q is not RFC3339: %v", tc.Timestamp, err)
	}
}
