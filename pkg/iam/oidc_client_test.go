package iam

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Local TLS fake IdP for the 4.2 OIDC client slice. It exercises the real
// discovery -> authorization URL -> token exchange -> JWKS -> ID-token path
// over httptest.NewTLSServer; it is NOT a real IdP or production evidence.

type fakeOIDCIdP struct {
	t      *testing.T
	server *httptest.Server
	cfg    ExternalIdentityConfig
	secret string

	mu               sync.Mutex
	kid              string
	privateKey       *rsa.PrivateKey
	claims           map[string]any
	expectedVerifier string
	discoveryHits    int
	jwksHits         int
	lastTokenForm    url.Values
	lastAuthUser     string
	lastAuthPass     string
	tokenStatus      int
	tokenContentType string
	tokenType        string
	refreshReject    bool
	discoveryMutate  func(map[string]any)
}

func newFakeOIDCIdP(t *testing.T) *fakeOIDCIdP {
	t.Helper()
	cfg := validExternalConfig()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	f := &fakeOIDCIdP{
		t:                t,
		cfg:              cfg,
		secret:           "s3cret-client-value",
		kid:              "key-1",
		privateKey:       key,
		tokenContentType: "application/json",
		tokenType:        "Bearer",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/hnb/.well-known/openid-configuration", f.handleDiscovery)
	mux.HandleFunc("/realms/hnb/certs", f.handleJWKS)
	mux.HandleFunc("/realms/hnb/token", f.handleToken)
	f.server = httptest.NewTLSServer(mux)
	f.cfg.IssuerURL = f.server.URL + "/realms/hnb"
	return f
}

func (f *fakeOIDCIdP) close() { f.server.Close() }

func (f *fakeOIDCIdP) redirectURI() string { return "https://console.hnb.local/callback" }

func (f *fakeOIDCIdP) client(now time.Time) *OIDCClient {
	f.t.Helper()
	c, err := NewOIDCClient(f.cfg, OIDCClientOptions{
		HTTPClient:   f.server.Client(),
		ClientSecret: f.secret,
		RedirectURI:  f.redirectURI(),
		Clock:        func() time.Time { return now },
	})
	if err != nil {
		f.t.Fatalf("NewOIDCClient: %v", err)
	}
	return c
}

func (f *fakeOIDCIdP) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.discoveryHits++
	meta := map[string]any{
		"issuer":                 f.cfg.IssuerURL,
		"authorization_endpoint": f.server.URL + "/realms/hnb/auth",
		"token_endpoint":         f.server.URL + "/realms/hnb/token",
		"jwks_uri":               f.server.URL + "/realms/hnb/certs",
		"end_session_endpoint":   f.server.URL + "/realms/hnb/logout",
	}
	mutate := f.discoveryMutate
	f.mu.Unlock()
	if mutate != nil {
		mutate(meta)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(meta)
}

func (f *fakeOIDCIdP) handleJWKS(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.jwksHits++
	key := f.privateKey
	kid := f.kid
	f.mu.Unlock()
	pub := key.PublicKey
	doc := map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA",
			"kid": kid,
			"use": "sig",
			"alg": "RS256",
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (f *fakeOIDCIdP) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.lastTokenForm = r.PostForm
	user, pass, _ := r.BasicAuth()
	f.lastAuthUser, f.lastAuthPass = user, pass
	status := f.tokenStatus
	contentType := f.tokenContentType
	tokenType := f.tokenType
	expectedVerifier := f.expectedVerifier
	refreshReject := f.refreshReject
	f.mu.Unlock()
	if status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"fake_failure"}`))
		return
	}
	if user != f.cfg.ClientID || pass != f.secret {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		if r.PostForm.Get("code") != "good-code" ||
			r.PostForm.Get("code_verifier") != expectedVerifier ||
			r.PostForm.Get("redirect_uri") != f.redirectURI() ||
			r.PostForm.Get("client_id") != f.cfg.ClientID {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
	case "refresh_token":
		if refreshReject || r.PostForm.Get("refresh_token") == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"unsupported_grant_type"}`))
		return
	}
	f.mu.Lock()
	claims := make(map[string]any, len(f.claims))
	for k, v := range f.claims {
		claims[k] = v
	}
	kid := f.kid
	key := f.privateKey
	f.mu.Unlock()
	idToken := signOIDCToken(f.t, key, map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid}, claims)
	w.Header().Set("Content-Type", contentType)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"token_type":    tokenType,
		"access_token":  "access-value",
		"refresh_token": "refresh-value",
		"id_token":      idToken,
		"expires_in":    300,
	})
}

