package iam

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OIDC relying-party client (HARD-004 / task 4.2 client slice), standard
// library only. It implements discovery, cached JWKS lookup, RS256 ID-token
// verification, PKCE (S256), state/nonce generation, authorization-code and
// refresh-token exchange, and end-session URL construction. Every path is
// fail-closed: https endpoints only, no redirects, no "none"/HMAC algorithms,
// strict issuer/audience/nonce/exp/iat checks and bounded response bodies.
//
// This is NOT a live IdP certification or production rollout: tests run it
// against a local TLS fake IdP (httptest). No real IdP was contacted, no
// keyless flow is supported, and the client is not wired into an HTTP handler.

const (
	// OIDCDefaultHTTPTimeout bounds every outbound discovery/JWKS/token call.
	OIDCDefaultHTTPTimeout = 10 * time.Second

	// OIDCJWKSCacheTTL is how long a fetched JWKS is reused before a refresh.
	OIDCJWKSCacheTTL = 5 * time.Minute

	// OIDCMaxResponseBytes caps discovery, JWKS and token response bodies.
	OIDCMaxResponseBytes int64 = 1 << 20

	// OIDCMinRSAModulusBits rejects weak RSA signing keys.
	OIDCMinRSAModulusBits = 2048

	oidcPKCEVerifierBytes  = 32
	oidcStateNonceBytes    = 32
	oidcDefaultScope       = "openid profile email"
	oidcClockSkewAllowance = time.Minute
)

// Sentinel errors make every fail-closed OIDC decision testable.
var (
	ErrOIDCDiscovery = errors.New("oidc: discovery metadata invalid or unavailable")
	ErrOIDCEndpoint  = errors.New("oidc: endpoint rejected")
	ErrOIDCConfig    = errors.New("oidc: client configuration invalid")
	ErrOIDCExchange  = errors.New("oidc: token endpoint exchange failed")
	ErrOIDCToken     = errors.New("oidc: token response invalid")
	ErrOIDCJWKS      = errors.New("oidc: JWKS unavailable or invalid")
	ErrOIDCIDToken   = errors.New("oidc: ID token rejected")
	ErrOIDCState     = errors.New("oidc: state or nonce mismatch")
)

// OIDCProviderMetadata is the bounded subset of OIDC discovery used here.
type OIDCProviderMetadata struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	EndSessionEndpoint    string `json:"end_session_endpoint,omitempty"`
}

// OIDCVerifiedToken is a signature- and claim-verified ID token mapped through
// the configured ClaimSet. It is still not a platform session: EvaluateLogin
// or EvaluateRefresh must accept it before a session exists.
type OIDCVerifiedToken struct {
	Claims    IdPClaims
	Audience  []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Nonce     string
	KeyID     string
}

// OIDCClientOptions supplies runtime-only inputs. ClientSecret is the resolved
// secret value (never logged or included in errors); it is optional for PKCE
// public clients.
type OIDCClientOptions struct {
	HTTPClient   *http.Client
	ClientSecret string
	RedirectURI  string
	Scope        string
	Clock        func() time.Time
}

// OIDCClient is a single-provider relying-party client. It is safe for
// concurrent use; discovery and JWKS are cached under a mutex.
type OIDCClient struct {
	cfg         ExternalIdentityConfig
	http        *http.Client
	secret      string
	redirectURI string
	scope       string
	now         func() time.Time

	mu            sync.Mutex
	metadata      *OIDCProviderMetadata
	jwksKeys      map[string]*rsa.PublicKey
	jwksFetchedAt time.Time
}

// OIDCLoginCallback carries the authorization-code callback values. Expected
// state and nonce must come from the server-side pending-login record, never
// from the callback itself.
type OIDCLoginCallback struct {
	Code          string
	State         string
	ExpectedState string
	Nonce         string
	CodeVerifier  string
}

