package iam

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func noopMTLSAudit(MTLSAuditEvent) error { return nil }

func TestServerTLSConfigFromEnvDisabledWhenUnset(t *testing.T) {
	tlsCfg, enabled, err := ServerTLSConfigFromEnv(envMap(map[string]string{}), nil)
	if err != nil {
		t.Fatalf("unset env returned error: %v", err)
	}
	if enabled || tlsCfg != nil {
		t.Fatalf("unset env enabled=%v cfg=%v, want disabled/nil", enabled, tlsCfg)
	}
}

func TestServerTLSConfigFromEnvNilGetterFailsClosed(t *testing.T) {
	if _, _, err := ServerTLSConfigFromEnv(nil, nil); err == nil {
		t.Fatal("nil getenv must fail closed")
	}
}

func TestServerTLSConfigFromEnvRequiresCompleteSet(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, serverID)
	complete := map[string]string{
		MTLSEnvMode:         string(MTLSModeEnforce),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: clientID,
		MTLSEnvCertFile:     writeTestPEM(t, dir, "s.crt", certPEM),
		MTLSEnvKeyFile:      writeTestPEM(t, dir, "s.key", keyPEM),
		MTLSEnvCAFile:       writeTestPEM(t, dir, "ca.crt", ca.pem),
	}
	for _, omit := range mtlsEnvKeys {
		partial := make(map[string]string, len(complete))
		for k, v := range complete {
			partial[k] = v
		}
		delete(partial, omit)
		if _, _, err := ServerTLSConfigFromEnv(envMap(partial), nil); err == nil {
			t.Fatalf("missing %s must fail closed", omit)
		}
	}
	if _, _, err := ServerTLSConfigFromEnv(envMap(complete), nil); err == nil {
		t.Fatal("enforce mode without an audit sink must fail closed")
	}
	tlsCfg, enabled, err := ServerTLSConfigFromEnv(envMap(complete), noopMTLSAudit)
	if err != nil || !enabled || tlsCfg == nil {
		t.Fatalf("complete env enabled=%v cfg=%v err=%v, want enabled config", enabled, tlsCfg, err)
	}
}

func TestServerTLSConfigFromEnvRejectsBlankEntriesAndWildcards(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, serverID)
	base := map[string]string{
		MTLSEnvMode:         string(MTLSModeAuditOnly),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: clientID,
		MTLSEnvCertFile:     writeTestPEM(t, dir, "s.crt", certPEM),
		MTLSEnvKeyFile:      writeTestPEM(t, dir, "s.key", keyPEM),
		MTLSEnvCAFile:       writeTestPEM(t, dir, "ca.crt", ca.pem),
	}
	cases := []struct {
		name string
		key  string
		val  string
	}{
		{"trailing comma", MTLSEnvAllowedPeers, clientID + ","},
		{"double comma", MTLSEnvAllowedPeers, clientID + ",," + otherID},
		{"wildcard peer", MTLSEnvAllowedPeers, "spiffe://hnb.local/ns/hnb-system/sa/*"},
		{"duplicate peer", MTLSEnvAllowedPeers, clientID + "," + clientID},
		{"unknown mode", MTLSEnvMode, "permissive"},
		{"wildcard trust domain", MTLSEnvTrustDomain, "*.hnb.local"},
	}
	for _, tc := range cases {
		values := make(map[string]string, len(base))
		for k, v := range base {
			values[k] = v
		}
		values[tc.key] = tc.val
		if _, _, err := ServerTLSConfigFromEnv(envMap(values), nil); err == nil {
			t.Fatalf("%s must be rejected", tc.name)
		}
	}
}

func TestServerTLSConfigFromEnvRejectsMissingFiles(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, serverID)
	values := map[string]string{
		MTLSEnvMode:         string(MTLSModeAuditOnly),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: clientID,
		MTLSEnvCertFile:     writeTestPEM(t, dir, "s.crt", certPEM),
		MTLSEnvKeyFile:      writeTestPEM(t, dir, "s.key", keyPEM),
		MTLSEnvCAFile:       filepath.Join(dir, "missing-ca.crt"),
	}
	if _, _, err := ServerTLSConfigFromEnv(envMap(values), nil); err == nil {
		t.Fatal("missing CA file must fail closed")
	}
}

