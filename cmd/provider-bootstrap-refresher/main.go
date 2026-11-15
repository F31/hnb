package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	defaultNamespace       = "hnb-system"
	defaultProviderSecret  = "hnb-provider-tokens"
	defaultAdminSecret     = "hnb-admin"
	defaultTenantBSecret   = "hnb-tenant-b-admin"
	defaultTenantBUsername = "tenant-b-admin"
	defaultRefreshInterval = 25 * time.Second
	defaultCredentialTTL   = 50 * time.Second
)

type config struct {
	apiServerURL     string
	namespace        string
	providerSecret   string
	adminSecret      string
	tenantBSecret    string
	tenantBUsername  string
	refreshInterval  time.Duration
	credentialTTL    time.Duration
	runOnce          bool
	kubeTokenFile    string
	kubeCAFile       string
	kubeAPIServer    string
	inClusterKubeAPI bool
}

type secretResponse struct {
	Data map[string]string `json:"data"`
}

type apiResponse struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

type loginData struct {
	AccessToken string `json:"access_token"`
}

type identity struct {
	ID       string `json:"id"`
	Audience string `json:"audience"`
	Status   string `json:"status"`
}

type credentialData struct {
	Credential string `json:"credential"`
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	for {
		if err := refresh(cfg); err != nil {
			log.Printf("refresh failed: %v", err)
			if cfg.runOnce {
				os.Exit(1)
			}
			time.Sleep(10 * time.Second)
			continue
		}
		log.Printf("provider bootstrap credentials refreshed")
		if cfg.runOnce {
			return
		}
		time.Sleep(cfg.refreshInterval)
	}
}

func loadConfig() (config, error) {
	cfg := config{
		apiServerURL:    strings.TrimRight(os.Getenv("APISERVER_URL"), "/"),
		namespace:       envOr("NAMESPACE", defaultNamespace),
		providerSecret:  envOr("PROVIDER_SECRET_NAME", defaultProviderSecret),
		adminSecret:     envOr("ADMIN_SECRET_NAME", defaultAdminSecret),
		tenantBSecret:   envOr("TENANT_B_ADMIN_SECRET_NAME", defaultTenantBSecret),
		tenantBUsername: envOr("TENANT_B_ADMIN_USERNAME", defaultTenantBUsername),
		kubeTokenFile:   envOr("KUBE_TOKEN_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/token"),
		kubeCAFile:      envOr("KUBE_CA_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"),
	}
	cfg.refreshInterval = durationEnv("REFRESH_INTERVAL", defaultRefreshInterval)
	cfg.credentialTTL = durationEnv("CREDENTIAL_TTL", defaultCredentialTTL)
	cfg.runOnce = strings.TrimSpace(os.Getenv("RUN_ONCE")) == "true"
	if cfg.apiServerURL == "" {
		return cfg, fmt.Errorf("APISERVER_URL is required")
	}
	if cfg.kubeAPIServer = strings.TrimRight(os.Getenv("KUBERNETES_API_URL"), "/"); cfg.kubeAPIServer == "" {
		host := os.Getenv("KUBERNETES_SERVICE_HOST")
		port := envOr("KUBERNETES_SERVICE_PORT", "443")
		if host == "" {
			return cfg, fmt.Errorf("KUBERNETES_API_URL or in-cluster service host is required")
		}
		cfg.kubeAPIServer = "https://" + host + ":" + port
		cfg.inClusterKubeAPI = true
	}
	return cfg, nil
}

func refresh(cfg config) error {
	adminPassword, err := readSecretValue(cfg, cfg.adminSecret, "password")
	if err != nil {
		return fmt.Errorf("read admin secret: %w", err)
	}
	adminToken, err := login(cfg.apiServerURL, "admin", adminPassword)
	if err != nil {
		return fmt.Errorf("admin login: %w", err)
	}
	kubernetes, err := issueForAudience(cfg, adminToken, "hnb-kubernetes-provider")
	if err != nil {
		return err
	}
	lifecycle, err := issueForAudience(cfg, adminToken, "hnb-runtime-target-lifecycle-provider")
	if err != nil {
		return err
	}

	tenantB := ""
	tenantBLifecycle := ""
	tenantPassword, err := readSecretValue(cfg, cfg.tenantBSecret, "password")
	if err == nil && tenantPassword != "" {
		tenantToken, err := login(cfg.apiServerURL, cfg.tenantBUsername, tenantPassword)
		if err != nil {
			return fmt.Errorf("tenant B login: %w", err)
		}
		tenantB, err = issueForAudience(cfg, tenantToken, "hnb-kubernetes-provider")
		if err != nil {
			return err
		}
		tenantBLifecycle, err = issueForAudience(cfg, tenantToken, "hnb-runtime-target-lifecycle-provider")
		if err != nil {
			return err
		}
	} else {
		tenantB, err = readSecretValue(cfg, cfg.providerSecret, "kubernetes-tenant-b")
		if err != nil {
			tenantB = ""
		}
		tenantBLifecycle, err = readSecretValue(cfg, cfg.providerSecret, "lifecycle-tenant-b")
		if err != nil {
			tenantBLifecycle = ""
		}
	}

	data := map[string]string{
		"kubernetes": base64.StdEncoding.EncodeToString([]byte(kubernetes)),
		"lifecycle":  base64.StdEncoding.EncodeToString([]byte(lifecycle)),
	}
	if tenantB != "" {
		data["kubernetes-tenant-b"] = base64.StdEncoding.EncodeToString([]byte(tenantB))
	}
	if tenantBLifecycle != "" {
		data["lifecycle-tenant-b"] = base64.StdEncoding.EncodeToString([]byte(tenantBLifecycle))
	}
	return patchSecret(cfg, cfg.providerSecret, data)
}