// NewOIDCClient validates the 4.1 provider contract and runtime options
// fail-closed. RedirectURI must be an absolute https URL and scope must include
// "openid".
func NewOIDCClient(cfg ExternalIdentityConfig, opts OIDCClientOptions) (*OIDCClient, error) {
	if cfg.Kind != ProviderOIDC {
		return nil, fmt.Errorf("%w: provider kind must be oidc", ErrOIDCConfig)
	}
	if err := cfg.Validate(nil); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCConfig, err)
	}
	if !validOIDCRedirectURI(opts.RedirectURI) {
		return nil, fmt.Errorf("%w: redirect URI must be an absolute https URL", ErrOIDCConfig)
	}
	scope := strings.TrimSpace(opts.Scope)
	if scope == "" {
		scope = oidcDefaultScope
	}
	if !containsOIDCScope(scope, "openid") {
		return nil, fmt.Errorf("%w: scope must include openid", ErrOIDCConfig)
	}
	for _, token := range strings.Fields(scope) {
		if strings.ContainsAny(token, " \t\r\n&?#") {
			return nil, fmt.Errorf("%w: scope contains an invalid token", ErrOIDCConfig)
		}
	}
	base := opts.HTTPClient
	if base == nil {
		base = &http.Client{Timeout: OIDCDefaultHTTPTimeout}
	}
	client := *base
	if client.Timeout <= 0 {
		client.Timeout = OIDCDefaultHTTPTimeout
	}
	// Fail closed on redirects: a redirect could redirect a token request (and
	// client credentials) to another host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	return &OIDCClient{
		cfg:         cfg,
		http:        &client,
		secret:      opts.ClientSecret,
		redirectURI: opts.RedirectURI,
		scope:       scope,
		now:         clock,
	}, nil
}

func validOIDCRedirectURI(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return true
}

func containsOIDCScope(scope, want string) bool {
	for _, token := range strings.Fields(scope) {
		if token == want {
			return true
		}
	}
	return false
}

