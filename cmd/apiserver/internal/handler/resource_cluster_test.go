package handler

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core"
	"github.com/F31/hnb/pkg/iam"
)

func resourceTrustedContext() iam.TrustedContext {
	return iam.TrustedContext{SubjectID: "subject-a", SubjectType: "user", MembershipID: "membership-a", TenantID: "tenant-a", PolicyVersion: "default:1", CorrelationID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c1", ScopedPermissions: []iam.ScopedPermission{
		{TenantID: "tenant-a", ResourceKind: "cluster", Action: iam.ActionCreate},
	}}
}

type resourceDelegationKeys struct{ key *ecdsa.PrivateKey }

func (k resourceDelegationKeys) CurrentSigningKey(context.Context) (string, *ecdsa.PrivateKey, error) {
	return "delegation-key", k.key, nil
}

func newDelegatingResourceHandler(t *testing.T, platformURL string) *ResourceClusterHandler {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := iam.NewDelegationSigner(iam.DelegationConfig{
		Issuer: "https://issuer.example", Audience: "hnb-platform-api", ServiceSubject: "hnb-apiserver", TTL: 30 * time.Second,
	}, resourceDelegationKeys{key: key})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewResourceClusterHandler(nil, platformURL)
	handler.ConfigureDelegation(signer)
	return handler
}

func withTrusted(req *http.Request) *http.Request {
	return req.WithContext(iam.WithTrustedContext(req.Context(), resourceTrustedContext()))
}

