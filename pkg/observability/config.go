package observability

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the process-wide tracing configuration. The zero value is a
// fully valid no-op configuration: no exporter is built, no goroutine is
// started and no network call is made. That is not a fallback for an error --
// it is the default state of a component that has not been pointed at a
// Collector, and it is what keeps every laptop/test run offline.
type Config struct {
	// Enabled is an explicit kill switch. When false the SDK is never
	// installed even if an endpoint is present in the environment.
	Enabled bool
	// Endpoint is the OTLP/gRPC Collector address. Both "host:4317" and
	// "http://host:4317" are accepted; the scheme is stripped on use.
	Endpoint string
	// ServiceName is reported as the resource attribute service.name.
	ServiceName string
	// ServiceVersion is reported as service.version.
	ServiceVersion string
	// Environment is reported as deployment.environment.
	Environment string
	// SampleRatio is the head-based TraceIDRatioBased sampler ratio.
	// Values outside [0,1] fall back to 1 (always sample) rather than
	// silently dropping every trace.
	SampleRatio float64
	// Timeout bounds a single export attempt (and therefore shutdown).
	Timeout time.Duration
	// Insecure disables TLS on the gRPC channel. Required by the in-cluster
	// Collector, which terminates OTLP on a plaintext headless Service.
	Insecure bool
}

// ConfigFromEnv reads the standard OTEL_* variables plus one HNB-specific
// switch. Precedence: HNB_OTEL_ENABLED=false wins over any endpoint, so an
// operator can disable tracing without deleting the endpoint from a ConfigMap.
func ConfigFromEnv() Config {
	cfg := Config{
		Enabled:        envBoolDefault("HNB_OTEL_ENABLED", true),
		Endpoint:       strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		ServiceName:    strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME")),
		ServiceVersion: strings.TrimSpace(os.Getenv("OTEL_SERVICE_VERSION")),
		Environment:    strings.TrimSpace(os.Getenv("OTEL_DEPLOYMENT_ENVIRONMENT")),
		SampleRatio:    1,
		Timeout:        5 * time.Second,
		Insecure:       envBoolDefault("OTEL_EXPORTER_OTLP_INSECURE", true),
	}
	if raw := strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER_ARG")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 && v <= 1 {
			cfg.SampleRatio = v
		}
	}
	if raw := strings.TrimSpace(os.Getenv("HNB_OTEL_EXPORT_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			cfg.Timeout = d
		}
	}
	return cfg
}

// Active reports whether an exporter should actually be built. An endpoint
// is required: installing a BatchSpanProcessor with no reachable destination
// would generate queue goroutines and export errors for no diagnostic value.
func (c Config) Active() bool {
	return c.Enabled && c.Endpoint != ""
}

func envBoolDefault(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return v
}