// GeneratePKCE returns a 256-bit base64url verifier (43 chars) and its S256
// challenge.
func GeneratePKCE() (verifier, challenge string, err error) {
	raw := make([]byte, oidcPKCEVerifierBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("oidc: generate PKCE verifier: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// GenerateOIDCStateNonce returns independent random state and nonce values.
func GenerateOIDCStateNonce() (state, nonce string, err error) {
	stateRaw := make([]byte, oidcStateNonceBytes)
	if _, err := rand.Read(stateRaw); err != nil {
		return "", "", fmt.Errorf("oidc: generate state: %w", err)
	}
	nonceRaw := make([]byte, oidcStateNonceBytes)
	if _, err := rand.Read(nonceRaw); err != nil {
		return "", "", fmt.Errorf("oidc: generate nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(stateRaw),
		base64.RawURLEncoding.EncodeToString(nonceRaw), nil
}

// Metadata fetches and validates (and caches) the provider discovery document.
// The discovered issuer must equal the configured issuer exactly and all
// required endpoints must be https URLs without userinfo or fragments.
func (c *OIDCClient) Metadata(ctx context.Context) (*OIDCProviderMetadata, error) {
	c.mu.Lock()
	cached := c.metadata
	c.mu.Unlock()
	if cached != nil {
		copyMeta := *cached
		return &copyMeta, nil
	}
	endpoint := strings.TrimRight(c.cfg.IssuerURL, "/") + "/.well-known/openid-configuration"
	data, err := c.doJSONRequest(ctx, http.MethodGet, endpoint, nil, "", "")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCDiscovery, err)
	}
	var meta OIDCProviderMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("%w: decode metadata: %v", ErrOIDCDiscovery, err)
	}
	if meta.Issuer != c.cfg.IssuerURL {
		return nil, fmt.Errorf("%w: issuer mismatch", ErrOIDCDiscovery)
	}
	for _, raw := range []string{meta.AuthorizationEndpoint, meta.TokenEndpoint, meta.JWKSURI} {
		if !validOIDCEndpoint(raw) {
			return nil, fmt.Errorf("%w: required endpoint must be an absolute https URL", ErrOIDCDiscovery)
		}
	}
	if meta.EndSessionEndpoint != "" && !validOIDCEndpoint(meta.EndSessionEndpoint) {
		return nil, fmt.Errorf("%w: end-session endpoint must be an absolute https URL", ErrOIDCDiscovery)
	}
	c.mu.Lock()
	c.metadata = &meta
	c.mu.Unlock()
	copyMeta := meta
	return &copyMeta, nil
}

func validOIDCEndpoint(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return true
}

// AuthorizationURL builds the authorization-code + PKCE (S256) redirect URL.
// State, nonce and challenge are validated for shape; the caller stores the
// state/nonce/verifier server-side and checks them on callback.
func (c *OIDCClient) AuthorizationURL(ctx context.Context, state, nonce, codeChallenge string) (string, error) {
	if !validOIDCOPValue(state, 16, 256) || !validOIDCOPValue(nonce, 16, 256) {
		return "", fmt.Errorf("%w: state and nonce must be 16..256 base64url characters", ErrOIDCState)
	}
	if !validOIDCOPValue(codeChallenge, 43, 128) {
		return "", fmt.Errorf("%w: code_challenge must be a base64url S256 challenge", ErrOIDCConfig)
	}
	meta, err := c.Metadata(ctx)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("response_type", "code")
	query.Set("client_id", c.cfg.ClientID)
	query.Set("redirect_uri", c.redirectURI)
	query.Set("scope", c.scope)
	query.Set("state", state)
	query.Set("nonce", nonce)
	query.Set("code_challenge", codeChallenge)
	query.Set("code_challenge_method", "S256")
	u, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: authorization endpoint", ErrOIDCEndpoint)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func validOIDCOPValue(value string, min, max int) bool {
	if len(value) < min || len(value) > max {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == '~':
		default:
			return false
		}
	}
	return true
}

// ExchangeCode redeems an authorization code at the token endpoint with PKCE
// verification, validates the token response and verifies the returned ID token
// (including the expected nonce).
func (c *OIDCClient) ExchangeCode(ctx context.Context, code, codeVerifier, expectedNonce string, now time.Time) (*OIDCVerifiedToken, error) {
	if strings.TrimSpace(code) == "" || len(code) > 4096 || strings.ContainsAny(code, " \t\r\n") {
		return nil, fmt.Errorf("%w: authorization code is invalid", ErrOIDCExchange)
	}
	if !validOIDCOPValue(codeVerifier, 43, 128) {
		return nil, fmt.Errorf("%w: PKCE verifier is invalid", ErrOIDCExchange)
	}
	if strings.TrimSpace(expectedNonce) == "" {
		return nil, fmt.Errorf("%w: expected nonce is required", ErrOIDCState)
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.redirectURI)
	form.Set("client_id", c.cfg.ClientID)
	form.Set("code_verifier", codeVerifier)
	token, err := c.tokenRequest(ctx, form)
	if err != nil {
		return nil, err
	}
	return c.VerifyIDToken(ctx, token.IDToken, expectedNonce, now)
}

// RefreshToken redeems a refresh token for a fresh ID token and verifies it.
// The OIDC nonce is not required on refresh; EvaluateRefresh still enforces the
// immutable subject/tenant/issuer binding.
func (c *OIDCClient) RefreshToken(ctx context.Context, refreshToken string, now time.Time) (*OIDCVerifiedToken, error) {
	if strings.TrimSpace(refreshToken) == "" || strings.ContainsAny(refreshToken, " \t\r\n") {
		return nil, fmt.Errorf("%w: refresh token is invalid", ErrOIDCExchange)
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", c.cfg.ClientID)
	token, err := c.tokenRequest(ctx, form)
	if err != nil {
		return nil, err
	}
	return c.VerifyIDToken(ctx, token.IDToken, "", now)
}

type oidcTokenResponse struct {
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (c *OIDCClient) tokenRequest(ctx context.Context, form url.Values) (*oidcTokenResponse, error) {
	meta, err := c.Metadata(ctx)
	if err != nil {
		return nil, err
	}
	data, err := c.doJSONRequest(ctx, http.MethodPost, meta.TokenEndpoint, form, c.cfg.ClientID, c.secret)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCExchange, err)
	}
	var token oidcTokenResponse
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, fmt.Errorf("%w: decode token response: %v", ErrOIDCToken, err)
	}
	if !strings.EqualFold(token.TokenType, "Bearer") {
		return nil, fmt.Errorf("%w: token_type must be Bearer", ErrOIDCToken)
	}
	if strings.TrimSpace(token.IDToken) == "" {
		return nil, fmt.Errorf("%w: id_token is required", ErrOIDCToken)
	}
	return &token, nil
}

// doJSONRequest performs one bounded, redirect-free HTTPS request and returns
// the JSON body. Request bodies (which may contain codes or refresh tokens) are
// never included in error text.
func (c *OIDCClient) doJSONRequest(ctx context.Context, method, endpoint string, form url.Values, basicUser, basicPass string) ([]byte, error) {
	if !validOIDCEndpoint(endpoint) {
		return nil, fmt.Errorf("%w: %q is not an https endpoint", ErrOIDCEndpoint, endpoint)
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if basicPass != "" {
		req.SetBasicAuth(basicUser, basicPass)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, fmt.Errorf("unexpected content type")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, OIDCMaxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %v", err)
	}
	if int64(len(data)) > OIDCMaxResponseBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", OIDCMaxResponseBytes)
	}
	return data, nil
}

