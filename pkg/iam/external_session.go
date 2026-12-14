package iam

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// OIDC session lifecycle decision contract (HARD-004 / task 4.2). This file
// turns the 4.1 configuration/mapping contract into a fail-closed decision
// state machine for login, refresh, logout and cross-tenant isolation. It is
// deliberately standard-library only and performs NO network I/O: the live
// IdP handshake (authorization-code exchange, JWKS discovery, end-session)
// belongs to the auth service and is task 4.2's honest boundary -- these are
// the decisions that handshake must enforce, not a claim that it ran.

// MaxExternalSessionLifetime is the absolute cap measured from AuthTime. A
// refresh can move the sliding expiry forward by at most SessionTTLSeconds,
// but never past this ceiling: there is no unbounded sliding window.
const MaxExternalSessionLifetime = 12 * time.Hour

// SessionState is the closed set of states an external session can be in.
// The transition graph is: new -> Active -> (Refreshing -> Active)* ->
// Revoked|Expired. Revoked and Expired are terminal.
type SessionState string

const (
	SessionActive     SessionState = "active"
	SessionRefreshing SessionState = "refreshing"
	SessionRevoked    SessionState = "revoked"
	SessionExpired    SessionState = "expired"
)

func isSessionState(s SessionState) bool {
	switch s {
	case SessionActive, SessionRefreshing, SessionRevoked, SessionExpired:
		return true
	default:
		return false
	}
}

// IdPClaims is the already-verified, already-extracted claim material the auth
// service obtains from a live IdP token. Values are keyed by the ClaimSet names
// in ExternalIdentityConfig. This struct carries no signature and performs no
// verification: supplying it is the auth service's responsibility.
type IdPClaims struct {
	Subject string
	Tenant  string
	Groups  []string
	Issuer  string
	// ObservedAt is when the IdP asserted the claims. It anchors the session
	// lifetime; a zero value is rejected by EvaluateLogin.
	ObservedAt time.Time
}

// ExternalSession is an established session bound to exactly one subject and
// one tenant. The binding is immutable: refresh may extend Expiry but must
// never change Subject, Tenant or role bindings.
type ExternalSession struct {
	State     SessionState
	Provider  string
	Subject   string
	TenantID  string
	Bindings  []GroupRoleMapping
	AuthTime  time.Time
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// Sentinel errors make every fail-closed decision testable without parsing text.
var (
	ErrIdPUnavailable  = errors.New("external session: IdP unavailable or unreachable; new login denied")
	ErrSessionClaim    = errors.New("external session: required IdP claim missing or invalid")
	ErrNoRoleBinding   = errors.New("external session: no group mapped to a role; login denied")
	ErrSessionConfig   = errors.New("external session: provider config failed validation")
	ErrIssuerMismatch  = errors.New("external session: claim issuer does not match configured issuer")
	ErrSessionTerminal = errors.New("external session: session is revoked or expired")
	ErrUnknownSession  = errors.New("external session: unknown session state")
	ErrTenantDrift     = errors.New("external session: tenant/subject binding changed on refresh")
	ErrSessionExpired  = errors.New("external session: session lifetime exceeded")
	ErrTenantIsolation = errors.New("external session: cross-tenant or wildcard tenant access denied")
	ErrActorMismatch   = errors.New("external session: actor subject does not match session subject")
)

// EvaluateLogin decides whether an IdP assertion may establish a new session.
// Fail-closed on every path; a nil error means the caller may mint a session
// with the returned bindings. knownRoles is passed through to 4.1 Validate.
func EvaluateLogin(cfg ExternalIdentityConfig, claims IdPClaims, idpAvailable, idpReachable bool, now time.Time, knownRoles map[string]bool) (*ExternalSession, error) {
	if !NewLoginAllowed(cfg, idpAvailable, idpReachable) {
		return nil, ErrIdPUnavailable
	}
	if err := cfg.Validate(knownRoles); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSessionConfig, err)
	}
	if strings.TrimSpace(claims.Subject) == "" || strings.TrimSpace(claims.Tenant) == "" ||
		claims.Tenant == "*" || claims.ObservedAt.IsZero() {
		return nil, ErrSessionClaim
	}
	if !boundedClaim(claims.Subject, 256) || !boundedClaim(claims.Tenant, 128) || !boundedClaim(claims.Issuer, 512) {
		return nil, ErrSessionClaim
	}
	if claims.Issuer != cfg.IssuerURL {
		return nil, ErrIssuerMismatch
	}
	bindings := cfg.Resolve(claims.Groups)
	if len(bindings) == 0 {
		return nil, ErrNoRoleBinding
	}
	if now.Before(claims.ObservedAt) {
		return nil, ErrSessionClaim
	}
	expires := claims.ObservedAt.Add(time.Duration(cfg.SessionTTLSeconds) * time.Second)
	if !now.Before(expires) {
		return nil, ErrSessionExpired
	}
	return &ExternalSession{
		State:     SessionActive,
		Provider:  cfg.Name,
		Subject:   claims.Subject,
		TenantID:  claims.Tenant,
		Bindings:  bindings,
		AuthTime:  claims.ObservedAt,
		IssuedAt:  now,
		ExpiresAt: expires,
	}, nil
}

