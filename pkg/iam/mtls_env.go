package iam

import (
	"crypto/tls"
	"fmt"
	"strings"
	"time"
)

// Server-side mTLS opt-in wiring for HARD-004 / task 4.4.
//
// These environment variables let a control-plane listener opt into the 4.4
// transport slice without changing the default behaviour: when none of the
// variables is set, ServerTLSConfigFromEnv returns disabled and the existing
// listener keeps running exactly as before. Once any variable is set the whole
// set is required. Partial configuration, an invalid policy or unreadable PEM
// fails closed -- there is no plaintext fallback and no partial rollout.
//
// Callers select the audit callback with OpenMTLSAuditFromEnv: log-only in
// audit-only mode, a fsynced JSONL spool when HNB_MTLS_AUDIT_FILE is set, and
// a mandatory file in enforce mode. This package still has no certificate
// issuance, workload API, or cluster rollout.

const (
	MTLSEnvMode         = "HNB_MTLS_MODE"
	MTLSEnvTrustDomain  = "HNB_MTLS_TRUST_DOMAIN"
	MTLSEnvAllowedPeers = "HNB_MTLS_ALLOWED_PEERS"
	MTLSEnvCertFile     = "HNB_MTLS_CERT_FILE"
	MTLSEnvKeyFile      = "HNB_MTLS_KEY_FILE"
	MTLSEnvCAFile       = "HNB_MTLS_CA_FILE"

	// MTLSEnvClientPeers lists the server SPIFFE IDs an outbound caller expects.
	// It is separate from MTLSEnvAllowedPeers because a process can be both a
	// server (which clients may call it) and a client (which servers it may
	// call); sharing one list would either over-trust or block valid calls.
	MTLSEnvClientPeers = "HNB_MTLS_CLIENT_PEERS"
)

var mtlsEnvKeys = []string{
	MTLSEnvMode,
	MTLSEnvTrustDomain,
	MTLSEnvAllowedPeers,
	MTLSEnvCertFile,
	MTLSEnvKeyFile,
	MTLSEnvCAFile,
}

// mtlsSharedEnvKeys are the variables both server and client roles need.
// Inbound AllowedPeers and outbound ClientPeers are role-specific.
var mtlsSharedEnvKeys = []string{
	MTLSEnvMode,
	MTLSEnvTrustDomain,
	MTLSEnvCertFile,
	MTLSEnvKeyFile,
	MTLSEnvCAFile,
}

// ServerTLSConfigFromEnv builds a server *tls.Config from the HNB_MTLS_*
// environment variables. The boolean reports whether mTLS was enabled.
//
// Disabled: none of the variables is set -> (nil, false, nil).
// Enabled: every variable is set and valid -> (config, true, nil).
// Misconfigured: any variable is set but the set is incomplete or invalid ->
// (nil, false, err); the caller must fail closed and must not start a
// plaintext listener.
func ServerTLSConfigFromEnv(getenv func(string) string, audit func(MTLSAuditEvent) error) (*tls.Config, bool, error) {
	if getenv == nil {
		return nil, false, fmt.Errorf("%w: getenv is nil", ErrMTLSTransport)
	}
	values := make(map[string]string, len(mtlsEnvKeys))
	anySet := false
	for _, key := range mtlsEnvKeys {
		v := strings.TrimSpace(getenv(key))
		values[key] = v
		if v != "" {
			anySet = true
		}
	}
	if !anySet {
		return nil, false, nil
	}
	for _, key := range mtlsEnvKeys {
		if values[key] == "" {
			return nil, false, fmt.Errorf("%w: %s is required once any HNB_MTLS_* variable is set", ErrMTLSTransport, key)
		}
	}
	peers, err := parseMTLSAllowedPeers(values[MTLSEnvAllowedPeers], MTLSEnvAllowedPeers)
	if err != nil {
		return nil, false, err
	}
	policy := SPIFFEIdentityConfig{
		TrustDomain:         values[MTLSEnvTrustDomain],
		Mode:                MTLSMode(values[MTLSEnvMode]),
		AllowedPeers:        peers,
		NoPlaintextFallback: true,
	}
	transport, err := LoadMTLSTransport(
		policy,
		values[MTLSEnvCertFile],
		values[MTLSEnvKeyFile],
		values[MTLSEnvCAFile],
		audit,
	)
	if err != nil {
		return nil, false, err
	}
	tlsConfig, err := transport.ServerTLSConfig()
	if err != nil {
		return nil, false, err
	}
	return tlsConfig, true, nil
}

