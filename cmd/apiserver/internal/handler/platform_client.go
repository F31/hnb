package handler

import (
	"crypto/tls"
	"net/http"
	"sync"
	"time"
)

var (
	internalMTLSMu sync.RWMutex
	internalMTLS   *tls.Config
)

// ConfigureInternalMTLS installs the client TLS configuration used by the
// apiserver's internal HTTP clients (task 4.4 opt-in). It must be called once
// at process start before handlers are built; passing nil keeps the existing
// plaintext client used when HNB_MTLS_* is unset.
func ConfigureInternalMTLS(cfg *tls.Config) {
	internalMTLSMu.Lock()
	defer internalMTLSMu.Unlock()
	internalMTLS = cfg
}

func internalMTLSConfig() *tls.Config {
	internalMTLSMu.RLock()
	defer internalMTLSMu.RUnlock()
	return internalMTLS
}

func newInternalHTTPClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{Proxy: nil}
	if cfg := internalMTLSConfig(); cfg != nil {
		transport.TLSClientConfig = cfg.Clone()
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}
