package observer

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverGatewayTLSCertificatesReadsSecretExpiry(t *testing.T) {
	certServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certServer.Certificate().Raw})
	certServer.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case gatewayAPIPath:
			writeJSON(t, w, map[string]any{"items": []any{map[string]any{
				"metadata": map[string]any{"name": "public", "namespace": "default"},
				"spec": map[string]any{"listeners": []any{map[string]any{
					"name": "https", "hostname": "portal.example.com",
					"tls": map[string]any{"certificateRefs": []any{map[string]any{"kind": "Secret", "name": "portal-tls"}}},
				}}},
			}}})
		case "/api/v1/namespaces/default/secrets/portal-tls":
			writeJSON(t, w, map[string]any{
				"metadata": map[string]any{"name": "portal-tls", "namespace": "default"},
				"type":     "kubernetes.io/tls",
				"data":     map[string]string{"tls.crt": base64.StdEncoding.EncodeToString(certPEM)},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	discovery := NewKubeDiscovery(server.URL, "")
	facts, err := discovery.DiscoverGatewayTLSCertificates(context.Background(), "tenant-a", "target-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(facts) != 1 || facts[0].Gateway != "public" || facts[0].Listener != "https" || facts[0].Secret != "portal-tls" || facts[0].ExpiresAt.IsZero() {
		t.Fatalf("facts = %+v", facts)
	}
	rendered := RenderCertificateMetrics(facts)
	for _, want := range []string{"hnb_tls_certificate_expiry_timestamp_seconds", `hnb_tenant_id="tenant-a"`, `hnb_target_id="target-a"`, `gateway="public"`, `secret="portal-tls"`} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("metric missing %q: %s", want, rendered)
		}
	}
}

func TestDiscoverGatewayTLSCertificatesWithoutGatewayAPI(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	facts, err := NewKubeDiscovery(server.URL, "").DiscoverGatewayTLSCertificates(context.Background(), "tenant-a", "target-a")
	if err != nil || len(facts) != 0 {
		t.Fatalf("facts=%+v err=%v", facts, err)
	}
}
