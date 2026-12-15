package iam

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	serverID = "spiffe://hnb.local/ns/hnb-system/sa/platform-api"
	clientID = "spiffe://hnb.local/ns/hnb-system/sa/apiserver"
	otherID  = "spiffe://hnb.local/ns/hnb-system/sa/other"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newTestCA(t *testing.T, cn string) *testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create CA cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse CA cert: %v", err)
	}
	return &testCA{
		cert: cert,
		key:  key,
		pem:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
	}
}

func newTestCert(t *testing.T, ca *testCA, spiffeID string) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate cert key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "hnb-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	if spiffeID != "" {
		uri, err := url.Parse(spiffeID)
		if err != nil {
			t.Fatalf("parse SPIFFE ID: %v", err)
		}
		tmpl.URIs = []*url.URL{uri}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}

func writeTestPEM(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func makeTestTransport(t *testing.T, certCA, rootCA *testCA, dir, name, spiffeID string, mode MTLSMode, allowed []string, events *[]MTLSAuditEvent) *MTLSTransport {
	t.Helper()
	certPEM, keyPEM := newTestCert(t, certCA, spiffeID)
	certFile := writeTestPEM(t, dir, name+".crt", certPEM)
	keyFile := writeTestPEM(t, dir, name+".key", keyPEM)
	caFile := writeTestPEM(t, dir, name+"-ca.crt", rootCA.pem)
	cfg := SPIFFEIdentityConfig{
		TrustDomain:         "hnb.local",
		Mode:                mode,
		AllowedPeers:        allowed,
		NoPlaintextFallback: true,
	}
	audit := func(event MTLSAuditEvent) error {
		if events != nil {
			*events = append(*events, event)
		}
		return nil
	}
	tr, err := LoadMTLSTransport(cfg, certFile, keyFile, caFile, audit)
	if err != nil {
		t.Fatalf("load transport %s: %v", name, err)
	}
	return tr
}

func startTestMTLSServer(t *testing.T, serverTLS *tls.Config) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = serverTLS
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func testMTLSClient(t *testing.T, tr *MTLSTransport) *http.Client {
	t.Helper()
	tlsCfg, err := tr.ClientTLSConfig("")
	if err != nil {
		t.Fatalf("client TLS config: %v", err)
	}
	return &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsCfg, Proxy: nil},
	}
}

func TestMTLSTransportAllowsExactPeerInEnforce(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	var serverEvents, clientEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeEnforce, []string{clientID}, &serverEvents)
	clientTr := makeTestTransport(t, ca, ca, dir, "client", clientID, MTLSModeEnforce, []string{serverID}, &clientEvents)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	resp, err := testMTLSClient(t, clientTr).Get(srv.URL)
	if err != nil {
		t.Fatalf("mTLS request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	if len(serverEvents) != 0 || len(clientEvents) != 0 {
		t.Fatalf("allowed peer produced audit events: server=%+v client=%+v", serverEvents, clientEvents)
	}
}

func TestMTLSTransportEnforceDeniesUnlistedPeer(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	var serverEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeEnforce, []string{otherID}, &serverEvents)
	clientTr := makeTestTransport(t, ca, ca, dir, "client", clientID, MTLSModeEnforce, []string{serverID}, nil)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	if _, err := testMTLSClient(t, clientTr).Get(srv.URL); err == nil {
		t.Fatal("expected unlisted peer handshake to fail in enforce mode")
	}
	if len(serverEvents) == 0 || serverEvents[0].Outcome != PeerOutcomeDeny || serverEvents[0].ReasonCode != PeerReasonNotAllowed {
		t.Fatalf("server events=%+v, want deny/PEER_NOT_ALLOWED", serverEvents)
	}
}

func TestMTLSTransportAuditOnlyObservesUnlistedPeer(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	var serverEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeAuditOnly, []string{otherID}, &serverEvents)
	clientTr := makeTestTransport(t, ca, ca, dir, "client", clientID, MTLSModeEnforce, []string{serverID}, nil)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	resp, err := testMTLSClient(t, clientTr).Get(srv.URL)
	if err != nil {
		t.Fatalf("audit-only request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	if len(serverEvents) == 0 || serverEvents[0].Outcome != PeerOutcomeObserved || serverEvents[0].ReasonCode != PeerReasonNotAllowed {
		t.Fatalf("server events=%+v, want observed/PEER_NOT_ALLOWED", serverEvents)
	}
}

func TestMTLSTransportServerRequiresClientCertificate(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeEnforce, []string{clientID}, nil)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // test client deliberately has no certificate
			MinVersion:         tls.VersionTLS13,
		}, Proxy: nil},
	}
	if _, err := client.Get(srv.URL); err == nil {
		t.Fatal("expected handshake without client certificate to fail")
	}
}

func TestMTLSTransportClientEnforceRejectsUnlistedServer(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	var clientEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeEnforce, []string{clientID}, nil)
	clientTr := makeTestTransport(t, ca, ca, dir, "client", clientID, MTLSModeEnforce, []string{otherID}, &clientEvents)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	if _, err := testMTLSClient(t, clientTr).Get(srv.URL); err == nil {
		t.Fatal("expected client to reject unlisted server identity in enforce mode")
	}
	if len(clientEvents) == 0 || clientEvents[0].Outcome != PeerOutcomeDeny || clientEvents[0].ReasonCode != PeerReasonNotAllowed {
		t.Fatalf("client events=%+v, want deny/PEER_NOT_ALLOWED", clientEvents)
	}
}

