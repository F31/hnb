package tenantlabels

import (
	"errors"
	"strings"
	"testing"
)

func TestIsTenantNamespaceMatchesPolicyPattern(t *testing.T) {
	for _, name := range []string{"t-acme-w-prod", "t-tenant-a-w-ws-1", "t-0123456789-w-abcdef"} {
		if !IsTenantNamespace(name) {
			t.Fatalf("IsTenantNamespace(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"hnb-e2e", "hnb-target-1234", "t-acme", "acme-w-prod", "t-ACME-w-prod", "t--w-"} {
		if IsTenantNamespace(name) {
			t.Fatalf("IsTenantNamespace(%q) = true, want false", name)
		}
	}
}

func TestWithWorkloadLabelsValidatesAndPreservesBase(t *testing.T) {
	base := map[string]string{"hnb.io/workload": "demo"}
	got, err := WithWorkloadLabels(base, "tenant-a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[LabelTenantID] != "tenant-a" || got["hnb.io/workload"] != "demo" {
		t.Fatalf("labels = %#v", got)
	}
	if _, mutated := base[LabelTenantID]; mutated {
		t.Fatal("base map was mutated")
	}
	if _, err := WithWorkloadLabels(nil, ""); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("empty tenant error = %v", err)
	}
	if _, err := WithWorkloadLabels(nil, strings.Repeat("a", 64)); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("oversized tenant error = %v", err)
	}
	if _, err := WithWorkloadLabels(nil, "bad value"); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("whitespace tenant error = %v", err)
	}
}

func TestWithWorkloadLabelsRejectsConflictingTenant(t *testing.T) {
	base := map[string]string{LabelTenantID: "tenant-b"}
	if _, err := WithWorkloadLabels(base, "tenant-a"); !errors.Is(err, ErrConflictingLabel) {
		t.Fatalf("conflict error = %v", err)
	}
	got, err := WithWorkloadLabels(base, "tenant-b")
	if err != nil || got[LabelTenantID] != "tenant-b" {
		t.Fatalf("same value should pass: labels=%#v err=%v", got, err)
	}
}

func TestWithNamespaceLabelsRequiresTenantAndWorkspace(t *testing.T) {
	got, err := WithNamespaceLabels(map[string]string{"hnb.io/tenant": "legacy"}, "tenant-a", "ws-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[LabelTenantID] != "tenant-a" || got[LabelWorkspaceID] != "ws-1" || got["hnb.io/tenant"] != "legacy" {
		t.Fatalf("labels = %#v", got)
	}
	if _, err := WithNamespaceLabels(nil, "tenant-a", ""); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("empty workspace error = %v", err)
	}
	if _, err := WithNamespaceLabels(map[string]string{LabelWorkspaceID: "ws-2"}, "tenant-a", "ws-1"); !errors.Is(err, ErrConflictingLabel) {
		t.Fatalf("workspace conflict error = %v", err)
	}
}