func TestResourceClusterHandlerKubernetesVersionDictionary(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/dictionaries/cluster.versions", nil))
	rec := httptest.NewRecorder()
	handler.KubernetesVersionDictionary(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"dictionaryId":"resource.cluster.kubernetesVersions"`) || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("unexpected dictionary body: %s", rec.Body.String())
	}
}

func TestVersionCatalogRequiresEvidence(t *testing.T) {
	ready := true
	catalog := kubernetesVersionCatalogPayload{Items: []kubernetesVersionCatalogItem{
		{dictionaryItem: dictionaryItem{Code: "unverified", IntegrationTestStatus: "passed", OfflineBundleAvailable: &ready}},
		{dictionaryItem: dictionaryItem{Code: "verified", IntegrationTestStatus: "passed", OfflineBundleAvailable: &ready}, IntegrationReport: "reports/create-online.json"},
	}}
	items := evidenceBackedVersions(catalog)
	if len(items) != 1 || items[0].Code != "verified" || *items[0].OfflineBundleAvailable {
		t.Fatalf("unsupported release claims escaped evidence gate: %+v", items)
	}
}

func validImportIntentBody(idempotencyKey string) string {
	return `{"apiVersion":"hnb.io/v1","kind":"ImportRuntimeTarget","metadata":{"idempotencyKey":"` + idempotencyKey + `","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetKind":"KubernetesTarget","displayName":"cluster-a","credentialSecretRef":{"provider":"config","scope":"tenant-a","name":"kubeconfig-a"}}}`
}

func TestImportSemanticDigestOmitsUnrelatedVolumeFields(t *testing.T) {
	var envelope bffIntentEnvelope
	if err := json.Unmarshal([]byte(validImportIntentBody("digest-contract")), &envelope); err != nil {
		t.Fatal(err)
	}
	// This is the canonical ImportRuntimeTarget document used by platform-api.
	// A typed nil dependency slice placed in an interface serializes as null,
	// which must not appear in a cluster import commitment.
	want := core.IntentSemanticDigest(core.IntentSemanticDocument{
		APIVersion: "hnb.io/v1", Kind: "ImportRuntimeTarget",
		TargetKind: "KubernetesTarget", DisplayName: "cluster-a",
		CredentialSecretRef: &core.IntentSecretReference{Provider: "config", Scope: "tenant-a", Name: "kubeconfig-a"},
	})
	if got := bffIntentSemanticDigest(envelope); got != want {
		t.Fatalf("BFF digest %s differs from import contract %s", got, want)
	}
}

func TestResourceClusterHandlerForwardsIntentToPlatformAPI(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/intents" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		got := r.Header.Get("Authorization")
		if !strings.HasPrefix(got, "Bearer ey") || got == "Bearer token" {
			t.Errorf("delegated auth header = %q", got)
		}
		parts := strings.Split(strings.TrimPrefix(got, "Bearer "), ".")
		if len(parts) != 3 {
			t.Fatalf("delegation is not a compact JWS")
		}
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		var claims map[string]any
		if err := json.Unmarshal(payload, &claims); err != nil {
			t.Fatal(err)
		}
		if claims["sub"] != "hnb-apiserver" || claims["actorSubject"] != "subject-a" || claims["tenantId"] != "tenant-a" ||
			claims["membershipId"] != "membership-a" || claims["correlationId"] != "018f6c2a-4a64-7b58-9cc3-9f70462f36c1" ||
			claims["intentKind"] != "ImportRuntimeTarget" || claims["action"] != "create" || claims["semanticDigest"] != r.Header.Get("X-Semantic-Digest") {
			t.Fatalf("unexpected delegation claims: %#v", claims)
		}
		if got := r.Header.Get("X-Tenant-ID"); got != "" {
			t.Errorf("untrusted tenant header forwarded = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"intentId":"cluster-1","operationId":"op-1","planId":"plan-1","kind":"ImportRuntimeTarget","status":"queued","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1","createdAt":"2026-08-01T00:00:00Z","semanticDigest":"sha256:platform","replayed":false}`))
	}))
	defer platform.Close()

	handler := newDelegatingResourceHandler(t, platform.URL)
	body := validImportIntentBody("cluster-1")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(body)))
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("X-Tenant-ID", "tenant-a")
	req.Header.Set("X-Correlation-ID", "018f6c2a-4a64-7b58-9cc3-9f70462f36c1")
	rec := httptest.NewRecorder()

	handler.SubmitRuntimeIntent(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	for _, want := range []string{`"intentId":"cluster-1"`, `"operationId":"op-1"`, `"executionPlanId":"plan-1"`, `"status":"operationCommitted"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("response missing %s: %s", want, got)
		}
	}
}

func TestResourceClusterHandlerRejectsInvalidIntent(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents",
		strings.NewReader(`{"apiVersion":"hnb.io/v1","kind":"Bogus","metadata":{"idempotencyKey":"k1","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetRef":"t","scopeRef":"s"}}`)))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestResourceClusterHandlerRejectsNonClusterIntentBeforeForwarding(t *testing.T) {
	forwarded := false
	platform := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded = true }))
	defer platform.Close()
	handler := NewResourceClusterHandler(nil, platform.URL)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents",
		strings.NewReader(`{"apiVersion":"hnb.io/v1","kind":"InstallRelease","metadata":{"idempotencyKey":"k1","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetRef":"t","scopeRef":"s"}}`)))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusBadRequest || forwarded {
		t.Fatalf("status = %d, forwarded = %v", rec.Code, forwarded)
	}
}

func TestResourceClusterHandlerMapsPlatformUnavailable(t *testing.T) {
	handler := newDelegatingResourceHandler(t, "http://127.0.0.1:1")
	handler.client = &http.Client{Timeout: 50 * time.Millisecond}
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents",
		strings.NewReader(validImportIntentBody("k1"))))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" || !strings.Contains(rec.Body.String(), `"code":"UPSTREAM_UNAVAILABLE"`) || !strings.Contains(rec.Body.String(), `"retryable":true`) {
		t.Fatalf("unexpected problem: %s", rec.Body.String())
	}
}

func TestResourceClusterHandlerMapsBoundedDomainProblem(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"type":"https://internal/problems/conflict","title":"Internal detail","status":409,"detail":"password=secret token=abc","code":"IDEMPOTENCY_CONFLICT","correlationId":"attacker","traceId":"attacker","stack":"sensitive stack","violations":[{"field":"spec.targetId","code":"INVALID_VALUE","message":"invalid"}]}`))
	}))
	defer platform.Close()
	handler := newDelegatingResourceHandler(t, platform.URL)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(validImportIntentBody("problem-map"))))
	req.Header.Set("X-Correlation-ID", "018f6c2a-4a64-7b58-9cc3-9f70462f36c1")
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, forbidden := range []string{"password", "secret", "token=", "sensitive stack", "attacker"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("problem leaked %q: %s", forbidden, body)
		}
	}
	for _, required := range []string{`"code":"IDEMPOTENCY_CONFLICT"`, `"status":409`, `"correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"`, `"violations"`} {
		if !strings.Contains(body, required) {
			t.Fatalf("problem missing %s: %s", required, body)
		}
	}
}