func TestServerTLSConfigFromEnvHandshakeAndAudit(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	serverCert, serverKey := newTestCert(t, ca, serverID)
	clientCert, clientKey := newTestCert(t, ca, clientID)
	serverCA := writeTestPEM(t, dir, "server-ca.crt", ca.pem)
	serverCertFile := writeTestPEM(t, dir, "server.crt", serverCert)
	serverKeyFile := writeTestPEM(t, dir, "server.key", serverKey)

	// audit-only with an unlisted peer: handshake succeeds and the mismatch is
	// recorded through the injected hook instead of silently dropped.
	var events []MTLSAuditEvent
	tlsCfg, enabled, err := ServerTLSConfigFromEnv(envMap(map[string]string{
		MTLSEnvMode:         string(MTLSModeAuditOnly),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: otherID,
		MTLSEnvCertFile:     serverCertFile,
		MTLSEnvKeyFile:      serverKeyFile,
		MTLSEnvCAFile:       serverCA,
	}), func(ev MTLSAuditEvent) error { events = append(events, ev); return nil })
	if err != nil || !enabled {
		t.Fatalf("enabled=%v err=%v", enabled, err)
	}
	srv := startTestMTLSServer(t, tlsCfg)

	clientTr, err := LoadMTLSTransport(SPIFFEIdentityConfig{
		TrustDomain:         "hnb.local",
		Mode:                MTLSModeEnforce,
		AllowedPeers:        []string{serverID},
		NoPlaintextFallback: true,
	}, writeTestPEM(t, dir, "client.crt", clientCert),
		writeTestPEM(t, dir, "client.key", clientKey), serverCA, noopMTLSAudit)
	if err != nil {
		t.Fatalf("client transport: %v", err)
	}
	resp, err := testMTLSClient(t, clientTr).Get(srv.URL)
	if err != nil {
		t.Fatalf("audit-only request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	if len(events) != 1 || events[0].Outcome != PeerOutcomeObserved || events[0].ReasonCode != PeerReasonNotAllowed || events[0].PeerIdentity != clientID {
		t.Fatalf("events=%+v, want one observed/PEER_NOT_ALLOWED for %s", events, clientID)
	}

	// enforce with the same unlisted peer must fail the handshake.
	enforceCfg, enabled, err := ServerTLSConfigFromEnv(envMap(map[string]string{
		MTLSEnvMode:         string(MTLSModeEnforce),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: otherID,
		MTLSEnvCertFile:     serverCertFile,
		MTLSEnvKeyFile:      serverKeyFile,
		MTLSEnvCAFile:       serverCA,
	}), noopMTLSAudit)
	if err != nil || !enabled {
		t.Fatalf("enforce enabled=%v err=%v", enabled, err)
	}
	srv2 := startTestMTLSServer(t, enforceCfg)
	if _, err := testMTLSClient(t, clientTr).Get(srv2.URL); err == nil {
		t.Fatal("enforce with unlisted peer must fail the handshake")
	}
}

func TestMTLSLogAuditFormatsEvent(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) { lines = append(lines, format) }
	hook := MTLSLogAudit(logf)
	if hook == nil {
		t.Fatal("MTLSLogAudit returned nil for non-nil logger")
	}
	hook(MTLSAuditEvent{Side: "server", Outcome: PeerOutcomeObserved, ReasonCode: PeerReasonNotAllowed, PeerIdentity: clientID})
	if len(lines) != 1 {
		t.Fatalf("lines=%v, want one call", lines)
	}
	for _, want := range []string{"mtls_audit", "side=%s", "outcome=%s", "reason=%s", "peer=%q"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("log format %q missing %q", lines[0], want)
		}
	}
	if MTLSLogAudit(nil) != nil {
		t.Fatal("MTLSLogAudit(nil) must return nil")
	}
}