func signOIDCToken(t *testing.T, key *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func fakeOIDCClaims(cfg ExternalIdentityConfig, now time.Time, nonce string) map[string]any {
	claims := map[string]any{
		"iss":         cfg.IssuerURL,
		"sub":         "user-1",
		"tenant_id":   "t-acme",
		"groups":      []string{"hnb-admins"},
		"iat":         now.Unix(),
		"exp":         now.Add(5 * time.Minute).Unix(),
		"aud":         []string{cfg.ClientID, cfg.Audience},
		"azp":         cfg.ClientID,
		"token_use":   "id",
		"email":       "user-1@example.test",
		"preferred":   "user-1",
		"groups_list": []string{"hnb-admins"},
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	return claims
}

func (f *fakeOIDCIdP) setClaims(claims map[string]any) {
	f.mu.Lock()
	f.claims = claims
	f.mu.Unlock()
}

func TestOIDCClientDiscoveryAndAuthorizationURLPKCE(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)

	verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE: %v", err)
	}
	if len(verifier) != 43 || strings.ContainsAny(verifier, "+/=") {
		t.Fatalf("verifier=%q must be 43 base64url chars", verifier)
	}
	sum := sha256.Sum256([]byte(verifier))
	if challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatalf("challenge does not equal S256(verifier)")
	}
	state, nonce, err := GenerateOIDCStateNonce()
	if err != nil {
		t.Fatalf("GenerateOIDCStateNonce: %v", err)
	}
	if state == nonce || len(state) != 43 || len(nonce) != 43 {
		t.Fatalf("state/nonce shape invalid: state=%q nonce=%q", state, nonce)
	}
	authURL, err := client.AuthorizationURL(context.Background(), state, nonce, challenge)
	if err != nil {
		t.Fatalf("AuthorizationURL: %v", err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != strings.TrimPrefix(idp.server.URL, "https://") ||
		parsed.Path != "/realms/hnb/auth" {
		t.Fatalf("auth URL endpoint=%s", authURL)
	}
	q := parsed.Query()
	wantQuery := map[string]string{
		"response_type":         "code",
		"client_id":             idp.cfg.ClientID,
		"redirect_uri":          idp.redirectURI(),
		"state":                 state,
		"nonce":                 nonce,
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	}
	for k, v := range wantQuery {
		if q.Get(k) != v {
			t.Fatalf("query %s=%q, want %q", k, q.Get(k), v)
		}
	}
	if !strings.Contains(q.Get("scope"), "openid") {
		t.Fatalf("scope=%q must include openid", q.Get("scope"))
	}
	if _, err := client.Metadata(context.Background()); err != nil {
		t.Fatalf("second Metadata: %v", err)
	}
	idp.mu.Lock()
	hits := idp.discoveryHits
	idp.mu.Unlock()
	if hits != 1 {
		t.Fatalf("discovery hits=%d, want cached 1", hits)
	}
	if _, err := client.AuthorizationURL(context.Background(), "short", nonce, challenge); !errors.Is(err, ErrOIDCState) {
		t.Fatalf("short state err=%v, want ErrOIDCState", err)
	}
	if _, err := client.AuthorizationURL(context.Background(), state, nonce, "not-base64url!"); !errors.Is(err, ErrOIDCConfig) {
		t.Fatalf("bad challenge err=%v, want ErrOIDCConfig", err)
	}
}

func TestOIDCClientCompleteLoginWithFakeIdP(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)
	verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE: %v", err)
	}
	state, nonce, err := GenerateOIDCStateNonce()
	if err != nil {
		t.Fatalf("GenerateOIDCStateNonce: %v", err)
	}
	if _, err := client.AuthorizationURL(context.Background(), state, nonce, challenge); err != nil {
		t.Fatalf("AuthorizationURL: %v", err)
	}
	idp.mu.Lock()
	idp.expectedVerifier = verifier
	idp.mu.Unlock()
	idp.setClaims(fakeOIDCClaims(idp.cfg, now, nonce))

	session, err := client.CompleteLogin(context.Background(), OIDCLoginCallback{
		Code: "good-code", State: state, ExpectedState: state, Nonce: nonce, CodeVerifier: verifier,
	}, now, knownRoles())
	if err != nil {
		t.Fatalf("CompleteLogin: %v", err)
	}
	if session.State != SessionActive || session.Subject != "user-1" || session.TenantID != "t-acme" {
		t.Fatalf("session=%+v", session)
	}
	if len(session.Bindings) != 1 || session.Bindings[0].RoleID != "admin" {
		t.Fatalf("bindings=%+v", session.Bindings)
	}
	idp.mu.Lock()
	form := idp.lastTokenForm
	user, pass := idp.lastAuthUser, idp.lastAuthPass
	idp.mu.Unlock()
	if form.Get("grant_type") != "authorization_code" || form.Get("code_verifier") != verifier ||
		form.Get("redirect_uri") != idp.redirectURI() {
		t.Fatalf("token request form=%v", form)
	}
	if user != idp.cfg.ClientID || pass != idp.secret {
		t.Fatalf("token request did not authenticate the client")
	}
	if err := EnforceTenantIsolation(*session, "user-1", "t-acme"); err != nil {
		t.Fatalf("same-tenant access denied: %v", err)
	}
	if err := EnforceTenantIsolation(*session, "user-1", "t-other"); !errors.Is(err, ErrTenantIsolation) {
		t.Fatalf("cross-tenant err=%v, want ErrTenantIsolation", err)
	}
	revoked, err := EvaluateLogout(*session)
	if err != nil || revoked.State != SessionRevoked {
		t.Fatalf("logout=%+v err=%v", revoked, err)
	}
	logoutURL, err := client.LogoutURL(context.Background(), "id-token-hint", idp.redirectURI(), state)
	if err != nil {
		t.Fatalf("LogoutURL: %v", err)
	}
	parsedLogout, err := url.Parse(logoutURL)
	if err != nil || parsedLogout.Path != "/realms/hnb/logout" {
		t.Fatalf("logout URL=%s err=%v", logoutURL, err)
	}
	lq := parsedLogout.Query()
	if lq.Get("id_token_hint") != "id-token-hint" ||
		lq.Get("post_logout_redirect_uri") != idp.redirectURI() || lq.Get("state") != state {
		t.Fatalf("logout query=%v", lq)
	}
}

