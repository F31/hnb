package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// traceIDPattern is the canonical 32-lowercase-hex form shared by OTel and by
// platform-api's canonicalTraceID (which lowercases, strips dashes and uses
// the value when len >= 16). Accepting the dashed UUID form here too makes the
// BFF's request_id output directly usable as a trace ID.
var traceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func newPropagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)
}

// authoritativeTraceIDKey holds the trace ID extracted from an inbound
// request. It is deliberately separate from the active span's SpanContext:
// the OTel no-op provider (the default when no Collector is configured) drops
// the remote parent on Start, so a SpanContext alone cannot carry an upstream
// ID through a no-op component. Correlation must not depend on whether an
// exporter happens to be installed.
type authoritativeTraceIDKey struct{}

// StartServerSpan extracts a remote context from the request's W3C
// traceparent (or X-Trace-Id when no traceparent is present) and starts a
// server span. It returns a request whose context carries the span, so the
// caller can pass it through the existing handler chain unchanged.
//
// With the no-op provider the returned span is non-recording but still has a
// valid SpanContext when an upstream ID was supplied. That is intentional:
// the trace ID can be echoed into audit and response headers even when no
// exporter is configured.
func StartServerSpan(r *http.Request, service, operation string) (*http.Request, trace.Span) {
	ctx := ExtractHTTP(r.Context(), r.Header)
	// Remember the extracted ID before Start: a no-op provider discards the
	// remote parent, but audit/response headers still need the upstream ID.
	extracted := TraceID(ctx)
	ctx, span := tracer(service).Start(ctx, operation,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("hnb.component", service)),
	)
	if extracted != "" {
		ctx = context.WithValue(ctx, authoritativeTraceIDKey{}, extracted)
	}
	return r.WithContext(ctx), span
}

// ExtractHTTP lifts a W3C traceparent (or the HNB-native X-Trace-Id) from a
// generic header carrier into the context. It is shared by HTTP requests and
// NATS messages: a JetStream header is also a map[string][]string, so callers
// can pass http.Header(msg.Header) directly. The authoritative ID is set even
// when the SDK is no-op, which is what makes cross-process correlation
// independent of whether a Collector is deployed.
func ExtractHTTP(ctx context.Context, header http.Header) context.Context {
	prop := otelPropagator()
	ctx = prop.Extract(ctx, caseInsensitiveHeader(header))
	if !trace.SpanContextFromContext(ctx).IsValid() {
		ctx = WithRemoteTraceID(ctx, headerValue(header, "X-Trace-Id"))
	} else if id := TraceID(ctx); id != "" {
		ctx = context.WithValue(ctx, authoritativeTraceIDKey{}, id)
	}
	return ctx
}

// caseInsensitiveHeader exists because NATS Header is a plain, case-sensitive
// map: http.Header.Get canonicalises the key and would miss a lowercase
// "traceparent" written by another service. The OTel propagator asks the
// carrier for Keys first, so matching case-insensitively here is sufficient.
type caseInsensitiveHeader http.Header

func (h caseInsensitiveHeader) Get(key string) string {
	return headerValue(http.Header(h), key)
}

func (h caseInsensitiveHeader) Set(key, value string) {
	http.Header(h).Set(key, value)
}

func (h caseInsensitiveHeader) Keys() []string {
	keys := make([]string, 0, len(h))
	for key := range h {
		keys = append(keys, key)
	}
	return keys
}

func headerValue(header http.Header, key string) string {
	for name, values := range header {
		if strings.EqualFold(name, key) && len(values) > 0 {
			return values[0]
		}
	}
	return ""
}

// WithRemoteTraceID adopts a canonical trace ID as the remote parent and as
// the authoritative ID used by TraceID, InjectHeaders and audit records.
// A payload-only carrier (for example an older outbox event with no NATS
// header) can use this to rejoin the original trace. Invalid IDs are ignored:
// fabricating one would only create a second, misleading trace.
func WithRemoteTraceID(ctx context.Context, value string) context.Context {
	id := canonicalTraceID(value)
	if id == "" {
		return ctx
	}
	ctx = trace.ContextWithRemoteSpanContext(ctx, spanContextFromID(id))
	return context.WithValue(ctx, authoritativeTraceIDKey{}, id)
}

// InjectHeaders writes the current span context into outbound headers as W3C
// traceparent plus the HNB-native X-Trace-Id. Both are emitted because the
// existing BFF/provider proxies forward X-Trace-Id explicitly while OTel
// collectors read traceparent.
func InjectHeaders(ctx context.Context, header http.Header) {
	otelPropagator().Inject(ctx, propagation.HeaderCarrier(header))
	if id := TraceID(ctx); id != "" {
		header.Set("X-Trace-Id", id)
		// The propagator injects traceparent only when the active span context
		// is valid; a no-op provider drops it. Synthesise the W3C header from
		// the authoritative ID so downstream components still see one trace.
		if header.Get("traceparent") == "" {
			header.Set("traceparent", "00-"+id+"-"+childSpanID(id)+"-01")
		}
	}
}

// childSpanID derives a deterministic 16-hex span ID from a trace ID. It is
// only used when no real (recording) span exists, so there is no parent-child
// relationship to preserve -- the value just has to be well-formed and stable
// for a given trace across repeated injection attempts.
func childSpanID(traceID string) string {
	sum := sha256.Sum256([]byte(traceID))
	return hex.EncodeToString(sum[:8])
}

// TraceID returns the canonical 32-hex trace ID of the active span, or "" when
// there is no valid span context. It is the single source for response
// headers, audit rows and error evidence so those three cannot disagree.
func TraceID(ctx context.Context) string {
	if extracted, ok := ctx.Value(authoritativeTraceIDKey{}).(string); ok && extracted != "" {
		return extracted
	}
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return ""
	}
	return sc.TraceID().String()
}

// NewClientSpan starts a client span for an outbound call. Keeping this helper
// here means every consumer names provider/outbox spans the same way.
func NewClientSpan(ctx context.Context, service, operation string) (context.Context, trace.Span) {
	return tracer(service).Start(ctx, operation, trace.WithSpanKind(trace.SpanKindClient))
}

// canonicalTraceID normalises a caller-supplied X-Trace-Id to 32 lowercase hex
// digits. Anything else (including a 16-hex value) is rejected rather than
// padded: a fabricated ID would break correlation instead of helping it.
func canonicalTraceID(value string) string {
	v := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "-", ""))
	if traceIDPattern.MatchString(v) {
		return v
	}
	return ""
}

func spanContextFromID(id string) trace.SpanContext {
	var tid [16]byte
	_, _ = hex.Decode(tid[:], []byte(id))
	var sid [8]byte
	_, _ = hex.Decode(sid[:], []byte(childSpanID(id)))
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID(tid),
		SpanID:     trace.SpanID(sid),
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})
}

// tracer is a seam over otel.Tracer so tests can install a recording provider
// without threading a tracer through every call site.
func tracer(service string) trace.Tracer {
	return otelTracer(service)
}
