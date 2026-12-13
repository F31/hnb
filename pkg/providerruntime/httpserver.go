package providerruntime

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

// RunHTTPServer runs one HTTP role with the shared graceful-shutdown policy.
//
// Every provider HTTP role gets an OTel server span at the same entry point.
// The SDK defaults to no-op when no Collector is configured, so this adds no
// exporter or goroutine to a component that has no endpoint; it only makes the
// provider part of the trace path once tracing is switched on.
func RunHTTPServer(ctx context.Context, name, addr string, handler http.Handler) error {
	shutdown, err := InitTracing(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()
	server := &http.Server{Addr: addr, Handler: TracedHandler(name, handler), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("%s listening on %s", name, addr)
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
