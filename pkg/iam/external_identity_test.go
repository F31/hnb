package iam

import (
	"errors"
	"testing"
)

func validExternalConfig() ExternalIdentityConfig {
	return ExternalIdentityConfig{
		Kind:            ProviderOIDC,
		Name:            "dex-lab",
		IssuerURL:       "https://idp.example.com/realms/hnb",
		Audience:        "hnb-platform",
		ClientID:        "hnb-console",
		ClientSecretRef: "vault://hnb/idp/console-secret",
		Claims: ClaimSet{
			SubjectClaim: "sub",
			TenantClaim:  "tenant_id",
			GroupsClaim:  "groups",
		},
		SessionTTLSeconds: 3600,
		Mappings: []GroupRoleMapping{
			{Group: "hnb-admins", RoleID: "admin", Scope: ScopeGlobal},
			{Group: "proj-team", RoleID: "project-admin", Scope: ScopeProject, ScopeID: "p1"},
		},
	}
}

func knownRoles() map[string]bool {
	return map[string]bool{
		"admin": true, "workspace-admin": true, "workspace-viewer": true,
		"cluster-admin": true, "cluster-viewer": true,
		"project-admin": true, "project-viewer": true,
	}
}

func TestExternalIdentityConfigValid(t *testing.T) {
	cfg := validExternalConfig()
	if err := cfg.Validate(knownRoles()); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	// LDAP and SSO are accepted with the same mapping contract.
	for _, kind := range []ProviderKind{ProviderLDAP, ProviderSSO} {
		cfg.Kind = kind
		if err := cfg.Validate(knownRoles()); err != nil {
			t.Fatalf("%s config rejected: %v", kind, err)
		}
	}
}

func TestExternalIdentityRejectsInlineCredential(t *testing.T) {
	cfg := validExternalConfig()
	for _, ref := range []string{"s3cr3t-plaintext", "base64:c2VjcmV0", "", "vault://hnb/idp?token=abc"} {
		cfg.ClientSecretRef = ref
		if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrInlineCredential) {
			t.Fatalf("ref %q err = %v, want ErrInlineCredential", ref, err)
		}
	}
}

func TestExternalIdentityRejectsInsecureOIDCIssuer(t *testing.T) {
	cfg := validExternalConfig()
	cfg.IssuerURL = "http://idp.example.com/realms/hnb"
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrInsecureIssuer) {
		t.Fatalf("http OIDC issuer err = %v, want ErrInsecureIssuer", err)
	}
}

func TestExternalIdentityRejectsUnknownKind(t *testing.T) {
	cfg := validExternalConfig()
	cfg.Kind = ProviderKind("github")
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrUnknownProviderKind) {
		t.Fatalf("err = %v, want ErrUnknownProviderKind", err)
	}
}

func TestExternalIdentityRejectsMissingClaim(t *testing.T) {
	cfg := validExternalConfig()
	cfg.Claims.GroupsClaim = ""
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrMissingClaim) {
		t.Fatalf("err = %v, want ErrMissingClaim", err)
	}
}

func TestExternalIdentityRejectsEmptyMapping(t *testing.T) {
	cfg := validExternalConfig()
	cfg.Mappings = nil
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrEmptyMapping) {
		t.Fatalf("err = %v, want empty-mapping rejection", err)
	}
}

func TestExternalIdentityRejectsDuplicateAndWildcardGroups(t *testing.T) {
	cfg := validExternalConfig()
	cfg.Mappings = append(cfg.Mappings, cfg.Mappings[0])
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrDuplicateGroup) {
		t.Fatalf("duplicate err = %v, want ErrDuplicateGroup", err)
	}
	cfg.Mappings = []GroupRoleMapping{{Group: "*", RoleID: "admin", Scope: ScopeGlobal}}
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrWildcard) {
		t.Fatalf("wildcard err = %v, want ErrWildcard", err)
	}
}

func TestExternalIdentityRejectsUnknownRoleAndInvalidScope(t *testing.T) {
	cfg := validExternalConfig()
	cfg.Mappings = []GroupRoleMapping{{Group: "g", RoleID: "superadmin", Scope: ScopeGlobal}}
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("err = %v, want ErrUnknownRole", err)
	}
	cfg.Mappings = []GroupRoleMapping{{Group: "g", RoleID: "admin", Scope: RoleScope("globalx")}}
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("err = %v, want ErrInvalidScope", err)
	}
}

func TestExternalIdentityRejectsScopeMismatch(t *testing.T) {
	cfg := validExternalConfig()
	// Global scope must not carry a scopeID.
	cfg.Mappings = []GroupRoleMapping{{Group: "g", RoleID: "admin", Scope: ScopeGlobal, ScopeID: "x"}}
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrScopeIDMismatch) {
		t.Fatalf("err = %v, want ErrScopeIDMismatch", err)
	}
	// Non-global scope must carry a concrete, non-wildcard scopeID.
	cfg.Mappings = []GroupRoleMapping{{Group: "g", RoleID: "project-viewer", Scope: ScopeProject}}
	if err := cfg.Validate(knownRoles()); !errors.Is(err, ErrScopeIDMismatch) {
		t.Fatalf("err = %v, want ErrScopeIDMismatch", err)
	}
}

func TestExternalIdentityResolveIsDeterministicAndFailClosed(t *testing.T) {
	cfg := validExternalConfig()
	// Unknown groups never guess a role: empty result means "deny".
	if got := cfg.Resolve([]string{"unmapped-group"}); len(got) != 0 {
		t.Fatalf("unmapped groups produced bindings: %+v", got)
	}
	// Group order in the IdP must not change the binding order.
	a := cfg.Resolve([]string{"proj-team", "hnb-admins"})
	b := cfg.Resolve([]string{"hnb-admins", "proj-team"})
	if len(a) != 2 || len(b) != 2 || a[0].RoleID != b[0].RoleID || a[1].RoleID != b[1].RoleID {
		t.Fatalf("resolve not deterministic: %+v vs %+v", a, b)
	}
	if a[0].RoleID != "admin" {
		t.Fatalf("global role should sort first, got %q", a[0].RoleID)
	}
}

func TestExternalIdentityNewLoginFailsClosedWhenIdPUnavailable(t *testing.T) {
	cfg := validExternalConfig()
	if !NewLoginAllowed(cfg, true, true) {
		t.Fatal("healthy IdP should allow new login")
	}
	if NewLoginAllowed(cfg, false, true) || NewLoginAllowed(cfg, true, false) {
		t.Fatal("new login must fail closed if the IdP is unavailable or unreachable")
	}
	// Existing sessions live out their TTL; that is a separate session-layer
	// concern, but the config must carry a positive TTL for the boundary.
	cfg.SessionTTLSeconds = 0
	if NewLoginAllowed(cfg, true, true) {
		t.Fatal("config without a session TTL must not allow new login")
	}
}