// VerifyIDToken verifies an RS256 ID token against the cached JWKS and all
// bound claims (iss, aud/azp, exp, nbf, iat, nonce when expected, and the
// configured subject/tenant/groups claim names). The algorithm allowlist is
// exactly RS256; "none" and HMAC algorithms are rejected before key lookup.
func (c *OIDCClient) VerifyIDToken(ctx context.Context, rawIDToken, expectedNonce string, now time.Time) (*OIDCVerifiedToken, error) {
	parts := strings.Split(rawIDToken, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, fmt.Errorf("%w: malformed compact JWT", ErrOIDCIDToken)
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("%w: malformed header encoding", ErrOIDCIDToken)
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, fmt.Errorf("%w: malformed header JSON", ErrOIDCIDToken)
	}
	if header.Alg != "RS256" {
		return nil, fmt.Errorf("%w: alg %q is not allowed", ErrOIDCIDToken, header.Alg)
	}
	if strings.TrimSpace(header.Kid) == "" {
		return nil, fmt.Errorf("%w: kid is required", ErrOIDCIDToken)
	}
	if header.Typ != "" && !strings.EqualFold(header.Typ, "JWT") {
		return nil, fmt.Errorf("%w: unsupported typ", ErrOIDCIDToken)
	}
	key, err := c.verificationKey(ctx, header.Kid, now)
	if err != nil {
		return nil, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) == 0 {
		return nil, fmt.Errorf("%w: malformed signature encoding", ErrOIDCIDToken)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return nil, fmt.Errorf("%w: signature verification failed", ErrOIDCIDToken)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("%w: malformed payload encoding", ErrOIDCIDToken)
	}
	verified, err := c.parseAndValidateClaims(payload, header.Kid, expectedNonce, now)
	if err != nil {
		return nil, err
	}
	return verified, nil
}

func (c *OIDCClient) verificationKey(ctx context.Context, kid string, now time.Time) (*rsa.PublicKey, error) {
	c.mu.Lock()
	if c.jwksKeys != nil && !c.jwksFetchedAt.IsZero() && now.Sub(c.jwksFetchedAt) < OIDCJWKSCacheTTL {
		if key := c.jwksKeys[kid]; key != nil {
			c.mu.Unlock()
			return key, nil
		}
	}
	c.mu.Unlock()
	if err := c.refreshJWKS(ctx, now); err != nil {
		return nil, err
	}
	c.mu.Lock()
	key := c.jwksKeys[kid]
	c.mu.Unlock()
	if key == nil {
		return nil, fmt.Errorf("%w: unknown kid %q", ErrOIDCJWKS, kid)
	}
	return key, nil
}

func (c *OIDCClient) refreshJWKS(ctx context.Context, now time.Time) error {
	meta, err := c.Metadata(ctx)
	if err != nil {
		return err
	}
	data, err := c.doJSONRequest(ctx, http.MethodGet, meta.JWKSURI, nil, "", "")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrOIDCJWKS, err)
	}
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%w: decode JWKS: %v", ErrOIDCJWKS, err)
	}
	keys := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, jwk := range doc.Keys {
		if jwk.Kty != "RSA" {
			continue
		}
		if jwk.Use != "" && jwk.Use != "sig" {
			continue
		}
		if jwk.Alg != "" && jwk.Alg != "RS256" {
			continue
		}
		if jwk.Kid == "" {
			continue
		}
		if _, dup := keys[jwk.Kid]; dup {
			return fmt.Errorf("%w: duplicate kid %q", ErrOIDCJWKS, jwk.Kid)
		}
		key, err := parseOIDCRSAJWK(jwk.N, jwk.E)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrOIDCJWKS, err)
		}
		keys[jwk.Kid] = key
	}
	if len(keys) == 0 {
		return fmt.Errorf("%w: no usable RS256 signing key", ErrOIDCJWKS)
	}
	c.mu.Lock()
	c.jwksKeys = keys
	c.jwksFetchedAt = now
	c.mu.Unlock()
	return nil
}