func TestOIDCClientRejectsInvalidIDTokens(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)
	key := idp.privateKey
	baseClaims := fakeOIDCClaims(idp.cfg, now, "nonce-1")
	sign := func(claims map[string]any) string {
		return signOIDCToken(t, key, map[string]any{"alg": "RS256", "typ": "JWT", "kid": "key-1"}, claims)
	}
	good := sign(baseClaims)
	verified, err := client.VerifyIDToken(context.Background(), good, "nonce-1", now)
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if verified.Claims.Subject != "user-1" || verified.Claims.Tenant != "t-acme" || verified.KeyID != "key-1" {
		t.Fatalf("verified=%+v", verified)
	}

	tampered := strings.Split(good, ".")
	tampered[1] = base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + idp.cfg.IssuerURL +
		`","sub":"attacker","tenant_id":"t-acme","groups":["hnb-admins"],"iat":` +
		bigIntString(now.Unix()) + `,"exp":` + bigIntString(now.Add(5*time.Minute).Unix()) +
		`,"aud":["` + idp.cfg.ClientID + `","` + idp.cfg.Audience + `"],"nonce":"nonce-1"}`))
	if _, err := client.VerifyIDToken(context.Background(), strings.Join(tampered, "."), "nonce-1", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("tampered payload err=%v, want ErrOIDCIDToken", err)
	}

	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"key-1"}`))
	nonePayload := base64.RawURLEncoding.EncodeToString([]byte(`{}`))
	if _, err := client.VerifyIDToken(context.Background(), noneHeader+"."+nonePayload+".sig", "nonce-1", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("alg none err=%v, want ErrOIDCIDToken", err)
	}
	hmacHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","kid":"key-1"}`))
	if _, err := client.VerifyIDToken(context.Background(), hmacHeader+"."+nonePayload+".sig", "nonce-1", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("alg HS256 err=%v, want ErrOIDCIDToken", err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
		nonce  string
	}{
		{"wrong nonce", func(c map[string]any) { c["nonce"] = "other" }, "nonce-1"},
		{"missing nonce", func(c map[string]any) { delete(c, "nonce") }, "nonce-1"},
		{"wrong issuer", func(c map[string]any) { c["iss"] = "https://evil.example/realms/hnb" }, "nonce-1"},
		{"wrong audience", func(c map[string]any) { c["aud"] = []string{"someone-else"} }, "nonce-1"},
		{"wrong azp", func(c map[string]any) { c["azp"] = "someone-else" }, "nonce-1"},
		{"expired", func(c map[string]any) { c["exp"] = now.Add(-time.Second).Unix() }, "nonce-1"},
		{"not yet valid", func(c map[string]any) { c["nbf"] = now.Add(time.Minute).Unix() }, "nonce-1"},
		{"future iat", func(c map[string]any) { c["iat"] = now.Add(10 * time.Minute).Unix() }, "nonce-1"},
		{"missing exp", func(c map[string]any) { delete(c, "exp") }, "nonce-1"},
		{"missing subject", func(c map[string]any) { delete(c, "sub") }, "nonce-1"},
		{"missing tenant", func(c map[string]any) { delete(c, "tenant_id") }, "nonce-1"},
		{"groups wrong type", func(c map[string]any) { c["groups"] = "hnb-admins" }, "nonce-1"},
	}
	for _, tc := range cases {
		claims := fakeOIDCClaims(idp.cfg, now, "nonce-1")
		tc.mutate(claims)
		token := sign(claims)
		if _, err := client.VerifyIDToken(context.Background(), token, tc.nonce, now); !errors.Is(err, ErrOIDCIDToken) {
			t.Fatalf("%s: err=%v, want ErrOIDCIDToken", tc.name, err)
		}
	}
	if _, err := client.VerifyIDToken(context.Background(), "not-a-jwt", "nonce-1", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("malformed token err=%v, want ErrOIDCIDToken", err)
	}
	noKid := signOIDCToken(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, baseClaims)
	if _, err := client.VerifyIDToken(context.Background(), noKid, "nonce-1", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("missing kid err=%v, want ErrOIDCIDToken", err)
	}
}