func TestResourceClusterHandlerRejectsMalformedUpstreamProblem(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<html>password=secret internal-host:5432</html>`))
	}))
	defer platform.Close()
	handler := newDelegatingResourceHandler(t, platform.URL)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(validImportIntentBody("malformed-problem"))))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"code":"UPSTREAM_UNAVAILABLE"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "5432") {
		t.Fatalf("upstream body leaked: %s", rec.Body.String())
	}
}

func TestResourceClusterHandlerRejectsIdempotencyHeaderMismatch(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	body := validImportIntentBody("key-body")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(body)))
	req.Header.Set("Idempotency-Key", "key-header")
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestResourceClusterHandlerRejectsCorrelationHeaderMismatch(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	body := validImportIntentBody("k1")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(body)))
	req.Header.Set("X-Correlation-ID", "different-id")
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestResourceClusterHandlerRejectsCallerSelectedProviderAndSteps(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	for _, injected := range []string{
		`{"providerId":"runtime-target.lifecycle.kubernetes"}`,
		`{"steps":[{"type":"shell"}]}`,
	} {
		body := `{"apiVersion":"hnb.io/v1","kind":"ImportRuntimeTarget","metadata":{"idempotencyKey":"k1","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetKind":"KubernetesTarget","displayName":"cluster-a","parameters":` + injected + `}}`
		req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(body)))
		rec := httptest.NewRecorder()
		handler.SubmitRuntimeIntent(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("injected=%s status=%d body=%s", injected, rec.Code, rec.Body.String())
		}
	}
}

func TestResourceClusterHandlerForwardsSemanticDigest(t *testing.T) {
	var receivedDigest string
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedDigest = r.Header.Get("X-Semantic-Digest")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"intentId":"i1","operationId":"op-1","planId":"p1","status":"queued","createdAt":"2026-08-01T00:00:00Z","semanticDigest":"sha256:platform","replayed":false}`))
	}))
	defer platform.Close()

	handler := newDelegatingResourceHandler(t, platform.URL)
	body := validImportIntentBody("k1")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(body)))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}
	if receivedDigest == "" {
		t.Fatal("X-Semantic-Digest header not forwarded")
	}
	if !strings.HasPrefix(receivedDigest, "sha256:") {
		t.Fatalf("unexpected digest format: %s", receivedDigest)
	}
}

func TestBFFIntentSemanticDigestIgnoresTransportMetadataAndMapOrder(t *testing.T) {
	var first, second bffIntentEnvelope
	if err := json.Unmarshal([]byte(validImportIntentBody("key-a")), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(validImportIntentBody("key-b")), &second); err != nil {
		t.Fatal(err)
	}
	first.Spec.Parameters = map[string]any{"b": 2, "a": 1}
	second.Spec.Parameters = map[string]any{"a": 1, "b": 2}
	second.Metadata.CorrelationID = "018f6c2a-4a64-7b58-9cc3-9f70462f36c2"
	if bffIntentSemanticDigest(first) != bffIntentSemanticDigest(second) {
		t.Fatal("transport metadata or map order changed semantic digest")
	}
}

