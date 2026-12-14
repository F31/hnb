package iam

import (
	"errors"
	"testing"
	"time"
)

func sessionFixture() (ExternalIdentityConfig, IdPClaims, time.Time) {
	cfg := validExternalConfig()
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	claims := IdPClaims{
		Subject:    "user-1",
		Tenant:     "tenant-a",
		Groups:     []string{"hnb-admins", "proj-team"},
		Issuer:     cfg.IssuerURL,
		ObservedAt: at,
	}
	return cfg, claims, at
}

func mustLogin(t *testing.T, cfg ExternalIdentityConfig, claims IdPClaims, now time.Time) *ExternalSession {
	t.Helper()
	s, err := EvaluateLogin(cfg, claims, true, true, now, knownRoles())
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	return s
}

func TestEvaluateLoginEstablishesBoundSession(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	if s.State != SessionActive || s.Subject != "user-1" || s.TenantID != "tenant-a" {
		t.Fatalf("unexpected session binding: %+v", s)
	}
	if s.Provider != cfg.Name || len(s.Bindings) != 2 {
		t.Fatalf("provider/bindings not bound: %+v", s)
	}
	if !s.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("expiry = %v, want %v", s.ExpiresAt, now.Add(time.Hour))
	}
}

func TestEvaluateLoginFailsClosedOnIdPOutage(t *testing.T) {
	cfg, claims, now := sessionFixture()
	for _, tc := range []struct{ avail, reach bool }{{false, true}, {true, false}, {false, false}} {
		if _, err := EvaluateLogin(cfg, claims, tc.avail, tc.reach, now, knownRoles()); !errors.Is(err, ErrIdPUnavailable) {
			t.Fatalf("avail=%v reach=%v: err=%v, want ErrIdPUnavailable", tc.avail, tc.reach, err)
		}
	}
}

func TestEvaluateLoginRejectsMissingAndWildcardClaims(t *testing.T) {
	cfg, claims, now := sessionFixture()
	for name, mutate := range map[string]func(*IdPClaims){
		"empty-subject":   func(c *IdPClaims) { c.Subject = "" },
		"empty-tenant":    func(c *IdPClaims) { c.Tenant = "" },
		"wildcard-tenant": func(c *IdPClaims) { c.Tenant = "*" },
		"zero-observed":   func(c *IdPClaims) { c.ObservedAt = time.Time{} },
	} {
		c := claims
		mutate(&c)
		if _, err := EvaluateLogin(cfg, c, true, true, now, knownRoles()); !errors.Is(err, ErrSessionClaim) {
			t.Fatalf("%s: err=%v, want ErrSessionClaim", name, err)
		}
	}
}

func TestEvaluateLoginRejectsIssuerMismatch(t *testing.T) {
	cfg, claims, now := sessionFixture()
	claims.Issuer = "https://evil.example.com"
	if _, err := EvaluateLogin(cfg, claims, true, true, now, knownRoles()); !errors.Is(err, ErrIssuerMismatch) {
		t.Fatalf("err=%v, want ErrIssuerMismatch", err)
	}
}

func TestEvaluateLoginRejectsUnmappedGroups(t *testing.T) {
	cfg, claims, now := sessionFixture()
	claims.Groups = []string{"unmapped-group"}
	if _, err := EvaluateLogin(cfg, claims, true, true, now, knownRoles()); !errors.Is(err, ErrNoRoleBinding) {
		t.Fatalf("err=%v, want ErrNoRoleBinding", err)
	}
}

func TestEvaluateLoginRejectsInvalidConfig(t *testing.T) {
	cfg, claims, now := sessionFixture()
	cfg.ClientSecretRef = "plaintext-secret"
	if _, err := EvaluateLogin(cfg, claims, true, true, now, knownRoles()); !errors.Is(err, ErrSessionConfig) {
		t.Fatalf("err=%v, want ErrSessionConfig", err)
	}
}

func TestEvaluateLoginRejectsStaleAssertion(t *testing.T) {
	cfg, claims, now := sessionFixture()
	if _, err := EvaluateLogin(cfg, claims, true, true, now.Add(-time.Hour), knownRoles()); !errors.Is(err, ErrSessionClaim) {
		t.Fatalf("err=%v, want ErrSessionClaim", err)
	}
	if _, err := EvaluateLogin(cfg, claims, true, true, now.Add(2*time.Hour), knownRoles()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err=%v, want ErrSessionExpired", err)
	}
}