func TestClientTLSConfigFromEnvDisabledWhenUnset(t *testing.T) {
	tlsCfg, enabled, err := ClientTLSConfigFromEnv(envMap(map[string]string{}), nil)
	if err != nil || enabled || tlsCfg != nil {
		t.Fatalf("enabled=%v cfg=%v err=%v, want disabled/nil", enabled, tlsCfg, err)
	}
	if _, _, err := ClientTLSConfigFromEnv(nil, nil); err == nil {
		t.Fatal("nil getenv must fail closed")
	}
}

func TestClientTLSConfigFromEnvRequiresClientPeers(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, clientID)
	shared := map[string]string{
		MTLSEnvMode:        string(MTLSModeEnforce),
		MTLSEnvTrustDomain: "hnb.local",
		MTLSEnvCertFile:    writeTestPEM(t, dir, "c.crt", certPEM),
		MTLSEnvKeyFile:     writeTestPEM(t, dir, "c.key", keyPEM),
		MTLSEnvCAFile:      writeTestPEM(t, dir, "ca.crt", ca.pem),
	}
	// Shared variables set but no client peer list: must not silently disable.
	if _, _, err := ClientTLSConfigFromEnv(envMap(shared), nil); err == nil {
		t.Fatal("shared env without client peers must fail closed")
	}
	// Client peer list set but shared variables missing: must fail closed.
	if _, _, err := ClientTLSConfigFromEnv(envMap(map[string]string{MTLSEnvClientPeers: serverID}), nil); err == nil {
		t.Fatal("client peers without shared env must fail closed")
	}
	// Complete set works.
	complete := make(map[string]string, len(shared)+1)
	for k, v := range shared {
		complete[k] = v
	}
	complete[MTLSEnvClientPeers] = serverID
	if _, _, err := ClientTLSConfigFromEnv(envMap(complete), nil); err == nil {
		t.Fatal("client enforce mode without an audit sink must fail closed")
	}
	tlsCfg, enabled, err := ClientTLSConfigFromEnv(envMap(complete), noopMTLSAudit)
	if err != nil || !enabled || tlsCfg == nil {
		t.Fatalf("complete env enabled=%v cfg=%v err=%v, want enabled config", enabled, tlsCfg, err)
	}
}

func TestClientTLSConfigFromEnvRejectsWildcardClientPeer(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, clientID)
	cases := []string{
		"spiffe://hnb.local/ns/hnb-system/sa/*",
		serverID + ",",
		serverID + "," + serverID,
	}
	for _, peers := range cases {
		values := map[string]string{
			MTLSEnvMode:        string(MTLSModeEnforce),
			MTLSEnvTrustDomain: "hnb.local",
			MTLSEnvCertFile:    writeTestPEM(t, dir, "c.crt", certPEM),
			MTLSEnvKeyFile:     writeTestPEM(t, dir, "c.key", keyPEM),
			MTLSEnvCAFile:      writeTestPEM(t, dir, "ca.crt", ca.pem),
			MTLSEnvClientPeers: peers,
		}
		if _, _, err := ClientTLSConfigFromEnv(envMap(values), nil); err == nil {
			t.Fatalf("client peer %q must be rejected", peers)
		}
	}
}

