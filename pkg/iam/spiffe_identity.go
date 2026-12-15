package iam

import (
	"errors"
	"fmt"
	"strings"
)

// SPIFFE service identity contract for HARD-004 / task 4.3 (design-only
// boundary). This file defines the identity shape and the fail-closed peer
// policy that a future mTLS implementation (task 4.4) must enforce. It
// performs NO certificate parsing, TLS handshake or network I/O. A successful
// decision here means "the asserted identity is canonical and listed", NOT
// "mTLS is running" and NOT "the service is production authorized".

// SPIFFEIdentityTemplate is the only accepted SPIFFE ID shape. The workload
// API must supply the trust domain and Kubernetes workload attributes; HNB
// never derives trust from DNS names, IP addresses or HTTP headers.
const SPIFFEIdentityTemplate = "spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}"

const (
	spiffePrefix = "spiffe://"

	// Peer outcome closed set. "observed" exists only for the audit-only
	// rollout: the request keeps its existing authorization, while the denial
	// is recorded. There is deliberately no bypass outcome.
	PeerOutcomeAllow    = "allow"
	PeerOutcomeObserved = "observed"
	PeerOutcomeDeny     = "deny"

	// Peer reason codes are stable audit values.
	PeerReasonAllowed           = "IDENTITY_ALLOWED"
	PeerReasonMissing           = "IDENTITY_MISSING"
	PeerReasonMalformed         = "IDENTITY_MALFORMED"
	PeerReasonTrustDomain       = "TRUST_DOMAIN_MISMATCH"
	PeerReasonPeerCertUntrusted = "PEER_CERT_UNTRUSTED"
	PeerReasonNotAllowed        = "PEER_NOT_ALLOWED"
	PeerReasonConfigInvalid     = "CONFIG_INVALID"
	PeerReasonUnknownState      = "UNKNOWN_POLICY_STATE"
	PeerReasonPlaintextFallback = "PLAINTEXT_FALLBACK_FORBIDDEN"
)

// MTLSMode is the closed set of policy states. Task 4.3 ships the design;
// task 4.4 is the audit-only rollout; enforcement is a later promotion.
type MTLSMode string

const (
	MTLSModeAuditOnly MTLSMode = "audit-only"
	MTLSModeEnforce   MTLSMode = "enforce"
)

var (
	ErrSPIFFEIdentityConfig = errors.New("spiffe identity: policy config is invalid")
	ErrSPIFFEIdentityParse  = errors.New("spiffe identity: SPIFFE ID is malformed")
)

// SPIFFEIdentityError carries a stable machine-readable reason code.
type SPIFFEIdentityError struct {
	Code    string
	Message string
}

func (e *SPIFFEIdentityError) Error() string {
	return "spiffe identity: " + e.Code + ": " + e.Message
}

func (e *SPIFFEIdentityError) Unwrap() error {
	if e.Code == PeerReasonPlaintextFallback || strings.HasPrefix(e.Code, "CONFIG_") {
		return ErrSPIFFEIdentityConfig
	}
	return ErrSPIFFEIdentityParse
}

// SPIFFEIdentity is a parsed, canonical workload identity.
type SPIFFEIdentity struct {
	TrustDomain    string
	Namespace      string
	ServiceAccount string
	Raw            string
}

// SPIFFEIdentityConfig is the policy input. AllowedPeers is a closed set of
// canonical SPIFFE IDs; wildcard, suffix and prefix matching are unsupported.
// NoPlaintextFallback must be true: a missing or invalid peer identity is
// never treated as "anonymous but allowed".
type SPIFFEIdentityConfig struct {
	TrustDomain         string
	Mode                MTLSMode
	AllowedPeers        []string
	NoPlaintextFallback bool
}

// SPIFFEPeerDecision is the observable outcome. Identity is populated only
// when the asserted peer is canonical; ReasonCode is always populated.
type SPIFFEPeerDecision struct {
	Outcome    string
	ReasonCode string
	Identity   *SPIFFEIdentity
}

// ValidateSPIFFEIdentityConfig fails closed. Enforce is a valid future mode,
// but the 4.3 design contract pins its shipped rollout state to audit-only in
// the machine-readable design file, not in this reusable Go contract.
func ValidateSPIFFEIdentityConfig(cfg SPIFFEIdentityConfig) error {
	if cfg.Mode != MTLSModeAuditOnly && cfg.Mode != MTLSModeEnforce {
		return &SPIFFEIdentityError{Code: PeerReasonUnknownState, Message: "mode must be audit-only or enforce"}
	}
	if !validSPIFFETrustDomain(cfg.TrustDomain) {
		return &SPIFFEIdentityError{Code: "CONFIG_TRUST_DOMAIN", Message: "trust domain must be a non-wildcard hostname"}
	}
	if !cfg.NoPlaintextFallback {
		return &SPIFFEIdentityError{Code: PeerReasonPlaintextFallback, Message: "plaintext fallback is forbidden"}
	}
	if len(cfg.AllowedPeers) == 0 {
		return &SPIFFEIdentityError{Code: "CONFIG_ALLOWED_PEERS", Message: "allowed peer set must not be empty"}
	}
	seen := map[string]bool{}
	for _, raw := range cfg.AllowedPeers {
		id, err := ParseSPIFFEIdentity(cfg.TrustDomain, raw)
		if err != nil {
			return &SPIFFEIdentityError{Code: "CONFIG_ALLOWED_PEER_MALFORMED", Message: err.Error()}
		}
		if seen[id.Raw] {
			return &SPIFFEIdentityError{Code: "CONFIG_DUPLICATE_PEER", Message: "duplicate allowed peer: " + id.Raw}
		}
		seen[id.Raw] = true
	}
	return nil
}