func TestMTLSTransportRejectsCertificateWithoutSPIFFESAN(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	var serverEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca, ca, dir, "server", serverID, MTLSModeEnforce, []string{clientID}, &serverEvents)
	clientTr := makeTestTransport(t, ca, ca, dir, "client", "", MTLSModeEnforce, []string{serverID}, nil)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	if _, err := testMTLSClient(t, clientTr).Get(srv.URL); err == nil {
		t.Fatal("expected certificate without SPIFFE URI SAN to be rejected")
	}
	if len(serverEvents) == 0 || serverEvents[0].Outcome != PeerOutcomeDeny || serverEvents[0].ReasonCode != PeerReasonMissing {
		t.Fatalf("server events=%+v, want deny/IDENTITY_MISSING", serverEvents)
	}
}

func TestMTLSTransportClientRejectsUntrustedServerChain(t *testing.T) {
	ca1 := newTestCA(t, "ca-1")
	ca2 := newTestCA(t, "ca-2")
	dir := t.TempDir()
	var clientEvents []MTLSAuditEvent
	serverTr := makeTestTransport(t, ca1, ca1, dir, "server", serverID, MTLSModeEnforce, []string{clientID}, nil)
	clientTr := makeTestTransport(t, ca1, ca2, dir, "client", clientID, MTLSModeEnforce, []string{serverID}, &clientEvents)
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	if _, err := testMTLSClient(t, clientTr).Get(srv.URL); err == nil {
		t.Fatal("expected client to reject server certificate signed by an untrusted CA")
	}
	if len(clientEvents) == 0 || clientEvents[0].ReasonCode != PeerReasonPeerCertUntrusted {
		t.Fatalf("client events=%+v, want %s", clientEvents, PeerReasonPeerCertUntrusted)
	}
}

func TestLoadMTLSTransportRejectsPlaintextFallbackAndMissingMaterial(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, serverID)
	certFile := writeTestPEM(t, dir, "s.crt", certPEM)
	keyFile := writeTestPEM(t, dir, "s.key", keyPEM)
	caFile := writeTestPEM(t, dir, "ca.crt", ca.pem)
	cfg := SPIFFEIdentityConfig{
		TrustDomain:         "hnb.local",
		Mode:                MTLSModeAuditOnly,
		AllowedPeers:        []string{clientID},
		NoPlaintextFallback: false,
	}
	if _, err := LoadMTLSTransport(cfg, certFile, keyFile, caFile, nil); !errors.Is(err, ErrSPIFFEIdentityConfig) {
		t.Fatalf("plaintext fallback err=%v, want ErrSPIFFEIdentityConfig", err)
	}
	cfg.NoPlaintextFallback = true
	if _, err := LoadMTLSTransport(cfg, "", keyFile, caFile, nil); !errors.Is(err, ErrMTLSTransport) {
		t.Fatalf("missing cert err=%v, want ErrMTLSTransport", err)
	}
	if _, err := LoadMTLSTransport(cfg, certFile, keyFile, filepath.Join(dir, "missing-ca.pem"), nil); !errors.Is(err, ErrMTLSTransport) {
		t.Fatalf("missing CA err=%v, want ErrMTLSTransport", err)
	}
	cfg.Mode = MTLSModeEnforce
	if _, err := LoadMTLSTransport(cfg, certFile, keyFile, caFile, nil); !errors.Is(err, ErrMTLSTransport) {
		t.Fatalf("enforce without audit err=%v, want ErrMTLSTransport", err)
	}
}

func TestMTLSTransportFailsClosedWhenAuditSinkFails(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	serverCert, serverKey := newTestCert(t, ca, serverID)
	clientCert, clientKey := newTestCert(t, ca, clientID)
	serverCertFile := writeTestPEM(t, dir, "server.crt", serverCert)
	serverKeyFile := writeTestPEM(t, dir, "server.key", serverKey)
	clientCertFile := writeTestPEM(t, dir, "client.crt", clientCert)
	clientKeyFile := writeTestPEM(t, dir, "client.key", clientKey)
	caFile := writeTestPEM(t, dir, "ca.crt", ca.pem)

	brokenAudit := func(MTLSAuditEvent) error { return errors.New("disk full") }
	serverTr, err := LoadMTLSTransport(SPIFFEIdentityConfig{
		TrustDomain: "hnb.local", Mode: MTLSModeAuditOnly,
		AllowedPeers: []string{otherID}, NoPlaintextFallback: true,
	}, serverCertFile, serverKeyFile, caFile, brokenAudit)
	if err != nil {
		t.Fatalf("load audit-only server: %v", err)
	}
	clientTr, err := LoadMTLSTransport(SPIFFEIdentityConfig{
		TrustDomain: "hnb.local", Mode: MTLSModeEnforce,
		AllowedPeers: []string{serverID}, NoPlaintextFallback: true,
	}, clientCertFile, clientKeyFile, caFile, func(MTLSAuditEvent) error { return nil })
	if err != nil {
		t.Fatalf("load client: %v", err)
	}
	serverTLS, err := serverTr.ServerTLSConfig()
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	if _, err := testMTLSClient(t, clientTr).Get(srv.URL); err == nil {
		t.Fatal("audit write failure must fail the handshake closed in audit-only mode")
	}
}