func issueForAudience(cfg config, access, audience string) (string, error) {
	identities, err := listIdentities(cfg.apiServerURL, access)
	if err != nil {
		return "", fmt.Errorf("list service identities: %w", err)
	}
	var identityID string
	for _, item := range identities {
		if item.Status == "active" && item.Audience == audience {
			identityID = item.ID
			break
		}
	}
	if identityID == "" {
		return "", fmt.Errorf("active service identity for audience %q not found", audience)
	}
	return issueCredential(cfg, access, identityID)
}

func login(base, username, password string) (string, error) {
	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		return "", err
	}
	data, status, err := doJSON(http.DefaultClient, http.MethodPost, base+"/api/v1/auth/login", "", body)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("login status %d", status)
	}
	var response apiResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return "", fmt.Errorf("decode login response (%d bytes): %w", len(data), err)
	}
	var payload loginData
	if err := json.Unmarshal(response.Data, &payload); err != nil {
		return "", fmt.Errorf("decode login data: %w", err)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("login returned no access token")
	}
	return payload.AccessToken, nil
}

func listIdentities(base, access string) ([]identity, error) {
	data, status, err := doJSON(http.DefaultClient, http.MethodGet, base+"/api/v1/service-identities", access, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("list identities status %d", status)
	}
	var response apiResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode identities response (%d bytes): %w", len(data), err)
	}
	var items []identity
	if err := json.Unmarshal(response.Data, &items); err != nil {
		return nil, fmt.Errorf("decode identities data: %w", err)
	}
	return items, nil
}

func issueCredential(cfg config, access, identityID string) (string, error) {
	body, _ := json.Marshal(map[string]int{"ttlSeconds": int(cfg.credentialTTL.Seconds())})
	data, status, err := doJSON(http.DefaultClient, http.MethodPost,
		cfg.apiServerURL+"/api/v1/service-identities/"+identityID+"/credentials", access, body)
	if err != nil {
		return "", fmt.Errorf("issue credential: %w", err)
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("issue credential status %d", status)
	}
	var payload credentialData
	if err := json.Unmarshal(data, &payload); err != nil || payload.Credential == "" {
		var response apiResponse
		if err := json.Unmarshal(data, &response); err != nil {
			return "", fmt.Errorf("decode credential response (%d bytes): %w", len(data), err)
		}
		if err := json.Unmarshal(response.Data, &payload); err != nil {
			return "", fmt.Errorf("decode credential data: %w", err)
		}
	}
	if payload.Credential == "" {
		return "", fmt.Errorf("issue credential returned empty credential")
	}
	return payload.Credential, nil
}

func doJSON(client *http.Client, method, url, access string, body []byte) ([]byte, int, error) {
	request, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		request.Header.Set("Authorization", "Bearer "+access)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, response.StatusCode, err
	}
	return data, response.StatusCode, nil
}

func readSecretValue(cfg config, name, key string) (string, error) {
	client, err := kubeClient(cfg)
	if err != nil {
		return "", err
	}
	data, status, err := doJSON(client, http.MethodGet,
		cfg.kubeAPIServer+"/api/v1/namespaces/"+cfg.namespace+"/secrets/"+name, kubeToken(cfg), nil)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("get secret %s status %d", name, status)
	}
	var secret secretResponse
	if err := json.Unmarshal(data, &secret); err != nil {
		return "", fmt.Errorf("decode secret %s: %w", name, err)
	}
	encoded, ok := secret.Data[key]
	if !ok {
		return "", fmt.Errorf("secret %s missing key %s", name, key)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	return string(decoded), nil
}

func patchSecret(cfg config, name string, data map[string]string) error {
	client, err := kubeClient(cfg)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPatch,
		cfg.kubeAPIServer+"/api/v1/namespaces/"+cfg.namespace+"/secrets/"+name, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/merge-patch+json")
	request.Header.Set("Authorization", "Bearer "+kubeToken(cfg))
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		return fmt.Errorf("patch secret %s status %d: %s", name, response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func kubeClient(cfg config) (*http.Client, error) {
	if !cfg.inClusterKubeAPI {
		return http.DefaultClient, nil
	}
	ca, err := os.ReadFile(cfg.kubeCAFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, fmt.Errorf("parse Kubernetes CA")
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}, nil
}

func kubeToken(cfg config) string {
	data, err := os.ReadFile(cfg.kubeTokenFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