// parseMTLSAllowedPeers splits a comma-separated SPIFFE peer list. Blank
// entries (leading, trailing or double commas) are rejected instead of being
// silently dropped, so a typo cannot narrow or widen the peer set by accident.
func parseMTLSAllowedPeers(raw, envName string) ([]string, error) {
	parts := strings.Split(raw, ",")
	peers := make([]string, 0, len(parts))
	for _, part := range parts {
		peer := strings.TrimSpace(part)
		if peer == "" {
			return nil, fmt.Errorf("%w: %s contains a blank entry", ErrMTLSTransport, envName)
		}
		peers = append(peers, peer)
	}
	if len(peers) == 0 {
		return nil, fmt.Errorf("%w: %s must not be empty", ErrMTLSTransport, envName)
	}
	return peers, nil
}

// ClientTLSConfigFromEnv builds an outbound client *tls.Config from the same
// HNB_MTLS_* set plus HNB_MTLS_CLIENT_PEERS (expected server SPIFFE IDs).
//
// Disabled: none of the seven variables is set -> (nil, false, nil).
// Enabled: every shared variable and the client peer list are set and valid ->
// (config, true, nil). The client cert/key present this workload's own SVID,
// the CA verifies the server chain, and the SPIFFE URI SAN must exactly match
// one of the listed server peers; enforce mode rejects any other identity.
// Misconfigured: any variable is set but the configuration is incomplete or
// invalid -> (nil, false, err); callers must fail closed.
func ClientTLSConfigFromEnv(getenv func(string) string, audit func(MTLSAuditEvent) error) (*tls.Config, bool, error) {
	if getenv == nil {
		return nil, false, fmt.Errorf("%w: getenv is nil", ErrMTLSTransport)
	}
	values := make(map[string]string, len(mtlsEnvKeys))
	anySet := false
	for _, key := range mtlsEnvKeys {
		v := strings.TrimSpace(getenv(key))
		values[key] = v
		if v != "" {
			anySet = true
		}
	}
	clientPeers := strings.TrimSpace(getenv(MTLSEnvClientPeers))
	if !anySet && clientPeers == "" {
		return nil, false, nil
	}
	if clientPeers == "" {
		return nil, false, fmt.Errorf("%w: %s is required once any HNB_MTLS_* variable is set", ErrMTLSTransport, MTLSEnvClientPeers)
	}
	for _, key := range mtlsSharedEnvKeys {
		if values[key] == "" {
			return nil, false, fmt.Errorf("%w: %s is required once any HNB_MTLS_* variable is set", ErrMTLSTransport, key)
		}
	}
	peers, err := parseMTLSAllowedPeers(clientPeers, MTLSEnvClientPeers)
	if err != nil {
		return nil, false, err
	}
	policy := SPIFFEIdentityConfig{
		TrustDomain:         values[MTLSEnvTrustDomain],
		Mode:                MTLSMode(values[MTLSEnvMode]),
		AllowedPeers:        peers,
		NoPlaintextFallback: true,
	}
	transport, err := LoadMTLSTransport(
		policy,
		values[MTLSEnvCertFile],
		values[MTLSEnvKeyFile],
		values[MTLSEnvCAFile],
		audit,
	)
	if err != nil {
		return nil, false, err
	}
	tlsConfig, err := transport.ClientTLSConfig("")
	if err != nil {
		return nil, false, err
	}
	return tlsConfig, true, nil
}

// MTLSLogAudit adapts an MTLSAuditEvent to a printf-style logger and never
// fails. Callers pass their own log function so this package stays free of a
// logging dependency. A non-nil function always returns a nil error; durable
// sinks are selected through OpenMTLSAuditFromEnv instead.
func MTLSLogAudit(logf func(format string, args ...any)) func(MTLSAuditEvent) error {
	if logf == nil {
		return nil
	}
	return func(event MTLSAuditEvent) error {
		logf("mtls_audit side=%s outcome=%s reason=%s peer=%q observed_at=%s",
			event.Side, event.Outcome, event.ReasonCode, event.PeerIdentity,
			event.ObservedAt.UTC().Format(time.RFC3339Nano))
		return nil
	}
}
