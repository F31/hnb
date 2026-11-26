package handler

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestBuildNetworkInventoryMapsLiveObjects(t *testing.T) {
	classes := clusterResourceResult{StatusCode: 200, Body: []byte(`{"items":[{"metadata":{"name":"traefik"},"spec":{"controllerName":"traefik.io/gateway-controller"},"status":{"conditions":[{"type":"Accepted","status":"True","reason":"Accepted"}]}}]}`)}
	gateways := clusterResourceResult{StatusCode: 200, Body: []byte(`{"items":[{"metadata":{"name":"hnb-gateway","namespace":"hnb-app"},"spec":{"gatewayClassName":"traefik"},"status":{"addresses":[{"type":"IPAddress","value":"10.60.131.187"}],"conditions":[{"type":"Programmed","status":"True"}]}}]}`)}
	routes := clusterResourceResult{StatusCode: 200, Body: []byte(`{"items":[{"metadata":{"name":"portal","namespace":"hnb-app"},"spec":{"hostnames":["portal.example.test"],"parentRefs":[{"name":"hnb-gateway"}],"rules":[{"backendRefs":[{"name":"portal","port":8080}]}]},"status":{"parents":[{"conditions":[{"type":"Accepted","status":"True"},{"type":"ResolvedRefs","status":"True"}]}]}}]}`)}
	policies := clusterResourceResult{StatusCode: 200, Body: []byte(`{"items":[{"metadata":{"name":"deny-all","namespace":"demo","labels":{"hnb.io/managed-by":"hnb"},"creationTimestamp":"2026-11-16T00:00:00Z"},"spec":{"podSelector":{},"policyTypes":["Ingress"],"ingress":[]}}]}`)}

	inventory := buildNetworkInventory("cluster-a", classes, gateways, routes, policies)
	if !inventory.GatewayAPI.Available || !inventory.NetworkPolicies.Available {
		t.Fatalf("sections unavailable: %+v", inventory)
	}
	if len(inventory.GatewayAPI.GatewayClasses) != 1 || !inventory.GatewayAPI.GatewayClasses[0].Accepted {
		t.Fatalf("gateway classes = %+v", inventory.GatewayAPI.GatewayClasses)
	}
	if len(inventory.GatewayAPI.Gateways) != 1 || !inventory.GatewayAPI.Gateways[0].Programmed || inventory.GatewayAPI.Gateways[0].Addresses[0] != "10.60.131.187" {
		t.Fatalf("gateways = %+v", inventory.GatewayAPI.Gateways)
	}
	route := inventory.GatewayAPI.HTTPRoutes[0]
	if !route.Accepted || !route.ResolvedRefs || route.BackendRefs[0] != "portal:8080" || route.ParentRefs[0] != "hnb-app/hnb-gateway" {
		t.Fatalf("route = %+v", route)
	}
	policy := inventory.NetworkPolicies.Items[0]
	if policy.Name != "deny-all" || !policy.Managed || policy.PolicyTypes[0] != "Ingress" {
		t.Fatalf("policy = %+v", policy)
	}
}

func TestBuildNetworkInventoryReportsUnavailableGatewayAPI(t *testing.T) {
	missing := clusterResourceResult{StatusCode: 404, Err: "target returned HTTP 404"}
	inventory := buildNetworkInventory("cluster-a", missing, missing, missing, clusterResourceResult{StatusCode: 200, Body: []byte(`{"items":[]}`)})
	if inventory.GatewayAPI.Available || !inventory.NetworkPolicies.Available {
		t.Fatalf("unexpected availability: %+v", inventory)
	}
	if len(inventory.Diagnostics) < 2 || inventory.Diagnostics[0].Code != "GATEWAY_API_UNAVAILABLE" {
		t.Fatalf("diagnostics = %+v", inventory.Diagnostics)
	}
}

func TestInspectTLSSecretValidatesKeyExpiryAndHostname(t *testing.T) {
	certPEM, keyPEM, err := testCertificate("portal.example.test", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"type":"kubernetes.io/tls","data":{"tls.crt":"` + base64.StdEncoding.EncodeToString(certPEM) + `","tls.key":"` + base64.StdEncoding.EncodeToString(keyPEM) + `"}}`
	certificate, diagnostics := inspectTLSSecret(clusterResourceResult{StatusCode: 200, Body: []byte(body)}, "portal-tls", "portal.example.test", "hnb-app/hnb-gateway/https")
	if certificate.Status != "valid" || len(diagnostics) != 0 || len(certificate.DNSNames) != 1 {
		t.Fatalf("certificate=%+v diagnostics=%+v", certificate, diagnostics)
	}
	_, diagnostics = inspectTLSSecret(clusterResourceResult{StatusCode: 200, Body: []byte(body)}, "portal-tls", "other.example.test", "hnb-app/hnb-gateway/https")
	if len(diagnostics) != 1 || diagnostics[0].Code != "CERTIFICATE_HOSTNAME_MISMATCH" {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
	expiredCert, expiredKey, err := testCertificate("portal.example.test", time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	expiredBody := `{"type":"kubernetes.io/tls","data":{"tls.crt":"` + base64.StdEncoding.EncodeToString(expiredCert) + `","tls.key":"` + base64.StdEncoding.EncodeToString(expiredKey) + `"}}`
	_, diagnostics = inspectTLSSecret(clusterResourceResult{StatusCode: 200, Body: []byte(expiredBody)}, "portal-tls", "portal.example.test", "hnb-app/hnb-gateway/https")
	if len(diagnostics) != 1 || diagnostics[0].Code != "CERTIFICATE_EXPIRED" {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
}

func testCertificate(hostname string, notBefore, notAfter time.Time) ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: hostname},
		DNSNames: []string{hostname}, NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

func TestBackendDiagnosticsDetectsMissingServicePortAndEndpoints(t *testing.T) {
	service := clusterResourceResult{StatusCode: 200, Body: []byte(`{"spec":{"ports":[{"port":80}]}}`)}
	endpoints := clusterResourceResult{StatusCode: 200, Body: []byte(`{"subsets":[{"addresses":[{"ip":"10.0.0.1"}]}]}`)}
	if diagnostics := backendDiagnostics(service, endpoints, "web", "80", "default/route -> web:80"); len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if diagnostics := backendDiagnostics(clusterResourceResult{Err: "not found"}, endpoints, "web", "80", "default/route -> web:80"); diagnostics[0].Code != "BACKEND_SERVICE_MISSING" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if diagnostics := backendDiagnostics(service, endpoints, "web", "443", "default/route -> web:443"); diagnostics[0].Code != "BACKEND_PORT_MISSING" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if diagnostics := backendDiagnostics(service, clusterResourceResult{StatusCode: 200, Body: []byte(`{"subsets":[]}`)}, "web", "80", "default/route -> web:80"); diagnostics[0].Code != "BACKEND_NO_ENDPOINTS" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}