func TestEvaluateRefreshExtendsWithinAbsoluteLifetime(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	// Refresh 30 minutes in: expiry slides from 11:00 to 11:30, under the 12h ceiling.
	later := now.Add(30 * time.Minute)
	fresh := claims
	fresh.ObservedAt = later
	refreshed, err := EvaluateRefresh(cfg, *s, fresh, later, knownRoles())
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if refreshed.State != SessionRefreshing || !refreshed.ExpiresAt.After(s.ExpiresAt) {
		t.Fatalf("bad refresh: %+v", refreshed)
	}
	active, err := CompleteRefresh(*s, *refreshed)
	if err != nil || active.State != SessionActive {
		t.Fatalf("complete failed: %+v, %v", active, err)
	}
	// Absolute ceiling: at +13h the session is past the 12h ceiling, so even
	// a well-formed assertion must be refused (no unbounded sliding window).
	veryLate := now.Add(13 * time.Hour)
	lateClaim := claims
	lateClaim.ObservedAt = veryLate
	sCopy := *s
	sCopy.ExpiresAt = veryLate.Add(time.Hour) // pretend the sliding expiry is alive
	if _, err := EvaluateRefresh(cfg, sCopy, lateClaim, veryLate, knownRoles()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("past-ceiling refresh must fail: %v", err)
	}
	// Just inside the ceiling (+11h), the new expiry is capped to AuthTime+12h.
	almost := now.Add(11 * time.Hour)
	nearClaim := claims
	nearClaim.ObservedAt = almost
	sNear := *s
	sNear.ExpiresAt = almost.Add(time.Hour)
	capped, err := EvaluateRefresh(cfg, sNear, nearClaim, almost, knownRoles())
	if err != nil {
		t.Fatalf("near-ceiling refresh failed: %v", err)
	}
	if capped.ExpiresAt.After(s.AuthTime.Add(MaxExternalSessionLifetime)) {
		t.Fatalf("refresh exceeded absolute lifetime: %v", capped.ExpiresAt)
	}
}

func TestEvaluateRefreshRejectsTerminalAndUnknown(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	for _, state := range []SessionState{SessionRevoked, SessionExpired} {
		terminal := *s
		terminal.State = state
		if _, err := EvaluateRefresh(cfg, terminal, claims, now, knownRoles()); !errors.Is(err, ErrSessionTerminal) {
			t.Fatalf("state=%s err=%v, want ErrSessionTerminal", state, err)
		}
	}
	unknown := *s
	unknown.State = SessionState("bogus")
	if _, err := EvaluateRefresh(cfg, unknown, claims, now, knownRoles()); !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("err=%v, want ErrUnknownSession", err)
	}
}

func TestEvaluateRefreshRejectsBindingDrift(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	// A fresh IdP assertion claiming a different tenant/subject must not be
	// able to refresh this session: that is the cross-tenant refresh attack.
	for name, mutate := range map[string]func(*IdPClaims){
		"tenant":  func(c *IdPClaims) { c.Tenant = "tenant-b" },
		"subject": func(c *IdPClaims) { c.Subject = "user-2" },
	} {
		fresh := claims
		mutate(&fresh)
		if _, err := EvaluateRefresh(cfg, *s, fresh, now, knownRoles()); !errors.Is(err, ErrTenantDrift) {
			t.Fatalf("%s: err=%v, want ErrTenantDrift", name, err)
		}
	}
	// A malformed (wildcard/empty) claim is rejected as a bad claim, before
	// the binding comparison: both are fail-closed, distinct reasons.
	for name, mutate := range map[string]func(*IdPClaims){
		"wildcard": func(c *IdPClaims) { c.Tenant = "*" },
		"empty":    func(c *IdPClaims) { c.Subject = "" },
	} {
		fresh := claims
		mutate(&fresh)
		if _, err := EvaluateRefresh(cfg, *s, fresh, now, knownRoles()); !errors.Is(err, ErrSessionClaim) {
			t.Fatalf("%s: err=%v, want ErrSessionClaim", name, err)
		}
	}
	// Structural tampering of the stored binding is also rejected.
	drifted := *s
	drifted.TenantID = "tenant-b"
	if _, err := EvaluateRefresh(cfg, drifted, claims, now, knownRoles()); !errors.Is(err, ErrTenantDrift) {
		t.Fatalf("stored binding drift: err=%v, want ErrTenantDrift", err)
	}
}

func TestEvaluateRefreshRejectsIssuerMismatch(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	fresh := claims
	fresh.Issuer = "https://evil.example.com"
	if _, err := EvaluateRefresh(cfg, *s, fresh, now, knownRoles()); !errors.Is(err, ErrIssuerMismatch) {
		t.Fatalf("err=%v, want ErrIssuerMismatch", err)
	}
}

func TestEvaluateRefreshRejectsPastExpiry(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	after := now.Add(2 * time.Hour)
	fresh := claims
	fresh.ObservedAt = after
	if _, err := EvaluateRefresh(cfg, *s, fresh, after, knownRoles()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err=%v, want ErrSessionExpired", err)
	}
}

