package iam

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// External identity contract (HARD-004 / task 4.1): how the platform consumes
// an OIDC/LDAP/SSO provider (Dex/Keycloak compatible) and maps IdP groups to
// platform roles. This file is deliberately standard-library only: it is a
// configuration + mapping contract, not a live login flow (4.2) and not a
// provider SDK. No network call, no token verification and no secret value
// lives here -- the IdP handshake and session issuance belong to the auth
// service; this is the seam both sides agree on.

// ProviderKind is the closed set of external identity providers the platform
// contract accepts. SSO covers the SAML/OAuth bridge exposed by Dex/Keycloak.
type ProviderKind string

const (
	ProviderOIDC ProviderKind = "oidc"
	ProviderLDAP ProviderKind = "ldap"
	ProviderSSO  ProviderKind = "sso"
)

var AllProviderKinds = []ProviderKind{ProviderOIDC, ProviderLDAP, ProviderSSO}

func isProviderKind(k ProviderKind) bool {
	for _, candidate := range AllProviderKinds {
		if k == candidate {
			return true
		}
	}
	return false
}

// ClaimSet names which IdP claim carries the stable subject, the tenant and
// the groups. Keeping them configurable (rather than hard-coding "sub"/"roles")
// is what makes Dex and Keycloak both usable without a fork.
type ClaimSet struct {
	SubjectClaim string
	TenantClaim  string
	GroupsClaim  string
}

// GroupRoleMapping binds one IdP group to one platform role at a scope. RoleID
// must be a role the RBAC engine actually knows; ScopeID is required for scoped
// roles and forbidden for the global scope.
type GroupRoleMapping struct {
	Group   string
	RoleID  string
	Scope   RoleScope
	ScopeID string
}

// ExternalIdentityConfig is one provider's wiring. ClientSecretRef is a
// scheme:// pointer to a secret manager entry -- inline credentials are
// rejected by Validate so a config document can never become a secret leak.
type ExternalIdentityConfig struct {
	Kind            ProviderKind
	Name            string
	IssuerURL       string
	Audience        string
	ClientID        string
	ClientSecretRef string
	Claims          ClaimSet
	Mappings        []GroupRoleMapping
	// SessionTTLSeconds is how long an already-established session survives an
	// IdP outage. New logins fail closed regardless of this value.
	SessionTTLSeconds int
}

// Sentinel errors make the fail-closed decisions testable without parsing text.
var (
	ErrUnknownProviderKind = errors.New("external identity: unknown provider kind")
	ErrInlineCredential    = errors.New("external identity: client secret must be a scheme:// reference")
	ErrInsecureIssuer      = errors.New("external identity: issuer must be https")
	ErrMissingClaim        = errors.New("external identity: required claim is empty")
	ErrEmptyMapping        = errors.New("external identity: no group mappings")
	ErrUnknownRole         = errors.New("external identity: mapping targets an unknown role")
	ErrInvalidScope        = errors.New("external identity: mapping has an invalid scope")
	ErrScopeIDMismatch     = errors.New("external identity: scope/scopeID combination is invalid")
	ErrDuplicateGroup      = errors.New("external identity: duplicate group mapping")
	ErrWildcard            = errors.New("external identity: wildcard group/tenant is not allowed")
	ErrSessionTTL          = errors.New("external identity: session TTL must be positive")
)

// schemeRef reports whether ref is a scheme://reference with no inline secret.
// It is the same shape used by the backup contract and deliberately rejects
// base64/hex/plaintext credential material.
func schemeRef(ref string) bool {
	if strings.TrimSpace(ref) == "" || strings.ContainsAny(ref, " \t\r\n") {
		return false
	}
	u, err := url.Parse(ref)
	if err != nil {
		return false
	}
	return u.Scheme != "" && u.Host != "" && !strings.Contains(ref, "=")
}

func isRoleScope(s RoleScope) bool {
	switch s {
	case ScopeGlobal, ScopeWorkspace, ScopeCluster, ScopeProject:
		return true
	default:
		return false
	}
}

