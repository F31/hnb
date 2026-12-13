package toolkit

import (
	"strings"
	"testing"
)

func managementFleetConfig(t *testing.T) *DeploymentConfig {
	t.Helper()
	cfg, err := DecodeConfig([]byte(validExistingConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Profile = ProfileManagementFleet
	return cfg
}

func TestManagementFleetAcceptsExternalBackings(t *testing.T) {
	cfg := managementFleetConfig(t)
	if problems := cfg.Validate(CurrentEvidence); len(problems) > 0 {
		t.Fatalf("external ManagementFleet rejected: %v", problems)
	}
}

func TestManagementFleetRejectsBundledBackings(t *testing.T) {
	cfg, err := DecodeConfig([]byte(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Profile = ProfileManagementFleet
	problems := cfg.Validate(CurrentEvidence)
	for _, want := range []string{
		"ManagementFleet requires infrastructure.postgresql.mode=external",
		"ManagementFleet requires infrastructure.nats.mode=external",
	} {
		if !containsSubstring(problems, want) {
			t.Fatalf("missing %q: %v", want, problems)
		}
	}
}

func TestManagementFleetRejectsMixedBackings(t *testing.T) {
	cfg, err := DecodeConfig([]byte(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Profile = ProfileManagementFleet
	cfg.Spec.Platform.Infrastructure.PostgreSQL = InfraBacking{
		Mode: "external", SecretRef: "tenant/external-pg",
	}
	problems := cfg.Validate(CurrentEvidence)
	if !containsSubstring(problems, "infrastructure.nats.mode=external") {
		t.Fatalf("mixed backings accepted: %v", problems)
	}
	if containsSubstring(problems, "infrastructure.postgresql.mode=external") {
		t.Fatalf("external PostgreSQL was reported as invalid: %v", problems)
	}
}

// A structurally complete install path is not an authorization to install.
// 9.1 completes the external-backing prerequisite; 9.6 still owns the missing
// real-cluster evidence for this profile.
func TestManagementFleetRemainsEvidenceBlocked(t *testing.T) {
	cfg := managementFleetConfig(t)
	problems := EvidenceGate(cfg, CurrentEvidence)
	if !containsSubstring(problems, "ManagementFleet") {
		t.Fatalf("ManagementFleet passed the evidence gate: %v", problems)
	}
	if !strings.Contains(strings.Join(problems, "; "), "external PG/NATS") {
		t.Fatalf("blocked reason is not the missing external PG/NATS evidence: %v", problems)
	}
}