func parseOIDCRSAJWK(nRaw, eRaw string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nRaw)
	if err != nil || len(nBytes) == 0 {
		return nil, errors.New("invalid RSA modulus encoding")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eRaw)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, errors.New("invalid RSA exponent encoding")
	}
	n := new(big.Int).SetBytes(nBytes)
	if n.BitLen() < OIDCMinRSAModulusBits {
		return nil, fmt.Errorf("RSA modulus is %d bits, need at least %d", n.BitLen(), OIDCMinRSAModulusBits)
	}
	e := 0
	for _, b := range eBytes {
		e = (e << 8) | int(b)
	}
	if e < 3 || e%2 == 0 || e > 1<<31-1 {
		return nil, errors.New("invalid RSA exponent")
	}
	return &rsa.PublicKey{N: n, E: e}, nil
}

func (c *OIDCClient) parseAndValidateClaims(payload []byte, kid, expectedNonce string, now time.Time) (*OIDCVerifiedToken, error) {
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: malformed payload JSON", ErrOIDCIDToken)
	}
	issuer, _ := raw["iss"].(string)
	if issuer != c.cfg.IssuerURL {
		return nil, fmt.Errorf("%w: issuer mismatch", ErrOIDCIDToken)
	}
	audience, err := parseOIDCAudience(raw["aud"])
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	}
	if !containsString(audience, c.cfg.ClientID) {
		return nil, fmt.Errorf("%w: audience does not contain client_id", ErrOIDCIDToken)
	}
	if c.cfg.Audience != "" && c.cfg.Audience != c.cfg.ClientID && !containsString(audience, c.cfg.Audience) {
		return nil, fmt.Errorf("%w: audience does not contain configured audience", ErrOIDCIDToken)
	}
	if azp, ok := raw["azp"]; ok {
		azpStr, ok := azp.(string)
		if !ok || azpStr != c.cfg.ClientID {
			return nil, fmt.Errorf("%w: azp mismatch", ErrOIDCIDToken)
		}
	}
	expUnix, err := oidcNumericDate(raw, "exp", true)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	}
	expiresAt := time.Unix(expUnix, 0).UTC()
	if !now.Before(expiresAt) {
		return nil, fmt.Errorf("%w: token expired", ErrOIDCIDToken)
	}
	var issuedAt time.Time
	if nbfUnix, err := oidcNumericDate(raw, "nbf", false); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	} else if nbfUnix != 0 && now.Before(time.Unix(nbfUnix, 0)) {
		return nil, fmt.Errorf("%w: token not yet valid", ErrOIDCIDToken)
	}
	if iatUnix, err := oidcNumericDate(raw, "iat", false); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	} else if iatUnix != 0 {
		issuedAt = time.Unix(iatUnix, 0).UTC()
		if issuedAt.After(now.Add(oidcClockSkewAllowance)) {
			return nil, fmt.Errorf("%w: iat is in the future", ErrOIDCIDToken)
		}
	} else {
		issuedAt = now.UTC()
	}
	nonce, _ := raw["nonce"].(string)
	if expectedNonce != "" {
		if nonce == "" || subtle.ConstantTimeCompare([]byte(nonce), []byte(expectedNonce)) != 1 {
			return nil, fmt.Errorf("%w: nonce mismatch", ErrOIDCIDToken)
		}
	}
	subject, err := oidcStringClaim(raw, c.cfg.Claims.SubjectClaim)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	}
	tenant, err := oidcStringClaim(raw, c.cfg.Claims.TenantClaim)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	}
	groups, err := oidcGroupsClaim(raw, c.cfg.Claims.GroupsClaim)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCIDToken, err)
	}
	if strings.TrimSpace(subject) == "" || strings.TrimSpace(tenant) == "" {
		return nil, fmt.Errorf("%w: subject or tenant claim is empty", ErrOIDCIDToken)
	}
	return &OIDCVerifiedToken{
		Claims: IdPClaims{
			Subject:    subject,
			Tenant:     tenant,
			Groups:     groups,
			Issuer:     issuer,
			ObservedAt: issuedAt,
		},
		Audience:  audience,
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
		Nonce:     nonce,
		KeyID:     kid,
	}, nil
}

func parseOIDCAudience(raw any) ([]string, error) {
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, errors.New("aud is empty")
		}
		return []string{v}, nil
	case []any:
		if len(v) == 0 {
			return nil, errors.New("aud is empty")
		}
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, errors.New("aud contains a non-string entry")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, errors.New("aud is missing or invalid")
	}
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func oidcNumericDate(raw map[string]any, key string, required bool) (int64, error) {
	value, ok := raw[key]
	if !ok || value == nil {
		if required {
			return 0, fmt.Errorf("%s claim is required", key)
		}
		return 0, nil
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s claim must be numeric", key)
	}
	parsed, err := number.Int64()
	if err != nil {
		return 0, fmt.Errorf("%s claim must be an integer", key)
	}
	if parsed < 0 {
		return 0, fmt.Errorf("%s claim must not be negative", key)
	}
	return parsed, nil
}

