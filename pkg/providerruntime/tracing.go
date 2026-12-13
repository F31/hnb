package providerruntime

import (
	"context"
	"net/http"
	"sync"

	"github.com/F31/hnb/pkg/observability"
)

var (
	tracingOnce     sync.Once
	tracingShutdown observability.Shutdown
	tracingErr      error
)

// InitTracing installs the process-wide OTel SDK once, using the same
// environment configuration as the control-plane components. Providers that
// own their HTTP server call this explicitly; providers that use RunRoles or
// RunHTTPServer get it for free from those entry points.
//
// The returned Shutdown may be called more than once (the underlying OTel
// shutdown is idempotent), which matters when one process runs several roles.
func InitTracing(ctx context.Context) (observability.Shutdown, error) {
	tracingOnce.Do(func() {
		tracingShutdown, tracingErr = observability.Init(ctx, observability.ConfigFromEnv())
	})
	if tracingErr != nil {
		return nil, tracingErr
	}
	return tracingShutdown, nil
}

// TracedHandler adds one server span per HTTP request. It never creates an
// exporter on its own: call InitTracing at process start to enable OTLP.
func TracedHandler(service string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, span := observability.StartServerSpan(r, service, "provider.request")
		defer span.End()
		if id := observability.TraceID(r.Context()); id != "" {
			r.Header.Set("X-Trace-Id", id)
			w.Header().Set("X-Trace-Id", id)
		}
		next.ServeHTTP(w, r)
	})
}