// Validate is fail-closed: it returns the FIRST reason a config cannot be
// trusted. A config that validates is necessary but not sufficient for login;
// the auth service still performs the live IdP handshake (task 4.2).
func (c ExternalIdentityConfig) Validate(knownRoles map[string]bool) error {
	if !isProviderKind(c.Kind) {
		return fmt.Errorf("%w: %q", ErrUnknownProviderKind, c.Kind)
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("external identity: provider name is empty")
	}
	if !schemeRef(c.ClientSecretRef) {
		return ErrInlineCredential
	}
	if err := validateIssuer(c.IssuerURL, c.Kind); err != nil {
		return err
	}
	if strings.TrimSpace(c.Audience) == "" || strings.TrimSpace(c.ClientID) == "" {
		return fmt.Errorf("external identity: audience and clientID are required")
	}
	if strings.TrimSpace(c.Claims.SubjectClaim) == "" ||
		strings.TrimSpace(c.Claims.TenantClaim) == "" ||
		strings.TrimSpace(c.Claims.GroupsClaim) == "" {
		return ErrMissingClaim
	}
	if c.SessionTTLSeconds <= 0 {
		return ErrSessionTTL
	}
	if len(c.Mappings) == 0 {
		return ErrEmptyMapping
	}
	seen := make(map[string]bool, len(c.Mappings))
	for _, m := range c.Mappings {
		group := strings.TrimSpace(m.Group)
		if group == "" || group == "*" {
			return ErrWildcard
		}
		if seen[group] {
			return fmt.Errorf("%w: %q", ErrDuplicateGroup, group)
		}
		seen[group] = true
		if !isRoleScope(m.Scope) {
			return fmt.Errorf("%w: %q", ErrInvalidScope, m.Scope)
		}
		if m.Scope == ScopeGlobal {
			if strings.TrimSpace(m.ScopeID) != "" {
				return ErrScopeIDMismatch
			}
		} else if strings.TrimSpace(m.ScopeID) == "" || m.ScopeID == "*" {
			return ErrScopeIDMismatch
		}
		if knownRoles != nil && !knownRoles[m.RoleID] {
			return fmt.Errorf("%w: %q", ErrUnknownRole, m.RoleID)
		}
	}
	return nil
}

func validateIssuer(issuer string, kind ProviderKind) error {
	if strings.TrimSpace(issuer) == "" {
		return fmt.Errorf("%w: issuer is empty", ErrInsecureIssuer)
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: %q is not a URL", ErrInsecureIssuer, issuer)
	}
	if kind == ProviderOIDC && u.Scheme != "https" {
		return fmt.Errorf("%w: %q", ErrInsecureIssuer, issuer)
	}
	return nil
}

// Resolve applies the group mapping to one IdP login. It never guesses a role:
// unmapped groups produce no binding, and an empty result means the caller
// must deny. Output is sorted by (scope, roleID, scopeID) so the decision is
// deterministic regardless of IdP group order.
func (c ExternalIdentityConfig) Resolve(groups []string) []GroupRoleMapping {
	want := make(map[string]bool, len(groups))
	for _, g := range groups {
		want[strings.TrimSpace(g)] = true
	}
	out := make([]GroupRoleMapping, 0, len(c.Mappings))
	for _, m := range c.Mappings {
		if want[m.Group] {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		if out[i].RoleID != out[j].RoleID {
			return out[i].RoleID < out[j].RoleID
		}
		return out[i].ScopeID < out[j].ScopeID
	})
	return out
}

// NewLoginAllowed encodes the design.md failure mode: when the IdP is
// unavailable, established sessions continue until their TTL, but NEW logins
// fail closed. This function only decides new logins.
func NewLoginAllowed(cfg ExternalIdentityConfig, idpAvailable bool, idpReachable bool) bool {
	if !idpAvailable || !idpReachable {
		return false
	}
	return cfg.Kind != "" && len(cfg.Mappings) > 0 && cfg.SessionTTLSeconds > 0
}
