package observability

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Shutdown flushes and releases the installed provider. It is safe to call
// more than once and is a no-op when tracing was never activated.
type Shutdown func(context.Context) error

// Init installs a process-global TracerProvider according to cfg.
//
// The default (cfg.Active() == false) installs nothing. The OTel API then
// resolves to its built-in no-op provider: StartSpan returns a non-recording
// span, no exporter, queue, goroutine or network connection is created. That
// is the state of every component that has not been pointed at a Collector,
// and it is deliberately indistinguishable from "no telemetry library" at
// runtime except for the propagation setup below.
//
// W3C propagation is installed in both modes. It is pure header parsing and
// is what lets a no-op component still carry an upstream trace ID into
// X-Trace-Id, so an operator can enable tracing at the Collector without
// redeploying every caller.
//
// The caller must call the returned Shutdown before process exit. A failure
// to construct the exporter is returned rather than silently degrading to
// no-op: a misconfigured exporter must be visible at startup, not inferred
// from missing traces later.
func Init(ctx context.Context, cfg Config) (Shutdown, error) {
	installPropagator()
	if !cfg.Active() {
		return func(context.Context) error { return nil }, nil
	}

	exp, err := otlptracegrpc.New(ctx, traceOptions(cfg)...)
	if err != nil {
		return nil, fmt.Errorf("otlp trace exporter: %w", err)
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp, sdktrace.WithBatchTimeout(cfg.Timeout)),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(cfg.SampleRatio)),
		sdktrace.WithResource(newResource(cfg)),
	)
	otel.SetTracerProvider(provider)

	var once bool
	return func(shutdownCtx context.Context) error {
		if once {
			return nil
		}
		once = true
		if err := provider.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("flush traces: %w", err)
		}
		return nil
	}, nil
}

func newResource(cfg Config) *resource.Resource {
	attrs := []attribute.KeyValue{
		attribute.String("service.name", orDefault(cfg.ServiceName, "hnb-unknown")),
		attribute.String("service.version", orDefault(cfg.ServiceVersion, "dev")),
		attribute.String("deployment.environment", orDefault(cfg.Environment, "unknown")),
	}
	return resource.NewWithAttributes(schemaURL, attrs...)
}

// schemaURL is pinned rather than taken from semconv so that adding an OTel
// minor version cannot silently change the resource schema a backend sees.
const schemaURL = "https://opentelemetry.io/schemas/1.26.0"

func orDefault(value, fallback string) string {
	if v := strings.TrimSpace(value); v != "" {
		return v
	}
	return fallback
}

func stripScheme(endpoint string) string {
	e := strings.TrimSpace(endpoint)
	for _, scheme := range []string{"https://", "http://"} {
		if strings.HasPrefix(e, scheme) {
			return strings.TrimSuffix(strings.TrimPrefix(e, scheme), "/")
		}
	}
	return strings.TrimSuffix(e, "/")
}

// traceOption exists only so the insecure flag has a single construction
// point; keeping it here avoids spreading go.opentelemetry.io types through
// the rest of the package.
// propagatorInstalled records whether this package set the global propagator.
// OTel's default is a no-op propagator that cannot be distinguished from an
// explicitly installed one via GetTextMapPropagator. Components that construct
// a Server directly (tests, embedding) may never call Init, so the extraction
// path must install a working propagator on first use rather than silently
// dropping every traceparent.
var propagatorInstalled atomic.Bool

func installPropagator() {
	if !propagatorInstalled.Swap(true) {
		otel.SetTextMapPropagator(newPropagator())
	}
}

// otelPropagator and otelTracer are seams over the OTel globals so tests can
// install a recording provider without changing production call sites.
func otelPropagator() propagation.TextMapPropagator {
	installPropagator()
	return otel.GetTextMapPropagator()
}

func otelTracer(service string) trace.Tracer {
	return otel.Tracer(service)
}

func traceOptions(cfg Config) []otlptracegrpc.Option {
	opts := []otlptracegrpc.Option{
		otlptracegrpc.WithEndpoint(stripScheme(cfg.Endpoint)),
		otlptracegrpc.WithTimeout(cfg.Timeout),
	}
	if cfg.Insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	return opts
}