func TestResourceClusterHandlerFailsClosedWithoutPlatformAPI(t *testing.T) {
	handler := NewResourceClusterHandler(nil, "")
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/runtime-intents", strings.NewReader(validImportIntentBody("no-platform"))))
	rec := httptest.NewRecorder()
	handler.SubmitRuntimeIntent(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestResourceClusterHandlerForwardsDescriptionUpdate(t *testing.T) {
	const targetID = "3b9b7e0e-5a1c-4f2d-9b4a-7c6d5e4f3a2b"
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/v1/targets/"+targetID+"/description" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Tenant-ID"); got != "" {
			t.Errorf("untrusted tenant header forwarded = %q", got)
		}
		if got := r.Header.Get("X-Correlation-ID"); got != "018f6c2a-4a64-7b58-9cc3-9f70462f36c1" {
			t.Errorf("correlation header = %q", got)
		}
		got := r.Header.Get("Authorization")
		parts := strings.Split(strings.TrimPrefix(got, "Bearer "), ".")
		if len(parts) != 3 {
			t.Fatalf("delegation is not a compact JWS")
		}
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		var claims map[string]any
		if err := json.Unmarshal(payload, &claims); err != nil {
			t.Fatal(err)
		}
		scope, ok := claims["scope"].(map[string]any)
		if !ok || scope["resourceKind"] != "cluster-metadata" || scope["resourceId"] != targetID {
			t.Fatalf("unexpected delegation scope: %#v", claims["scope"])
		}
		if claims["action"] != "update" || claims["intentKind"] != "" || claims["semanticDigest"] != "" {
			t.Fatalf("unexpected delegation claims: %#v", claims)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"updated"}`))
	}))
	defer platform.Close()

	handler := newDelegatingResourceHandler(t, platform.URL)
	body := `{"description":"edge cluster note"}`
	req := withTrusted(httptest.NewRequest(http.MethodPatch, "/api/v1/resources/clusters/"+targetID+"/description", strings.NewReader(body)))
	req.SetPathValue("id", targetID)
	req.Header.Set("X-Tenant-ID", "tenant-a")
	req.Header.Set("X-Correlation-ID", "018f6c2a-4a64-7b58-9cc3-9f70462f36c1")
	rec := httptest.NewRecorder()

	handler.UpdateClusterDescription(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"status":"updated"`) {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestResourceClusterHandlerForwardsKubeconfigDownload(t *testing.T) {
	const targetID = "3b9b7e0e-5a1c-4f2d-9b4a-7c6d5e4f3a2b"
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/targets/"+targetID+"/kubeconfig:issue" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		got := r.Header.Get("Authorization")
		parts := strings.Split(strings.TrimPrefix(got, "Bearer "), ".")
		if len(parts) != 3 {
			t.Fatalf("delegation is not a compact JWS")
		}
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		var claims map[string]any
		if err := json.Unmarshal(payload, &claims); err != nil {
			t.Fatal(err)
		}
		scope, ok := claims["scope"].(map[string]any)
		if !ok || scope["resourceKind"] != "cluster-metadata" || scope["resourceId"] != targetID {
			t.Fatalf("unexpected delegation scope: %#v", claims["scope"])
		}
		if claims["action"] != "execute" || claims["intentKind"] != "" || claims["semanticDigest"] != "" {
			t.Fatalf("unexpected delegation claims: %#v", claims)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"kubeconfig":"apiVersion: v1\nclusters: []","filename":"` + targetID + `.kubeconfig"}`))
	}))
	defer platform.Close()

	handler := newDelegatingResourceHandler(t, platform.URL)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/"+targetID+"/kubeconfig:download", nil))
	req.SetPathValue("id", targetID)
	req.Header.Set("X-Tenant-ID", "tenant-a")
	req.Header.Set("X-Correlation-ID", "018f6c2a-4a64-7b58-9cc3-9f70462f36c1")
	rec := httptest.NewRecorder()

	handler.DownloadKubeConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"filename":"`+targetID+`.kubeconfig"`) {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestClusterAcceptanceSeparatesAcceptedFromAvailable(t *testing.T) {
	now := time.Now().UTC()
	pending := clusterAcceptanceFor("REGISTERING", "UNKNOWN", "UNKNOWN", "UNKNOWN", nil, now, 0, 0, "")
	if !pending.Accepted || pending.Available || pending.ObservationState != "pending" {
		t.Fatalf("import accepted but unobserved must not be available: %+v", pending)
	}
	observed := clusterAcceptanceFor("ACTIVE", "HEALTHY", "CONNECTED", "FRESH", &now, now, 2, 7, "agent")
	if !observed.Accepted || !observed.Available || observed.ObservationState != "observed" ||
		observed.ObservationGeneration != 2 || observed.ObservationRevision != 7 || observed.ObservationSource != "agent" {
		t.Fatalf("fresh active target should be available with watermark: %+v", observed)
	}
	stale := clusterAcceptanceFor("ACTIVE", "HEALTHY", "CONNECTED", "STALE", &now, now, 2, 8, "agent")
	if !stale.Accepted || stale.Available || stale.ObservationState != "stale" {
		t.Fatalf("stale observation must not be available: %+v", stale)
	}
	unknown := clusterAcceptanceFor("UNKNOWN", "UNKNOWN", "UNKNOWN", "UNKNOWN", nil, time.Time{}, 0, 0, "")
	if unknown.Accepted || unknown.Available {
		t.Fatalf("unknown lifecycle must not be accepted: %+v", unknown)
	}
}

func TestValidateBFFManageNodeIntent(t *testing.T) {
	valid := bffIntentEnvelope{Kind: "ManageNode", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "cordon", "nodeName": "worker-1"}}}
	if err := validateBFFClusterIntent(valid); err != nil {
		t.Fatalf("valid ManageNode rejected: %v", err)
	}
	drain := valid
	drain.Spec.Parameters = map[string]any{"action": "drain", "nodeName": "worker-1"}
	if err := validateBFFClusterIntent(drain); err != nil {
		t.Fatalf("valid drain ManageNode rejected: %v", err)
	}
	replace := valid
	replace.Spec.SSHSecretRef = &bffIntentSecretRef{Provider: "local", Scope: "tenant", Name: "ssh", Version: "1"}
	replace.Spec.Parameters = map[string]any{"action": "replace", "nodeName": "worker-1", "nodeUID": "uid-1", "replacement": map[string]any{"name": "worker-2", "port": float64(22)}}
	if err := validateBFFClusterIntent(replace); err != nil {
		t.Fatalf("valid replace ManageNode rejected: %v", err)
	}
	for name, mutate := range map[string]func(*bffIntentEnvelope){
		"edge":   func(e *bffIntentEnvelope) { e.Spec.TargetKind = "EdgeRuntimeTarget" },
		"action": func(e *bffIntentEnvelope) { e.Spec.Parameters["action"] = "delete" },
		"node":   func(e *bffIntentEnvelope) { e.Spec.Parameters["nodeName"] = "" },
		"extra":  func(e *bffIntentEnvelope) { e.Spec.Parameters["x"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			e := valid
			e.Spec.Parameters = map[string]any{"action": "cordon", "nodeName": "worker-1"}
			mutate(&e)
			if err := validateBFFClusterIntent(e); err == nil {
				t.Fatal("invalid ManageNode accepted")
			}
		})
	}
}

func TestValidateBFFNetworkPolicyIntent(t *testing.T) {
	apply := bffIntentEnvelope{Kind: "ApplyNetworkPolicy", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "apply", "namespace": "default", "name": "allow-web", "policyTypes": []any{"Ingress"}}}}
	if err := validateBFFClusterIntent(apply); err != nil {
		t.Fatalf("valid apply rejected: %v", err)
	}
	del := apply
	del.Kind = "DeleteNetworkPolicy"
	del.Spec.Parameters = map[string]any{"action": "delete", "namespace": "default", "name": "allow-web", "expectedUID": "uid-1"}
	if err := validateBFFClusterIntent(del); err != nil {
		t.Fatalf("valid delete rejected: %v", err)
	}
	del.Spec.Parameters["expectedUID"] = ""
	if err := validateBFFClusterIntent(del); err == nil {
		t.Fatal("delete without expected UID accepted")
	}
	apply.Spec.Parameters["policyTypes"] = []any{"Ingress", "Bogus"}
	if err := validateBFFClusterIntent(apply); err == nil {
		t.Fatal("unsupported policy type accepted")
	}
}