func TestCompleteRefreshRejectsNonRefreshingAndTamperedBinding(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	// Not in Refreshing state -> rejected before any comparison.
	if _, err := CompleteRefresh(*s, *s); !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("err=%v, want ErrUnknownSession", err)
	}
	// A refreshed session whose tenant was swapped mid-flight is rejected.
	tampered := *s
	tampered.State = SessionRefreshing
	tampered.TenantID = "tenant-b"
	if _, err := CompleteRefresh(*s, tampered); !errors.Is(err, ErrTenantDrift) {
		t.Fatalf("err=%v, want ErrTenantDrift", err)
	}
	// Bindings swapped mid-flight is also rejected.
	tampered2 := *s
	tampered2.State = SessionRefreshing
	tampered2.Bindings = nil
	if _, err := CompleteRefresh(*s, tampered2); !errors.Is(err, ErrTenantDrift) {
		t.Fatalf("err=%v, want ErrTenantDrift", err)
	}
}

func TestEvaluateLogoutIsTerminalAndIdempotent(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	revoked, err := EvaluateLogout(*s)
	if err != nil || revoked.State != SessionRevoked {
		t.Fatalf("logout failed: %+v, %v", revoked, err)
	}
	again, err := EvaluateLogout(*revoked)
	if err != nil || again.State != SessionRevoked {
		t.Fatalf("logout not idempotent: %+v, %v", again, err)
	}
	if _, err := EvaluateRefresh(cfg, *revoked, claims, now, knownRoles()); !errors.Is(err, ErrSessionTerminal) {
		t.Fatalf("revoked session refreshed: %v", err)
	}
}

func TestCanResumeHonorsTTLAndTerminalStates(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	if !CanResume(*s, now.Add(30*time.Minute)) {
		t.Fatal("active session within TTL must resume")
	}
	if CanResume(*s, now.Add(2*time.Hour)) {
		t.Fatal("session past TTL must not resume")
	}
	revoked, _ := EvaluateLogout(*s)
	if CanResume(*revoked, now) {
		t.Fatal("revoked session must not resume")
	}
}

func TestEnforceTenantIsolation(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	if err := EnforceTenantIsolation(*s, "user-1", "tenant-a"); err != nil {
		t.Fatalf("same tenant/subject must pass: %v", err)
	}
	for name, tc := range map[string]struct {
		subject, tenant string
		want            error
	}{
		"cross-tenant":    {"user-1", "tenant-b", ErrTenantIsolation},
		"wildcard-tenant": {"user-1", "*", ErrTenantIsolation},
		"empty-tenant":    {"user-1", "", ErrTenantIsolation},
		"subject-drift":   {"user-2", "tenant-a", ErrActorMismatch},
		"empty-subject":   {"", "tenant-a", ErrActorMismatch},
	} {
		if err := EnforceTenantIsolation(*s, tc.subject, tc.tenant); !errors.Is(err, tc.want) {
			t.Fatalf("%s: err=%v, want %v", name, err, tc.want)
		}
	}
}

func TestEnforceTenantIsolationRejectsNonActiveSession(t *testing.T) {
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	revoked, _ := EvaluateLogout(*s)
	if err := EnforceTenantIsolation(*revoked, "user-1", "tenant-a"); !errors.Is(err, ErrSessionTerminal) {
		t.Fatalf("err=%v, want ErrSessionTerminal", err)
	}
}

func TestSessionStateClosedSet(t *testing.T) {
	for _, s := range []SessionState{SessionActive, SessionRefreshing, SessionRevoked, SessionExpired} {
		if !isSessionState(s) {
			t.Fatalf("closed-set member %q rejected", s)
		}
	}
	if isSessionState(SessionState("bogus")) {
		t.Fatal("unknown state accepted")
	}
}

func TestEvaluateRefreshRequiresFreshAssertionDuringOutage(t *testing.T) {
	// Established session survives an IdP outage until TTL (CanResume), but a
	// refresh still requires a valid fresh assertion -- no offline refresh.
	cfg, claims, now := sessionFixture()
	s := mustLogin(t, cfg, claims, now)
	if !CanResume(*s, now.Add(30*time.Minute)) {
		t.Fatal("established session must survive outage within TTL")
	}
	fresh := claims
	fresh.ObservedAt = time.Time{}
	if _, err := EvaluateRefresh(cfg, *s, fresh, now.Add(30*time.Minute), knownRoles()); !errors.Is(err, ErrSessionClaim) {
		t.Fatalf("offline refresh must fail closed: %v", err)
	}
}
