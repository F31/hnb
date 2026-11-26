package observer

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const gatewayAPIPath = "/apis/gateway.networking.k8s.io/v1/gateways"

type GatewayTLSCertificate struct {
	TenantID  string
	TargetID  string
	Namespace string
	Gateway   string
	Listener  string
	Secret    string
	DNSNames  []string
	ExpiresAt time.Time
}

type gatewayAPI struct {
	Metadata objectMetadata `json:"metadata"`
	Spec     struct {
		Listeners []struct {
			Name     string `json:"name"`
			Hostname string `json:"hostname"`
			TLS      struct {
				CertificateRefs []struct {
					Group     *string `json:"group"`
					Kind      *string `json:"kind"`
					Name      string  `json:"name"`
					Namespace *string `json:"namespace"`
				} `json:"certificateRefs"`
			} `json:"tls"`
		} `json:"listeners"`
	} `json:"spec"`
}

type tlsSecretAPI struct {
	Metadata objectMetadata    `json:"metadata"`
	Type     string            `json:"type"`
	Data     map[string]string `json:"data"`
}

func (d *KubeDiscovery) DiscoverGatewayTLSCertificates(ctx context.Context, tenantID, targetID string) ([]GatewayTLSCertificate, error) {
	gateways, err := listPaginated[gatewayAPI](ctx, d, gatewayAPIPath, 512)
	if err != nil {
		if isKubernetesStatus(err, http.StatusNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("list Gateways: %w", err)
	}
	cache := make(map[string]*x509.Certificate)
	facts := make([]GatewayTLSCertificate, 0)
	for _, gateway := range gateways {
		for _, listener := range gateway.Spec.Listeners {
			for _, ref := range listener.TLS.CertificateRefs {
				group := ""
				if ref.Group != nil {
					group = *ref.Group
				}
				kind := "Secret"
				if ref.Kind != nil {
					kind = *ref.Kind
				}
				if group != "" || kind != "Secret" {
					continue
				}
				namespace := gateway.Metadata.Namespace
				if ref.Namespace != nil && *ref.Namespace != "" {
					namespace = *ref.Namespace
				}
				key := namespace + "/" + ref.Name
				cert, cached := cache[key]
				if !cached {
					secret := tlsSecretAPI{}
					err := d.getJSONWithTimeout(ctx, "/api/v1/namespaces/"+namespace+"/secrets/"+ref.Name, &secret)
					if err != nil {
						if isKubernetesStatus(err, http.StatusNotFound) {
							continue
						}
						return nil, fmt.Errorf("read TLS Secret %s: %w", key, err)
					}
					if secret.Type != "kubernetes.io/tls" {
						cache[key] = nil
						continue
					}
					cert = parseTLSCertificate(secret.Data["tls.crt"])
					cache[key] = cert
				}
				if cert == nil {
					continue
				}
				facts = append(facts, GatewayTLSCertificate{
					TenantID: tenantID, TargetID: targetID, Namespace: namespace,
					Gateway: gateway.Metadata.Name, Listener: listener.Name, Secret: ref.Name,
					DNSNames: append([]string(nil), cert.DNSNames...), ExpiresAt: cert.NotAfter.UTC(),
				})
			}
		}
	}
	return facts, nil
}

func parseTLSCertificate(encoded string) *x509.Certificate {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	return cert
}

func RenderCertificateMetrics(facts []GatewayTLSCertificate) string {
	var out strings.Builder
	out.WriteString("# HELP hnb_tls_certificate_expiry_timestamp_seconds Gateway TLS certificate expiry timestamp.\n")
	out.WriteString("# TYPE hnb_tls_certificate_expiry_timestamp_seconds gauge\n")
	for _, fact := range facts {
		hostname := ""
		if len(fact.DNSNames) > 0 {
			hostname = fact.DNSNames[0]
		}
		fmt.Fprintf(&out,
			`hnb_tls_certificate_expiry_timestamp_seconds{hnb_tenant_id=%q,hnb_target_id=%q,namespace=%q,gateway=%q,listener=%q,secret=%q,hostname=%q} %d`+"\n",
			fact.TenantID, fact.TargetID, fact.Namespace, fact.Gateway, fact.Listener, fact.Secret, hostname, fact.ExpiresAt.Unix())
	}
	return out.String()
}