func bigIntString(v int64) string {
	return big.NewInt(v).String()
}

func TestOIDCClientRejectsInvalidDiscoveryAndState(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)
	verifier, _, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE: %v", err)
	}
	state, nonce, err := GenerateOIDCStateNonce()
	if err != nil {
		t.Fatalf("GenerateOIDCStateNonce: %v", err)
	}
	if _, err := client.Metadata(context.Background()); err != nil {
		t.Fatalf("warm metadata: %v", err)
	}
	// State mismatch is rejected before any token request is sent.
	idp.mu.Lock()
	idp.expectedVerifier = verifier
	idp.claims = fakeOIDCClaims(idp.cfg, now, nonce)
	idp.mu.Unlock()
	if _, err := client.CompleteLogin(context.Background(), OIDCLoginCallback{
		Code: "good-code", State: "wrong-state", ExpectedState: state, Nonce: nonce, CodeVerifier: verifier,
	}, now, knownRoles()); !errors.Is(err, ErrOIDCState) {
		t.Fatalf("state mismatch err=%v, want ErrOIDCState", err)
	}
	idp.mu.Lock()
	forms := len(idp.lastTokenForm)
	idp.mu.Unlock()
	if forms != 0 {
		t.Fatal("state mismatch must not reach the token endpoint")
	}
	// Bad code fails at the token endpoint and surfaces as IdP unavailable.
	if _, err := client.CompleteLogin(context.Background(), OIDCLoginCallback{
		Code: "bad-code", State: state, ExpectedState: state, Nonce: nonce, CodeVerifier: verifier,
	}, now, knownRoles()); !errors.Is(err, ErrIdPUnavailable) && !errors.Is(err, ErrOIDCExchange) {
		t.Fatalf("bad code err=%v, want ErrIdPUnavailable/ErrOIDCExchange", err)
	}
	// Wrong nonce fails verification.
	if _, err := client.ExchangeCode(context.Background(), "good-code", verifier, "other-nonce", now); !errors.Is(err, ErrOIDCIDToken) {
		t.Fatalf("wrong nonce err=%v, want ErrOIDCIDToken", err)
	}
	// Non-JSON discovery, issuer mismatch and http endpoints fail closed.
	badMeta := newFakeOIDCIdP(t)
	defer badMeta.close()
	badMeta.discoveryMutate = func(meta map[string]any) { meta["issuer"] = "https://someone.else/realms/hnb" }
	if _, err := badMeta.client(now).Metadata(context.Background()); !errors.Is(err, ErrOIDCDiscovery) {
		t.Fatalf("issuer mismatch err=%v, want ErrOIDCDiscovery", err)
	}
	httpMeta := newFakeOIDCIdP(t)
	defer httpMeta.close()
	httpMeta.discoveryMutate = func(meta map[string]any) {
		meta["token_endpoint"] = strings.Replace(meta["token_endpoint"].(string), "https://", "http://", 1)
	}
	if _, err := httpMeta.client(now).Metadata(context.Background()); !errors.Is(err, ErrOIDCDiscovery) {
		t.Fatalf("http token endpoint err=%v, want ErrOIDCDiscovery", err)
	}
	idp.mu.Lock()
	idp.tokenContentType = "text/plain"
	idp.mu.Unlock()
	if _, err := client.ExchangeCode(context.Background(), "good-code", verifier, nonce, now); !errors.Is(err, ErrOIDCExchange) {
		t.Fatalf("non-JSON token response err=%v, want ErrOIDCExchange", err)
	}
}

