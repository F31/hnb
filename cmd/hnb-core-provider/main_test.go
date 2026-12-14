package main

import (
	"testing"

	"github.com/F31/hnb/pkg/providerruntime"
)

func TestRoleSet(t *testing.T) {
	roles := roleSet(" gateway,storage,unknown ")
	if !roles["gateway"] || !roles["storage"] || len(roles) != 2 {
		t.Fatalf("roles = %+v", roles)
	}
	if names := roleNames(roles); len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
	if len(roleSet("")) != 0 {
		t.Fatal("empty role set accepted")
	}
}

func TestBuildRoleSpecsDistinctIdentities(t *testing.T) {
	specs := buildRoleSpecs(map[string]bool{"network": true, "gateway": true, "storage": true})
	if len(specs) != 3 {
		t.Fatalf("specs = %d", len(specs))
	}
	seen := map[string]bool{}
	for _, s := range specs {
		if s.Identity == "" {
			t.Fatal("empty provider identity")
		}
		if seen[s.Identity] {
			t.Fatalf("duplicate provider identity %s", s.Identity)
		}
		seen[s.Identity] = true
		if s.Disabled {
			t.Fatalf("enabled role %s marked disabled", s.Role.Name())
		}
	}
}

func TestBuildRoleSpecsDisabledRoles(t *testing.T) {
	// Only gateway enabled: network/storage must be emitted as disabled so they
	// appear in the audit stream, not silently dropped.
	specs := buildRoleSpecs(map[string]bool{"gateway": true})
	byName := map[string]providerruntime.IsolationSpec{}
	for _, s := range specs {
		byName[s.Role.Name()] = s
	}
	if len(byName) != 3 {
		t.Fatalf("specs = %d, want all three roles emitted", len(byName))
	}
	if byName["gateway"].Disabled {
		t.Fatal("gateway should be enabled")
	}
	for _, name := range []string{"network", "storage"} {
		if !byName[name].Disabled {
			t.Fatalf("%s should be disabled", name)
		}
	}
}