// EvaluateRefresh decides whether an existing session may be refreshed using
// a FRESH IdP assertion (claims). The subject, tenant, issuer and provider are
// immutable: the new assertion must match the established binding exactly, so
// a caller cannot use a different tenant's IdP token to refresh this session.
// Only Expiry may move forward, capped at AuthTime+MaxExternalSessionLifetime.
// A revoked/expired session can never be refreshed. During an IdP outage an
// established session lives until its TTL (matching NewLoginAllowed), but a
// refresh still needs a new valid assertion.
func EvaluateRefresh(cfg ExternalIdentityConfig, session ExternalSession, claims IdPClaims, now time.Time, knownRoles map[string]bool) (*ExternalSession, error) {
	if !isSessionState(session.State) {
		return nil, ErrUnknownSession
	}
	if session.State == SessionRevoked || session.State == SessionExpired {
		return nil, ErrSessionTerminal
	}
	if err := cfg.Validate(knownRoles); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSessionConfig, err)
	}
	// Structural integrity of the stored binding.
	if session.Provider != cfg.Name || strings.TrimSpace(session.Subject) == "" ||
		strings.TrimSpace(session.TenantID) == "" || session.TenantID == "*" ||
		len(session.Bindings) == 0 {
		return nil, ErrTenantDrift
	}
	// Fresh assertion must be well-formed and match the established binding.
	if strings.TrimSpace(claims.Subject) == "" || strings.TrimSpace(claims.Tenant) == "" ||
		claims.Tenant == "*" || claims.ObservedAt.IsZero() {
		return nil, ErrSessionClaim
	}
	if claims.Subject != session.Subject || claims.Tenant != session.TenantID {
		return nil, ErrTenantDrift
	}
	if claims.Issuer != cfg.IssuerURL {
		return nil, ErrIssuerMismatch
	}
	if now.Before(claims.ObservedAt) || claims.ObservedAt.Before(session.AuthTime) {
		return nil, ErrSessionClaim
	}
	if !now.Before(session.ExpiresAt) {
		return nil, ErrSessionExpired
	}
	sliding := claims.ObservedAt.Add(time.Duration(cfg.SessionTTLSeconds) * time.Second)
	ceiling := session.AuthTime.Add(MaxExternalSessionLifetime)
	newExpiry := sliding
	if newExpiry.After(ceiling) {
		newExpiry = ceiling
	}
	if !now.Before(newExpiry) {
		return nil, ErrSessionExpired
	}
	refreshed := session
	refreshed.State = SessionRefreshing
	refreshed.ExpiresAt = newExpiry
	return &refreshed, nil
}

// CompleteRefresh moves a Refreshing session back to Active, but ONLY if its
// immutable binding still matches the pre-refresh session. This closes the gap
// between EvaluateRefresh and activation: a tampered refreshed session (a
// different subject/tenant/provider/bindings/auth time) cannot be activated.
func CompleteRefresh(original, refreshed ExternalSession) (*ExternalSession, error) {
	if refreshed.State != SessionRefreshing || !isSessionState(original.State) {
		return nil, ErrUnknownSession
	}
	if original.Subject != refreshed.Subject || original.TenantID != refreshed.TenantID ||
		original.Provider != refreshed.Provider || !original.AuthTime.Equal(refreshed.AuthTime) ||
		!equalRoleBindings(original.Bindings, refreshed.Bindings) {
		return nil, ErrTenantDrift
	}
	if strings.TrimSpace(refreshed.Subject) == "" || strings.TrimSpace(refreshed.TenantID) == "" ||
		refreshed.TenantID == "*" || len(refreshed.Bindings) == 0 {
		return nil, ErrTenantDrift
	}
	active := refreshed
	active.State = SessionActive
	return &active, nil
}

func equalRoleBindings(a, b []GroupRoleMapping) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// EvaluateLogout revokes a session. Revocation is terminal and idempotent: an
// already revoked or expired session stays that way and cannot be resurrected.
func EvaluateLogout(session ExternalSession) (*ExternalSession, error) {
	if !isSessionState(session.State) {
		return nil, ErrUnknownSession
	}
	if session.State == SessionRevoked || session.State == SessionExpired {
		terminal := session
		return &terminal, nil
	}
	revoked := session
	revoked.State = SessionRevoked
	return &revoked, nil
}

// CanResume decides whether an established session may continue during an IdP
// outage. New logins use EvaluateLogin (which fails closed); existing sessions
// live until their TTL. A revoked/expired session never resumes.
func CanResume(session ExternalSession, now time.Time) bool {
	if session.State == SessionRevoked || session.State == SessionExpired || !isSessionState(session.State) {
		return false
	}
	return now.Before(session.ExpiresAt)
}

// EnforceTenantIsolation verifies that an actor operating on a session is
// scoped to exactly that session's tenant. Every mismatch -- empty tenant,
// wildcard, cross-tenant, or subject drift -- is denied. This is the decision
// the auth middleware must apply before any tenant-scoped operation.
func EnforceTenantIsolation(session ExternalSession, actorSubject, actorTenant string) error {
	if session.State != SessionActive && session.State != SessionRefreshing {
		return ErrSessionTerminal
	}
	if strings.TrimSpace(session.TenantID) == "" || session.TenantID == "*" ||
		strings.TrimSpace(actorTenant) == "" || actorTenant == "*" {
		return ErrTenantIsolation
	}
	if actorTenant != session.TenantID {
		return ErrTenantIsolation
	}
	if strings.TrimSpace(actorSubject) == "" || actorSubject != session.Subject {
		return ErrActorMismatch
	}
	return nil
}