func oidcStringClaim(raw map[string]any, name string) (string, error) {
	value, ok := raw[name]
	if !ok {
		return "", fmt.Errorf("claim %q is missing", name)
	}
	str, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("claim %q must be a string", name)
	}
	return str, nil
}

func oidcGroupsClaim(raw map[string]any, name string) ([]string, error) {
	value, ok := raw[name]
	if !ok {
		return nil, fmt.Errorf("claim %q is missing", name)
	}
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("claim %q must be an array of strings", name)
	}
	groups := make([]string, 0, len(items))
	for _, item := range items {
		str, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("claim %q contains a non-string entry", name)
		}
		groups = append(groups, str)
	}
	return groups, nil
}

// CompleteLogin checks the callback state against the server-side expected
// state, redeems the code, verifies the ID token nonce and delegates to
// EvaluateLogin. Token-exchange failures surface as ErrIdPUnavailable.
func (c *OIDCClient) CompleteLogin(ctx context.Context, cb OIDCLoginCallback, now time.Time, knownRoles map[string]bool) (*ExternalSession, error) {
	if cb.ExpectedState == "" || cb.State == "" ||
		subtle.ConstantTimeCompare([]byte(cb.State), []byte(cb.ExpectedState)) != 1 {
		return nil, ErrOIDCState
	}
	if strings.TrimSpace(cb.Nonce) == "" {
		return nil, fmt.Errorf("%w: expected nonce is required", ErrOIDCState)
	}
	verified, err := c.ExchangeCode(ctx, cb.Code, cb.CodeVerifier, cb.Nonce, now)
	if err != nil {
		if errors.Is(err, ErrOIDCExchange) {
			return nil, fmt.Errorf("%w: %v", ErrIdPUnavailable, err)
		}
		return nil, err
	}
	return EvaluateLogin(c.cfg, verified.Claims, true, true, now, knownRoles)
}

// CompleteRefresh obtains a fresh ID token from a refresh token and applies
// EvaluateRefresh + CompleteRefresh so the session binding stays immutable.
func (c *OIDCClient) CompleteRefresh(ctx context.Context, original ExternalSession, refreshToken string, now time.Time, knownRoles map[string]bool) (*ExternalSession, error) {
	verified, err := c.RefreshToken(ctx, refreshToken, now)
	if err != nil {
		if errors.Is(err, ErrOIDCExchange) {
			return nil, fmt.Errorf("%w: %v", ErrIdPUnavailable, err)
		}
		return nil, err
	}
	refreshed, err := EvaluateRefresh(c.cfg, original, verified.Claims, now, knownRoles)
	if err != nil {
		return nil, err
	}
	return CompleteRefresh(original, *refreshed)
}

// LogoutURL builds the RP-initiated end-session URL. The session itself must
// still be revoked locally through EvaluateLogout.
func (c *OIDCClient) LogoutURL(ctx context.Context, idTokenHint, postLogoutRedirectURI, state string) (string, error) {
	meta, err := c.Metadata(ctx)
	if err != nil {
		return "", err
	}
	if meta.EndSessionEndpoint == "" {
		return "", fmt.Errorf("%w: provider has no end_session_endpoint", ErrOIDCEndpoint)
	}
	if postLogoutRedirectURI != "" && !validOIDCRedirectURI(postLogoutRedirectURI) {
		return "", fmt.Errorf("%w: post-logout redirect URI must be an absolute https URL", ErrOIDCConfig)
	}
	u, err := url.Parse(meta.EndSessionEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: end-session endpoint", ErrOIDCEndpoint)
	}
	query := url.Values{}
	if idTokenHint != "" {
		query.Set("id_token_hint", idTokenHint)
	}
	if postLogoutRedirectURI != "" {
		query.Set("post_logout_redirect_uri", postLogoutRedirectURI)
	}
	if state != "" {
		if !validOIDCOPValue(state, 16, 256) {
			return "", fmt.Errorf("%w: logout state is invalid", ErrOIDCState)
		}
		query.Set("state", state)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}