func TestValidateBFFRollbackNetworkPolicyIntent(t *testing.T) {
	rollback := bffIntentEnvelope{Kind: "RollbackNetworkPolicy", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "rollback", "namespace": "default", "name": "allow-web", "expectedUID": "uid-1"}}}
	if err := validateBFFClusterIntent(rollback); err != nil {
		t.Fatalf("valid rollback rejected: %v", err)
	}
	rollback.Spec.Parameters["action"] = "delete"
	if err := validateBFFClusterIntent(rollback); err == nil {
		t.Fatal("rollback with delete action accepted")
	}
}

func TestValidateBFFGatewayIntent(t *testing.T) {
	gateway := bffIntentEnvelope{Kind: "ApplyGateway", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "apply", "namespace": "default", "name": "edge", "gatewayClassName": "traefik", "listeners": []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}}}}}
	if err := validateBFFClusterIntent(gateway); err != nil {
		t.Fatal(err)
	}
	route := bffIntentEnvelope{Kind: "DeleteHTTPRoute", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "delete", "namespace": "default", "name": "web", "expectedUID": "uid-1"}}}
	if err := validateBFFClusterIntent(route); err != nil {
		t.Fatal(err)
	}
	gateway.Spec.Parameters["listeners"] = []any{}
	if err := validateBFFClusterIntent(gateway); err == nil {
		t.Fatal("empty listener set was accepted")
	}
}