func TestClientTLSConfigFromEnvHandshake(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	serverCert, serverKey := newTestCert(t, ca, serverID)
	clientCert, clientKey := newTestCert(t, ca, clientID)
	caFile := writeTestPEM(t, dir, "ca.crt", ca.pem)
	serverCertFile := writeTestPEM(t, dir, "server.crt", serverCert)
	serverKeyFile := writeTestPEM(t, dir, "server.key", serverKey)
	clientCertFile := writeTestPEM(t, dir, "client.crt", clientCert)
	clientKeyFile := writeTestPEM(t, dir, "client.key", clientKey)

	serverTLS, _, err := ServerTLSConfigFromEnv(envMap(map[string]string{
		MTLSEnvMode:         string(MTLSModeEnforce),
		MTLSEnvTrustDomain:  "hnb.local",
		MTLSEnvAllowedPeers: clientID,
		MTLSEnvCertFile:     serverCertFile,
		MTLSEnvKeyFile:      serverKeyFile,
		MTLSEnvCAFile:       caFile,
	}), noopMTLSAudit)
	if err != nil {
		t.Fatalf("server TLS config: %v", err)
	}
	srv := startTestMTLSServer(t, serverTLS)
	clientBase := map[string]string{
		MTLSEnvMode:        string(MTLSModeEnforce),
		MTLSEnvTrustDomain: "hnb.local",
		MTLSEnvCertFile:    clientCertFile,
		MTLSEnvKeyFile:     clientKeyFile,
		MTLSEnvCAFile:      caFile,
	}

	// Exact expected server identity succeeds.
	okValues := make(map[string]string, len(clientBase)+1)
	for k, v := range clientBase {
		okValues[k] = v
	}
	okValues[MTLSEnvClientPeers] = serverID
	clientTLS, enabled, err := ClientTLSConfigFromEnv(envMap(okValues), noopMTLSAudit)
	if err != nil || !enabled {
		t.Fatalf("client TLS config enabled=%v err=%v", enabled, err)
	}
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{TLSClientConfig: clientTLS, Proxy: nil},
	}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("client env handshake failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}

	// Expected server identity not matching the presented SVID fails in enforce.
	var events []MTLSAuditEvent
	badValues := make(map[string]string, len(clientBase)+1)
	for k, v := range clientBase {
		badValues[k] = v
	}
	badValues[MTLSEnvClientPeers] = otherID
	badTLS, _, err := ClientTLSConfigFromEnv(envMap(badValues), func(ev MTLSAuditEvent) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatalf("bad-peer client TLS config: %v", err)
	}
	badClient := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{TLSClientConfig: badTLS, Proxy: nil},
	}
	if _, err := badClient.Get(srv.URL); err == nil {
		t.Fatal("client with mismatched expected server identity must fail in enforce")
	}
	if len(events) == 0 || events[0].Outcome != PeerOutcomeDeny || events[0].ReasonCode != PeerReasonNotAllowed || events[0].Side != "client" {
		t.Fatalf("events=%+v, want client deny/PEER_NOT_ALLOWED", events)
	}
}

func TestMTLSEnforceRequiresAuditSink(t *testing.T) {
	ca := newTestCA(t, "hnb-test-ca")
	dir := t.TempDir()
	certPEM, keyPEM := newTestCert(t, ca, serverID)
	shared := map[string]string{
		MTLSEnvMode:        string(MTLSModeEnforce),
		MTLSEnvTrustDomain: "hnb.local",
		MTLSEnvCertFile:    writeTestPEM(t, dir, "s.crt", certPEM),
		MTLSEnvKeyFile:     writeTestPEM(t, dir, "s.key", keyPEM),
		MTLSEnvCAFile:      writeTestPEM(t, dir, "ca.crt", ca.pem),
	}
	serverValues := make(map[string]string, len(shared)+1)
	for k, v := range shared {
		serverValues[k] = v
	}
	serverValues[MTLSEnvAllowedPeers] = clientID
	if _, _, err := ServerTLSConfigFromEnv(envMap(serverValues), nil); !errors.Is(err, ErrMTLSTransport) {
		t.Fatalf("server enforce without audit err=%v, want ErrMTLSTransport", err)
	}
	clientValues := make(map[string]string, len(shared)+1)
	for k, v := range shared {
		clientValues[k] = v
	}
	clientValues[MTLSEnvClientPeers] = serverID
	if _, _, err := ClientTLSConfigFromEnv(envMap(clientValues), nil); !errors.Is(err, ErrMTLSTransport) {
		t.Fatalf("client enforce without audit err=%v, want ErrMTLSTransport", err)
	}
	if _, _, err := ServerTLSConfigFromEnv(envMap(serverValues), noopMTLSAudit); err != nil {
		t.Fatalf("server enforce with audit failed: %v", err)
	}
	if _, _, err := ClientTLSConfigFromEnv(envMap(clientValues), noopMTLSAudit); err != nil {
		t.Fatalf("client enforce with audit failed: %v", err)
	}
}