func TestOIDCClientJWKSRotationAndUnknownKid(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)
	claims := fakeOIDCClaims(idp.cfg, now, "nonce-1")
	token1 := signOIDCToken(t, idp.privateKey, map[string]any{"alg": "RS256", "kid": "key-1"}, claims)
	if _, err := client.VerifyIDToken(context.Background(), token1, "nonce-1", now); err != nil {
		t.Fatalf("token with key-1 rejected: %v", err)
	}
	rotated, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rotated key: %v", err)
	}
	idp.mu.Lock()
	idp.kid = "key-2"
	idp.privateKey = rotated
	idp.mu.Unlock()
	token2 := signOIDCToken(t, rotated, map[string]any{"alg": "RS256", "kid": "key-2"}, claims)
	verified, err := client.VerifyIDToken(context.Background(), token2, "nonce-1", now)
	if err != nil {
		t.Fatalf("rotated key token rejected: %v", err)
	}
	if verified.KeyID != "key-2" {
		t.Fatalf("keyID=%q, want key-2", verified.KeyID)
	}
	unknown := signOIDCToken(t, rotated, map[string]any{"alg": "RS256", "kid": "key-unknown"}, claims)
	if _, err := client.VerifyIDToken(context.Background(), unknown, "nonce-1", now); !errors.Is(err, ErrOIDCJWKS) {
		t.Fatalf("unknown kid err=%v, want ErrOIDCJWKS", err)
	}
}

func TestOIDCClientRejectsWeakRSAKey(t *testing.T) {
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Skipf("1024-bit key generation unavailable: %v", err)
	}
	n := base64.RawURLEncoding.EncodeToString(weak.PublicKey.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(weak.PublicKey.E)).Bytes())
	if _, err := parseOIDCRSAJWK(n, e); err == nil {
		t.Fatal("1024-bit RSA JWK must be rejected")
	}
	good, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate 2048-bit key: %v", err)
	}
	if _, err := parseOIDCRSAJWK(base64.RawURLEncoding.EncodeToString(good.PublicKey.N.Bytes()),
		base64.RawURLEncoding.EncodeToString(big.NewInt(int64(good.PublicKey.E)).Bytes())); err != nil {
		t.Fatalf("2048-bit RSA JWK rejected: %v", err)
	}
}