func TestValidateBFFPVCExpansion(t *testing.T) {
	envelope := bffIntentEnvelope{Kind: "ExpandPersistentVolumeClaim", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "expand", "namespace": "default", "name": "data", "expectedUID": "uid-1", "requestedSize": "20Gi"}}}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Spec.Parameters["requestedSize"] = "0Gi"
	if err := validateBFFClusterIntent(envelope); err == nil {
		t.Fatal("zero expansion size was accepted")
	}
}

func TestValidateBFFVolumeSnapshot(t *testing.T) {
	envelope := bffIntentEnvelope{Kind: "CreateVolumeSnapshot", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "create", "namespace": "default", "name": "daily", "sourcePVC": "data", "snapshotClassName": "csi-snap", "expectedPVCUID": "uid-1"}}}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Kind = "RestoreVolumeSnapshot"
	envelope.Spec.Parameters = map[string]any{"action": "restore", "namespace": "default", "name": "restored", "snapshotName": "daily", "storageClassName": "hnb-topolvm", "expectedSnapshotUID": "snap-uid", "size": "20Gi"}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Kind = "ClonePersistentVolumeClaim"
	envelope.Spec.Parameters = map[string]any{"action": "clone", "namespace": "default", "name": "clone", "sourcePVC": "data", "storageClassName": "hnb-topolvm", "expectedPVCUID": "uid-1", "size": "5Gi"}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Spec.Parameters["size"] = "0Gi"
	if err := validateBFFClusterIntent(envelope); err == nil {
		t.Fatal("zero clone size was accepted")
	}
}

func TestValidateBFFStorageDelete(t *testing.T) {
	envelope := bffIntentEnvelope{Kind: "DeleteVolumeSnapshot", Spec: bffIntentSpec{TargetID: "018f6c2a-4a64-7b58-9cc3-9f70462f36c2", TargetKind: "KubernetesTarget", ExpectedVersion: 1, Parameters: map[string]any{"action": "delete", "namespace": "default", "name": "daily", "expectedUID": "snap-uid"}}}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Kind = "DeletePersistentVolumeClaim"
	envelope.Spec.Parameters = map[string]any{"action": "delete", "namespace": "default", "name": "data", "expectedUID": "pvc-uid", "mode": "retain"}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Spec.Parameters["mode"] = "shred"
	if err := validateBFFClusterIntent(envelope); err == nil {
		t.Fatal("invalid PVC retention mode was accepted")
	}
}

func TestBFFStorageClassIntentValidation(t *testing.T) {
	targetID := "018f6c2a-4a64-7b58-9cc3-9f70462f36c2"
	apply := bffIntentEnvelope{Kind: "ApplyStorageClass", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		StorageClassName: "hnb-fast", StorageProvisioner: "topolvm.io",
		StorageReclaimPolicy: "Retain", StorageVolumeBindingMode: "WaitForFirstConsumer",
		StorageAllowVolumeExpansion: true, StorageClassParameters: map[string]string{"fsType": "xfs"},
	}}
	if err := validateBFFClusterIntent(apply); err != nil {
		t.Fatalf("valid apply rejected: %v", err)
	}
	deleteIntent := bffIntentEnvelope{Kind: "DeleteStorageClass", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		StorageClassName: "hnb-fast", StorageProvisioner: "topolvm.io",
	}}
	if err := validateBFFClusterIntent(deleteIntent); err == nil {
		t.Fatal("delete with apply fields was accepted")
	}
}

