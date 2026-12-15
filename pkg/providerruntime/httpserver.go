package providerruntime

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/F31/hnb/pkg/iam"
)

// RunHTTPServer runs one HTTP role with the shared graceful-shutdown policy.
//
// Every provider HTTP role gets an OTel server span at the same entry point.
// The SDK defaults to no-op when no Collector is configured, so this adds no
// exporter or goroutine to a component that has no endpoint; it only makes the
// provider part of the trace path once tracing is switched on.
//
// Task 4.4 opt-in: when the HNB_MTLS_* environment variables are set the
// listener serves TLS with the 4.4 transport slice (client certificate
// required, SPIFFE URI SAN checked against the exact peer policy). A partial
// or invalid configuration fails closed and the server is not started; no
// plaintext fallback exists. When no variable is set the plaintext listener
// is unchanged.
func RunHTTPServer(ctx context.Context, name, addr string, handler http.Handler) error {
	shutdown, err := InitTracing(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()
	mtlsAudit, closeMTLSAudit, err := iam.OpenMTLSAuditFromEnv(os.Getenv, log.Printf)
	if err != nil {
		return err
	}
	defer func() { _ = closeMTLSAudit() }()
	tlsConfig, mtlsEnabled, err := iam.ServerTLSConfigFromEnv(os.Getenv, mtlsAudit)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: addr, Handler: TracedHandler(name, handler), ReadHeaderTimeout: 5 * time.Second}
	if mtlsEnabled {
		server.TLSConfig = tlsConfig
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if mtlsEnabled {
		log.Printf("%s listening on %s (mTLS)", name, addr)
		err = server.ListenAndServeTLS("", "")
	} else {
		log.Printf("%s listening on %s", name, addr)
		err = server.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
