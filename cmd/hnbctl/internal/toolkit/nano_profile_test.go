package toolkit

import "testing"

func nanoConfig(t *testing.T) *DeploymentConfig {
	t.Helper()
	cfg, err := DecodeConfig([]byte(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Profile = ProfileNano
	return cfg
}

func TestNanoAcceptsBundledBackings(t *testing.T) {
	if problems := nanoConfig(t).Validate(CurrentEvidence); len(problems) > 0 {
		t.Fatalf("bundled Nano rejected: %v", problems)
	}
}

func TestNanoRejectsExternalBackings(t *testing.T) {
	cfg, err := DecodeConfig([]byte(validExistingConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Profile = ProfileNano
	problems := cfg.Validate(CurrentEvidence)
	for _, want := range []string{
		"Nano requires infrastructure.postgresql.mode=bundled",
		"Nano requires infrastructure.nats.mode=bundled",
	} {
		if !containsSubstring(problems, want) {
			t.Fatalf("missing %q: %v", want, problems)
		}
	}
}

// Nano is a capability reduction, not a smaller complete platform: every
// dropped capability must be absent from the vector, and the only promoted
// direction is Nano -> Minimal.
func TestNanoShapeIsASubsetOfMinimal(t *testing.T) {
	shapes := ProfileShapeData()
	nano, minimal := shapes[ProfileNano], shapes[ProfileMinimal]
	if nano.Level >= minimal.Level {
		t.Fatalf("Nano level %d must sit below Minimal %d", nano.Level, minimal.Level)
	}
	if problems := minimal.SupersetOf(nano); len(problems) != 0 {
		t.Fatalf("Minimal must be a superset of Nano: %v", problems)
	}
	if problems := nano.SupersetOf(minimal); len(problems) == 0 {
		t.Fatal("Nano must not be a capability superset of Minimal")
	}
	for _, component := range []string{
		"alert-manager", "app-market", "cluster-router", "extension-controller",
		"hnb-core-provider", "network-registry", "plugin-worker", "portal",
	} {
		if nano.Components[component] != 0 {
			t.Fatalf("Nano must not run %s", component)
		}
	}
	for _, capability := range nano.Capabilities {
		switch capability {
		case "portal", "market", "extension", "plugins", "alerts", "routing", "gateway", "cni", "network-registry":
			t.Fatalf("Nano must not claim capability %s", capability)
		}
	}
	if nano.Storage["postgresql"].SizeGi != 1 || nano.Storage["nats"].SizeGi != 1 {
		t.Fatalf("Nano storage must be the smallest bundled footprint: %+v", nano.Storage)
	}
	if nano.Backings != BackingBundled || nano.HA.IndependentDomains != 1 || nano.HA.Quorum != 1 {
		t.Fatalf("Nano must stay single-node bundled: %+v", nano.HA)
	}
}

// The Chart overlay is the source of truth for the vector. Every component the
// shape drops must be disabled explicitly, so a chart default cannot re-enable
// it behind the gate's back.
func TestNanoOverlayMatchesShape(t *testing.T) {
	doc := readOverlay(t, "nano.yaml")
	spec := ProfileShapeData()[ProfileNano]
	for name, want := range spec.Components {
		replicas, enabled, ok := overlayComponent(doc, name)
		if !ok || !enabled || replicas != want {
			t.Fatalf("nano overlay %s: enabled=%v replicas=%d want %d", name, enabled, replicas, want)
		}
	}
	for _, name := range []string{
		"alert-manager", "app-market", "backup-worker", "cluster-router",
		"edge-provider", "extension-controller", "gslb-controller",
		"hnb-core-provider", "karmada-provider", "network-registry",
		"plugin-worker", "portal", "projection-controller",
	} {
		if _, enabled, ok := overlayComponent(doc, name); !ok || enabled {
			t.Fatalf("nano overlay must disable %s", name)
		}
	}
	global, _ := doc["global"].(map[string]any)
	if global["backings"] != BackingBundled || global["topology"] != "single-node" {
		t.Fatalf("nano global block = %v", global)
	}
}

func TestNanoRemainsEvidenceBlocked(t *testing.T) {
	cfg := nanoConfig(t)
	problems := EvidenceGate(cfg, CurrentEvidence)
	if !containsSubstring(problems, "Nano") {
		t.Fatalf("Nano passed the evidence gate: %v", problems)
	}
}