func TestOIDCClientRefreshAndTenantIsolation(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	idp := newFakeOIDCIdP(t)
	defer idp.close()
	client := idp.client(now)
	verifier, _, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE: %v", err)
	}
	state, nonce, err := GenerateOIDCStateNonce()
	if err != nil {
		t.Fatalf("GenerateOIDCStateNonce: %v", err)
	}
	idp.mu.Lock()
	idp.expectedVerifier = verifier
	idp.claims = fakeOIDCClaims(idp.cfg, now, nonce)
	idp.mu.Unlock()
	session, err := client.CompleteLogin(context.Background(), OIDCLoginCallback{
		Code: "good-code", State: state, ExpectedState: state, Nonce: nonce, CodeVerifier: verifier,
	}, now, knownRoles())
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	refreshNow := now.Add(2 * time.Minute)
	freshClaims := fakeOIDCClaims(idp.cfg, refreshNow, "")
	idp.setClaims(freshClaims)
	refreshed, err := client.CompleteRefresh(context.Background(), *session, "refresh-value", refreshNow, knownRoles())
	if err != nil {
		t.Fatalf("CompleteRefresh: %v", err)
	}
	if refreshed.State != SessionActive || refreshed.Subject != session.Subject ||
		refreshed.TenantID != session.TenantID || !refreshed.ExpiresAt.After(session.ExpiresAt) {
		t.Fatalf("refreshed=%+v original=%+v", refreshed, session)
	}
	idp.mu.Lock()
	form := idp.lastTokenForm
	idp.mu.Unlock()
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "refresh-value" {
		t.Fatalf("refresh token form=%v", form)
	}
	crossClaims := fakeOIDCClaims(idp.cfg, refreshNow, "")
	crossClaims["tenant_id"] = "t-other"
	idp.setClaims(crossClaims)
	if _, err := client.CompleteRefresh(context.Background(), *session, "refresh-value", refreshNow, knownRoles()); !errors.Is(err, ErrTenantDrift) {
		t.Fatalf("cross-tenant refresh err=%v, want ErrTenantDrift", err)
	}
	idp.mu.Lock()
	idp.refreshReject = true
	idp.mu.Unlock()
	if _, err := client.CompleteRefresh(context.Background(), *session, "refresh-value", refreshNow, knownRoles()); !errors.Is(err, ErrIdPUnavailable) {
		t.Fatalf("rejected refresh err=%v, want ErrIdPUnavailable", err)
	}
}

func TestOIDCClientOptionsFailClosed(t *testing.T) {
	cfg := validExternalConfig()
	base := OIDCClientOptions{RedirectURI: "https://console.hnb.local/callback"}
	if _, err := NewOIDCClient(cfg, base); err != nil {
		t.Fatalf("valid options rejected: %v", err)
	}
	nonOIDC := cfg
	nonOIDC.Kind = ProviderLDAP
	if _, err := NewOIDCClient(nonOIDC, base); !errors.Is(err, ErrOIDCConfig) {
		t.Fatalf("non-oidc kind err=%v, want ErrOIDCConfig", err)
	}
	for _, redirect := range []string{"", "http://console.hnb.local/callback", "https://user@console.hnb.local/callback", "https://console.hnb.local/callback#frag"} {
		opts := base
		opts.RedirectURI = redirect
		if _, err := NewOIDCClient(cfg, opts); !errors.Is(err, ErrOIDCConfig) {
			t.Fatalf("redirect %q err=%v, want ErrOIDCConfig", redirect, err)
		}
	}
	for _, scope := range []string{"profile email", "openid;evil"} {
		opts := base
		opts.Scope = scope
		if _, err := NewOIDCClient(cfg, opts); !errors.Is(err, ErrOIDCConfig) {
			t.Fatalf("scope %q err=%v, want ErrOIDCConfig", scope, err)
		}
	}
	// A redirecting discovery endpoint is rejected, not followed.
	redirecting := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.invalid/meta", http.StatusFound)
	}))
	defer redirecting.Close()
	cfgRedirect := cfg
	cfgRedirect.IssuerURL = redirecting.URL + "/realms/hnb"
	client, err := NewOIDCClient(cfgRedirect, OIDCClientOptions{
		HTTPClient: redirecting.Client(), RedirectURI: "https://console.hnb.local/callback",
	})
	if err != nil {
		t.Fatalf("NewOIDCClient redirect fixture: %v", err)
	}
	if _, err := client.Metadata(context.Background()); !errors.Is(err, ErrOIDCDiscovery) {
		t.Fatalf("redirecting discovery err=%v, want ErrOIDCDiscovery", err)
	}
}
