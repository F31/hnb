package iam

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"time"
)

// mTLS transport slice for HARD-004 / task 4.4.
//
// This file builds real crypto/tls server and client configurations from
// certificate/key/CA files and verifies peer SPIFFE URI SANs with the 4.3
// decision contract. Audit events go through an optional callback that
// returns an error; enforce mode refuses to start without one and every audit
// write failure fails the handshake closed. It does NOT provision
// certificates, run a workload API, wire every control-plane call site, or
// ship audit records to a central store; those remain task 4.4's open rollout
// work. No certificate means no server configuration is produced -- there is
// no plaintext fallback inside this helper.

var ErrMTLSTransport = errors.New("mtls transport: invalid certificate material or config")

// MTLSAuditEvent is the observation hook a caller may wire to its audit sink.
// Audit-only mismatches produce Outcome="observed"; enforce rejections produce
// Outcome="deny" before the handshake error is returned.
type MTLSAuditEvent struct {
	Side         string
	Outcome      string
	ReasonCode   string
	PeerIdentity string
	ObservedAt   time.Time
}

// MTLSTransport holds one workload certificate/key, the trust roots and the
// 4.3 peer policy. It is safe for concurrent use after construction.
type MTLSTransport struct {
	identity SPIFFEIdentityConfig
	cert     tls.Certificate
	roots    *x509.CertPool
	audit    func(MTLSAuditEvent) error
}

// LoadMTLSTransport validates the policy and loads PEM material. Missing or
// malformed files fail closed; an invalid policy (including plaintext
// fallback) is rejected before any TLS config is built.
func LoadMTLSTransport(identity SPIFFEIdentityConfig, certFile, keyFile, caFile string, audit func(MTLSAuditEvent) error) (*MTLSTransport, error) {
	if err := ValidateSPIFFEIdentityConfig(identity); err != nil {
		return nil, err
	}
	if identity.Mode == MTLSModeEnforce && audit == nil {
		return nil, fmt.Errorf("%w: enforce mode requires an audit sink", ErrMTLSTransport)
	}
	if certFile == "" || keyFile == "" || caFile == "" {
		return nil, fmt.Errorf("%w: cert, key and CA files are required", ErrMTLSTransport)
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("%w: load keypair: %v", ErrMTLSTransport, err)
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("%w: read CA: %v", ErrMTLSTransport, err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("%w: CA file has no usable certificate", ErrMTLSTransport)
	}
	return &MTLSTransport{
		identity: identity,
		cert:     cert,
		roots:    roots,
		audit:    audit,
	}, nil
}

// ServerTLSConfig requires and verifies a client certificate chain, then
// applies the SPIFFE peer policy. In audit-only mode an unlisted or malformed
// SPIFFE identity is observed and the handshake continues; in enforce mode it
// is rejected. Chain verification itself is never waived.
func (t *MTLSTransport) ServerTLSConfig() (*tls.Config, error) {
	if t == nil || t.roots == nil {
		return nil, fmt.Errorf("%w: transport is not initialized", ErrMTLSTransport)
	}
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{t.cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    t.roots,
	}
	cfg.VerifyConnection = func(state tls.ConnectionState) error {
		return t.verifyPeer("server", state.PeerCertificates, false)
	}
	return cfg, nil
}

// ClientTLSConfig presents the client certificate and verifies the server
// certificate chain plus SPIFFE URI SAN in VerifyConnection. Hostname
// verification is deliberately replaced by SPIFFE identity verification; the
// trust anchor never comes from DNS or an IP address.
func (t *MTLSTransport) ClientTLSConfig(serverName string) (*tls.Config, error) {
	if t == nil || t.roots == nil {
		return nil, fmt.Errorf("%w: transport is not initialized", ErrMTLSTransport)
	}
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		Certificates:       []tls.Certificate{t.cert},
		RootCAs:            t.roots,
		ServerName:         serverName,
		InsecureSkipVerify: true, // replaced by full chain + SPIFFE URI verification below
	}
	cfg.VerifyConnection = func(state tls.ConnectionState) error {
		return t.verifyPeer("client", state.PeerCertificates, true)
	}
	return cfg, nil
}

func (t *MTLSTransport) verifyPeer(side string, certs []*x509.Certificate, verifyChain bool) error {
	if len(certs) == 0 {
		auditErr := t.record(side, PeerOutcomeDeny, PeerReasonMissing, "")
		return joinAuditError(fmt.Errorf("%w: peer did not present a certificate", ErrMTLSTransport), auditErr)
	}
	leaf := certs[0]
	if verifyChain {
		intermediates := x509.NewCertPool()
		for _, cert := range certs[1:] {
			intermediates.AddCert(cert)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{
			Roots:         t.roots,
			Intermediates: intermediates,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			CurrentTime:   time.Now(),
		}); err != nil {
			auditErr := t.record(side, PeerOutcomeDeny, PeerReasonPeerCertUntrusted, "")
			return joinAuditError(fmt.Errorf("%w: peer certificate chain: %v", ErrMTLSTransport, err), auditErr)
		}
	}
	raw, reason := spiffeIDFromCertificate(leaf)
	if reason != "" {
		return t.finishDecision(side, SPIFFEPeerDecision{Outcome: PeerOutcomeDeny, ReasonCode: reason})
	}
	decision := EvaluateSPIFFEPeer(t.identity, raw)
	return t.finishDecision(side, decision)
}

func (t *MTLSTransport) finishDecision(side string, decision SPIFFEPeerDecision) error {
	peer := ""
	if decision.Identity != nil {
		peer = decision.Identity.Raw
	}
	switch decision.Outcome {
	case PeerOutcomeAllow:
		return nil
	case PeerOutcomeObserved:
		return t.record(side, PeerOutcomeObserved, decision.ReasonCode, peer)
	case PeerOutcomeDeny:
		auditErr := t.record(side, PeerOutcomeDeny, decision.ReasonCode, peer)
		return joinAuditError(fmt.Errorf("%w: %s", ErrMTLSTransport, decision.ReasonCode), auditErr)
	default:
		auditErr := t.record(side, PeerOutcomeDeny, PeerReasonUnknownState, peer)
		return joinAuditError(fmt.Errorf("%w: %s", ErrMTLSTransport, PeerReasonUnknownState), auditErr)
	}
}

func (t *MTLSTransport) record(side, outcome, reason, peer string) error {
	if t.audit == nil {
		return nil
	}
	err := t.audit(MTLSAuditEvent{
		Side:         side,
		Outcome:      outcome,
		ReasonCode:   reason,
		PeerIdentity: peer,
		ObservedAt:   time.Now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("%w: audit sink: %v", ErrMTLSTransport, err)
	}
	return nil
}

func joinAuditError(primary, auditErr error) error {
	if auditErr == nil {
		return primary
	}
	return errors.Join(primary, auditErr)
}

func spiffeIDFromCertificate(leaf *x509.Certificate) (string, string) {
	switch len(leaf.URIs) {
	case 0:
		return "", PeerReasonMissing
	case 1:
		if leaf.URIs[0] == nil || leaf.URIs[0].Scheme != "spiffe" {
			return "", PeerReasonMalformed
		}
		return leaf.URIs[0].String(), ""
	default:
		return "", PeerReasonMalformed
	}
}