func TestBFFPVCCreationIntentValidation(t *testing.T) {
	targetID := "018f6c2a-4a64-7b58-9cc3-9f70462f36c2"
	envelope := bffIntentEnvelope{Kind: "CreatePersistentVolumeClaim", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		StorageClassName: "hnb-fast", StorageClassUID: "sc-uid",
		ResourceLabels: map[string]string{"app": "db"}, ResourceAnnotations: map[string]string{"hnb.io/alias": "database"},
		Parameters: map[string]any{"namespace": "default", "name": "data", "accessMode": "ReadWriteOnce", "requestedSize": "10Gi"},
	}}
	if err := validateBFFClusterIntent(envelope); err != nil {
		t.Fatalf("valid PVC create rejected: %v", err)
	}
	envelope.Spec.Parameters["accessMode"] = "InvalidMode"
	if err := validateBFFClusterIntent(envelope); err == nil {
		t.Fatal("invalid access mode accepted")
	}
}

func TestBFFPersistentVolumeIntentValidation(t *testing.T) {
	targetID := "018f6c2a-4a64-7b58-9cc3-9f70462f36c2"
	create := bffIntentEnvelope{Kind: "CreatePersistentVolume", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		ResourceLabels: map[string]string{"app": "db"}, ResourceAnnotations: map[string]string{"hnb.io/alias": "database"},
		Parameters: map[string]any{"action": "create", "name": "pv-data", "capacity": "10Gi", "accessMode": "ReadWriteOnce", "nfsServer": "nfs.example.test", "nfsPath": "/exports/data"},
	}}
	if err := validateBFFClusterIntent(create); err != nil {
		t.Fatalf("valid PV create rejected: %v", err)
	}
	create.Spec.Parameters["nfsPath"] = "../escape"
	if err := validateBFFClusterIntent(create); err == nil {
		t.Fatal("parent traversal NFS path accepted")
	}
	deleteEnvelope := bffIntentEnvelope{Kind: "DeletePersistentVolume", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		Parameters: map[string]any{"action": "delete", "name": "pv-data", "expectedUID": "pv-uid", "dataRetentionAcknowledged": "true"},
	}}
	if err := validateBFFClusterIntent(deleteEnvelope); err != nil {
		t.Fatalf("valid PV delete rejected: %v", err)
	}
	deleteEnvelope.Spec.Parameters["dataRetentionAcknowledged"] = "false"
	if err := validateBFFClusterIntent(deleteEnvelope); err == nil {
		t.Fatal("PV delete without data retention acknowledgement accepted")
	}
}

func TestBFFClusterwidePolicyValidation(t *testing.T) {
	targetID := "018f6c2a-4a64-7b58-9cc3-9f70462f36c2"
	apply := bffIntentEnvelope{Kind: "ApplyClusterwidePolicy", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		Parameters: map[string]any{"action": "apply", "name": "allow-web", "policy": map[string]any{"endpointSelector": map[string]any{"matchLabels": map[string]any{"app": "web"}}}},
	}}
	if err := validateBFFClusterIntent(apply); err != nil {
		t.Fatalf("valid clusterwide policy rejected: %v", err)
	}
	apply.Spec.Parameters["expectedUID"] = "unexpected"
	if err := validateBFFClusterIntent(apply); err == nil {
		t.Fatal("apply with delete-only field accepted")
	}
	deleteEnvelope := bffIntentEnvelope{Kind: "DeleteClusterwidePolicy", Spec: bffIntentSpec{
		TargetID: targetID, TargetKind: "KubernetesTarget", ExpectedVersion: 3,
		Parameters: map[string]any{"action": "delete", "name": "allow-web", "expectedUID": "uid-a"},
	}}
	if err := validateBFFClusterIntent(deleteEnvelope); err != nil {
		t.Fatalf("valid clusterwide delete rejected: %v", err)
	}
}
