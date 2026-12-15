package iam

import (
	"errors"
	"testing"
)

func spiffeFixture() SPIFFEIdentityConfig {
	return SPIFFEIdentityConfig{
		TrustDomain: "hnb.local",
		Mode:        MTLSModeAuditOnly,
		AllowedPeers: []string{
			"spiffe://hnb.local/ns/hnb-system/sa/platform-api",
			"spiffe://hnb.local/ns/hnb-system/sa/apiserver",
		},
		NoPlaintextFallback: true,
	}
}

func spiffeErrorCode(t *testing.T, err error) string {
	t.Helper()
	var sie *SPIFFEIdentityError
	if !errors.As(err, &sie) {
		t.Fatalf("error %v is not a SPIFFEIdentityError", err)
	}
	return sie.Code
}

func TestValidateSPIFFEIdentityConfigAcceptsAuditOnlyAndEnforce(t *testing.T) {
	for _, mode := range []MTLSMode{MTLSModeAuditOnly, MTLSModeEnforce} {
		cfg := spiffeFixture()
		cfg.Mode = mode
		if err := ValidateSPIFFEIdentityConfig(cfg); err != nil {
			t.Fatalf("mode %s rejected: %v", mode, err)
		}
	}
}

func TestValidateSPIFFEIdentityConfigRejectsPlaintextFallback(t *testing.T) {
	cfg := spiffeFixture()
	cfg.NoPlaintextFallback = false
	err := ValidateSPIFFEIdentityConfig(cfg)
	if !errors.Is(err, ErrSPIFFEIdentityConfig) {
		t.Fatalf("err=%v, want ErrSPIFFEIdentityConfig", err)
	}
	if got := spiffeErrorCode(t, err); got != PeerReasonPlaintextFallback {
		t.Fatalf("code=%s, want %s", got, PeerReasonPlaintextFallback)
	}
}

func TestValidateSPIFFEIdentityConfigRejectsWildcardTrustDomain(t *testing.T) {
	cfg := spiffeFixture()
	cfg.TrustDomain = "*.hnb.local"
	if err := ValidateSPIFFEIdentityConfig(cfg); !errors.Is(err, ErrSPIFFEIdentityConfig) {
		t.Fatalf("err=%v, want ErrSPIFFEIdentityConfig", err)
	}
}

func TestValidateSPIFFEIdentityConfigRejectsUnknownModeAndDuplicatePeer(t *testing.T) {
	cfg := spiffeFixture()
	cfg.Mode = "disabled"
	if got := spiffeErrorCode(t, ValidateSPIFFEIdentityConfig(cfg)); got != PeerReasonUnknownState {
		t.Fatalf("code=%s, want %s", got, PeerReasonUnknownState)
	}

	cfg = spiffeFixture()
	cfg.AllowedPeers = append(cfg.AllowedPeers, cfg.AllowedPeers[0])
	if got := spiffeErrorCode(t, ValidateSPIFFEIdentityConfig(cfg)); got != "CONFIG_DUPLICATE_PEER" {
		t.Fatalf("code=%s, want CONFIG_DUPLICATE_PEER", got)
	}
}

func TestParseSPIFFEIdentityRejectsNonCanonicalForms(t *testing.T) {
	cases := map[string]struct {
		raw  string
		code string
	}{
		"empty":              {raw: "", code: PeerReasonMissing},
		"http-scheme":        {raw: "http://hnb.local/ns/hnb-system/sa/platform-api", code: PeerReasonMalformed},
		"query":              {raw: "spiffe://hnb.local/ns/hnb-system/sa/platform-api?x=1", code: PeerReasonMalformed},
		"wildcard-sa":        {raw: "spiffe://hnb.local/ns/hnb-system/sa/*", code: PeerReasonMalformed},
		"uppercase-domain":   {raw: "spiffe://HNB.local/ns/hnb-system/sa/platform-api", code: PeerReasonTrustDomain},
		"wrong-path-order":   {raw: "spiffe://hnb.local/sa/hnb-system/ns/platform-api", code: PeerReasonTrustDomain},
		"extra-path-segment": {raw: "spiffe://hnb.local/ns/hnb-system/sa/platform-api/extra", code: PeerReasonTrustDomain},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseSPIFFEIdentity("hnb.local", tc.raw)
			if got := spiffeErrorCode(t, err); got != tc.code {
				t.Fatalf("code=%s, want %s", got, tc.code)
			}
		})
	}
}

func TestEvaluateSPIFFEPeerAuditOnlyObservesFailures(t *testing.T) {
	cfg := spiffeFixture()
	for name, raw := range map[string]string{
		"missing":   "",
		"malformed": "http://hnb.local/ns/hnb-system/sa/platform-api",
		"unlisted":  "spiffe://hnb.local/ns/hnb-system/sa/tunnel-server",
	} {
		t.Run(name, func(t *testing.T) {
			got := EvaluateSPIFFEPeer(cfg, raw)
			if got.Outcome != PeerOutcomeObserved {
				t.Fatalf("outcome=%s, want observed", got.Outcome)
			}
			if got.ReasonCode == PeerReasonAllowed || got.ReasonCode == "" {
				t.Fatalf("unexpected reason code %q", got.ReasonCode)
			}
		})
	}
}

func TestEvaluateSPIFFEPeerEnforceDeniesFailures(t *testing.T) {
	cfg := spiffeFixture()
	cfg.Mode = MTLSModeEnforce
	for _, raw := range []string{"", "http://hnb.local/ns/hnb-system/sa/platform-api", "spiffe://hnb.local/ns/hnb-system/sa/tunnel-server"} {
		got := EvaluateSPIFFEPeer(cfg, raw)
		if got.Outcome != PeerOutcomeDeny {
			t.Fatalf("peer %q outcome=%s, want deny", raw, got.Outcome)
		}
	}
}

func TestEvaluateSPIFFEPeerAllowsOnlyExactPeer(t *testing.T) {
	cfg := spiffeFixture()
	for _, mode := range []MTLSMode{MTLSModeAuditOnly, MTLSModeEnforce} {
		cfg.Mode = mode
		got := EvaluateSPIFFEPeer(cfg, "spiffe://hnb.local/ns/hnb-system/sa/platform-api")
		if got.Outcome != PeerOutcomeAllow || got.ReasonCode != PeerReasonAllowed {
			t.Fatalf("mode=%s decision=%+v, want allow", mode, got)
		}
		if got.Identity == nil || got.Identity.ServiceAccount != "platform-api" {
			t.Fatalf("identity not parsed: %+v", got.Identity)
		}
	}
}

func TestEvaluateSPIFFEPeerDeniesOnInvalidConfigEvenInAuditMode(t *testing.T) {
	cfg := spiffeFixture()
	cfg.NoPlaintextFallback = false
	got := EvaluateSPIFFEPeer(cfg, "spiffe://hnb.local/ns/hnb-system/sa/platform-api")
	if got.Outcome != PeerOutcomeDeny || got.ReasonCode != PeerReasonConfigInvalid {
		t.Fatalf("decision=%+v, want deny/CONFIG_INVALID", got)
	}
}