// ParseSPIFFEIdentity accepts exactly spiffe://<trust>/ns/<namespace>/sa/<sa>.
// Query, fragment, userinfo, ports, wildcard segments, extra path segments and
// non-RFC1123 labels are rejected.
func ParseSPIFFEIdentity(trustDomain, raw string) (*SPIFFEIdentity, error) {
	if !validSPIFFETrustDomain(trustDomain) {
		return nil, &SPIFFEIdentityError{Code: "CONFIG_TRUST_DOMAIN", Message: "invalid trust domain"}
	}
	if raw == "" {
		return nil, &SPIFFEIdentityError{Code: PeerReasonMissing, Message: "peer identity is empty"}
	}
	if !strings.HasPrefix(raw, spiffePrefix) {
		return nil, &SPIFFEIdentityError{Code: PeerReasonMalformed, Message: "SPIFFE ID must start with spiffe://"}
	}
	if strings.ContainsAny(raw, "?#@") {
		return nil, &SPIFFEIdentityError{Code: PeerReasonMalformed, Message: "SPIFFE ID must not carry query, fragment or userinfo"}
	}
	parts := strings.Split(strings.TrimPrefix(raw, spiffePrefix), "/")
	if len(parts) != 5 || parts[0] != trustDomain || parts[1] != "ns" || parts[3] != "sa" {
		return nil, &SPIFFEIdentityError{Code: PeerReasonTrustDomain, Message: "SPIFFE ID does not match the trust domain or canonical path"}
	}
	if !validSPIFFEK8sLabel(parts[2]) || !validSPIFFEK8sLabel(parts[4]) {
		return nil, &SPIFFEIdentityError{Code: PeerReasonMalformed, Message: "namespace/service account label is invalid"}
	}
	return &SPIFFEIdentity{
		TrustDomain:    parts[0],
		Namespace:      parts[2],
		ServiceAccount: parts[4],
		Raw:            raw,
	}, nil
}

// EvaluateSPIFFEPeer is the decision a TLS layer must call after it has
// obtained a verified client identity. In audit-only mode a rejected peer is
// "observed" so the shadow rollout can record it without changing
// authorization; in enforce mode the same rejection is "deny". No input can
// produce a bypass.
func EvaluateSPIFFEPeer(cfg SPIFFEIdentityConfig, assertedPeer string) SPIFFEPeerDecision {
	if err := ValidateSPIFFEIdentityConfig(cfg); err != nil {
		return SPIFFEPeerDecision{Outcome: PeerOutcomeDeny, ReasonCode: PeerReasonConfigInvalid}
	}
	id, err := ParseSPIFFEIdentity(cfg.TrustDomain, assertedPeer)
	if err != nil {
		var sie *SPIFFEIdentityError
		if errors.As(err, &sie) {
			return spiffeShadow(cfg.Mode, sie.Code, nil)
		}
		return spiffeShadow(cfg.Mode, PeerReasonMalformed, nil)
	}
	for _, allowed := range cfg.AllowedPeers {
		if allowed == id.Raw {
			return SPIFFEPeerDecision{Outcome: PeerOutcomeAllow, ReasonCode: PeerReasonAllowed, Identity: id}
		}
	}
	return spiffeShadow(cfg.Mode, PeerReasonNotAllowed, id)
}

func spiffeShadow(mode MTLSMode, reason string, id *SPIFFEIdentity) SPIFFEPeerDecision {
	if mode == MTLSModeAuditOnly {
		return SPIFFEPeerDecision{Outcome: PeerOutcomeObserved, ReasonCode: reason, Identity: id}
	}
	return SPIFFEPeerDecision{Outcome: PeerOutcomeDeny, ReasonCode: reason, Identity: id}
}

func validSPIFFETrustDomain(s string) bool {
	if s == "" || strings.ContainsAny(s, "*/:@?#") || strings.ToLower(s) != s {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !validSPIFFEK8sLabel(label) {
			return false
		}
	}
	return true
}

func validSPIFFEK8sLabel(s string) bool {
	if s == "" || len(s) > 63 || strings.ToLower(s) != s {
		return false
	}
	for i, r := range s {
		letter := r >= 'a' && r <= 'z'
		digit := r >= '0' && r <= '9'
		dash := r == '-'
		if !letter && !digit && !(dash && i > 0 && i < len(s)-1) {
			return false
		}
	}
	return true
}

func (s SPIFFEIdentity) String() string {
	return fmt.Sprintf("%s/ns/%s/sa/%s", s.TrustDomain, s.Namespace, s.ServiceAccount)
}
