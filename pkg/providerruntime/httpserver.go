package providerruntime

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

// RunHTTPServer runs one HTTP role with the shared graceful-shutdown policy.
func RunHTTPServer(ctx context.Context, name, addr string, handler http.Handler) error {
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("%s listening on %s", name, addr)
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
