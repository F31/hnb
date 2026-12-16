package tenantlabels

import (
	"errors"
	"sort"
	"testing"
)

func TestQuotaProfileCatalogIsClosedAndSorted(t *testing.T) {
	names := QuotaProfileNames()
	want := []string{QuotaProfileLarge, QuotaProfileSmall, QuotaProfileStandard}
	sort.Strings(want)
	if len(names) != len(want) {
		t.Fatalf("profile names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("profile names = %v, want %v", names, want)
		}
	}
}

func TestResolveQuotaProfileRequiresCatalogEntry(t *testing.T) {
	for _, name := range QuotaProfileNames() {
		profile, err := ResolveQuotaProfile(name)
		if err != nil {
			t.Fatalf("ResolveQuotaProfile(%q): %v", name, err)
		}
		if profile.Name != name {
			t.Fatalf("profile name = %q, want %q", profile.Name, name)
		}
		for _, key := range QuotaHardKeys() {
			value, ok := profile.HardLimits[key]
			if !ok || value == "" {
				t.Fatalf("profile %q missing hard key %q: %#v", name, key, profile.HardLimits)
			}
		}
		if len(profile.HardLimits) != len(QuotaHardKeys()) {
			t.Fatalf("profile %q has unexpected hard keys: %#v", name, profile.HardLimits)
		}
	}
	for _, bad := range []string{"", " ", "gigantic", "Standard", "standard "} {
		if _, err := ResolveQuotaProfile(bad); !errors.Is(err, ErrUnknownQuotaProfile) {
			t.Fatalf("ResolveQuotaProfile(%q) error = %v, want ErrUnknownQuotaProfile", bad, err)
		}
	}
}

func TestResolveQuotaProfileReturnsCopy(t *testing.T) {
	profile, err := ResolveQuotaProfile(QuotaProfileSmall)
	if err != nil {
		t.Fatalf("ResolveQuotaProfile: %v", err)
	}
	profile.HardLimits[QuotaHardPods] = "9999"
	again, err := ResolveQuotaProfile(QuotaProfileSmall)
	if err != nil {
		t.Fatalf("ResolveQuotaProfile: %v", err)
	}
	if again.HardLimits[QuotaHardPods] == "9999" {
		t.Fatalf("catalog was mutated through returned map: %#v", again.HardLimits)
	}
}

func TestWithQuotaProfileValidatesAndRejectsConflicts(t *testing.T) {
	base := map[string]string{"existing": "keep"}
	got, err := WithQuotaProfile(base, QuotaProfileLarge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[LabelQuotaProfile] != QuotaProfileLarge || got["existing"] != "keep" {
		t.Fatalf("labels = %#v", got)
	}
	if _, mutated := base[LabelQuotaProfile]; mutated {
		t.Fatal("base map was mutated")
	}
	if _, err := WithQuotaProfile(nil, ""); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("empty profile error = %v", err)
	}
	if _, err := WithQuotaProfile(nil, "gigantic"); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("unknown profile error = %v", err)
	}
	same, err := WithQuotaProfile(map[string]string{LabelQuotaProfile: QuotaProfileLarge}, QuotaProfileLarge)
	if err != nil || same[LabelQuotaProfile] != QuotaProfileLarge {
		t.Fatalf("same profile should pass: labels=%#v err=%v", same, err)
	}
	if _, err := WithQuotaProfile(map[string]string{LabelQuotaProfile: QuotaProfileLarge}, QuotaProfileSmall); !errors.Is(err, ErrConflictingLabel) {
		t.Fatalf("profile conflict error = %v, want ErrConflictingLabel", err)
	}
}

func TestWithTenantNamespaceLabelsRequiresAllThreeValues(t *testing.T) {
	got, err := WithTenantNamespaceLabels(map[string]string{"hnb.io/tenant": "legacy"}, "tenant-a", "ws-1", QuotaProfileStandard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[LabelTenantID] != "tenant-a" || got[LabelWorkspaceID] != "ws-1" || got[LabelQuotaProfile] != QuotaProfileStandard {
		t.Fatalf("labels = %#v", got)
	}
	if _, err := WithTenantNamespaceLabels(nil, "tenant-a", "ws-1", ""); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("empty profile error = %v", err)
	}
	if _, err := WithTenantNamespaceLabels(nil, "", "ws-1", QuotaProfileStandard); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("empty tenant error = %v", err)
	}
	if _, err := WithTenantNamespaceLabels(map[string]string{LabelTenantID: "tenant-b"}, "tenant-a", "ws-1", QuotaProfileStandard); !errors.Is(err, ErrConflictingLabel) {
		t.Fatalf("tenant conflict error = %v", err)
	}
}

func TestRenderTenantQuotaMatchesClosedProfile(t *testing.T) {
	quota, err := RenderTenantQuota("tenant-a", "ws-1", QuotaProfileStandard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if TenantQuotaName != "hnb-tenant-quota" || quota.Name != TenantQuotaName {
		t.Fatalf("quota name = %q (const %q)", quota.Name, TenantQuotaName)
	}
	if quota.Labels[LabelTenantID] != "tenant-a" ||
		quota.Labels[LabelWorkspaceID] != "ws-1" ||
		quota.Labels[LabelQuotaProfile] != QuotaProfileStandard {
		t.Fatalf("quota labels = %#v", quota.Labels)
	}
	want := map[string]string{
		QuotaHardPods:           "50",
		QuotaHardRequestsCPU:    "8",
		QuotaHardRequestsMemory: "16Gi",
		QuotaHardLimitsCPU:      "16",
		QuotaHardLimitsMemory:   "32Gi",
	}
	if len(quota.HardLimits) != len(want) {
		t.Fatalf("hard limits = %#v", quota.HardLimits)
	}
	for key, value := range want {
		if quota.HardLimits[key] != value {
			t.Fatalf("hard limit %s = %q, want %q", key, quota.HardLimits[key], value)
		}
	}
	quota.HardLimits[QuotaHardPods] = "9999"
	again, err := RenderTenantQuota("tenant-a", "ws-1", QuotaProfileStandard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if again.HardLimits[QuotaHardPods] == "9999" || quota.Labels[LabelQuotaProfile] != QuotaProfileStandard {
		t.Fatalf("rendered quota was mutable: %#v", again)
	}
}

func TestRenderTenantQuotaRequiresValidIdentityAndProfile(t *testing.T) {
	if _, err := RenderTenantQuota("tenant-a", "ws-1", ""); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("empty profile error = %v, want ErrUnknownQuotaProfile", err)
	}
	if _, err := RenderTenantQuota("tenant-a", "ws-1", "gigantic"); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("unknown profile error = %v, want ErrUnknownQuotaProfile", err)
	}
	if _, err := RenderTenantQuota("", "ws-1", QuotaProfileSmall); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("empty tenant error = %v, want ErrInvalidLabelValue", err)
	}
	if _, err := RenderTenantQuota("tenant-a", "bad value", QuotaProfileSmall); !errors.Is(err, ErrInvalidLabelValue) {
		t.Fatalf("bad workspace error = %v, want ErrInvalidLabelValue", err)
	}
}

func TestResolveQuotaProfileLimitsExplicitUnits(t *testing.T) {
	want := map[string]QuotaProfileLimits{
		QuotaProfileSmall: {
			Name: QuotaProfileSmall, CPURequestsMillis: 2000, CPULimitsMillis: 4000,
			MemoryRequestsMiB: 4096, MemoryLimitsMiB: 8192,
		},
		QuotaProfileStandard: {
			Name: QuotaProfileStandard, CPURequestsMillis: 8000, CPULimitsMillis: 16000,
			MemoryRequestsMiB: 16384, MemoryLimitsMiB: 32768,
		},
		QuotaProfileLarge: {
			Name: QuotaProfileLarge, CPURequestsMillis: 32000, CPULimitsMillis: 64000,
			MemoryRequestsMiB: 65536, MemoryLimitsMiB: 131072,
		},
	}
	for name, expected := range want {
		got, err := ResolveQuotaProfileLimits(name)
		if err != nil {
			t.Fatalf("ResolveQuotaProfileLimits(%q): %v", name, err)
		}
		if got != expected {
			t.Fatalf("ResolveQuotaProfileLimits(%q) = %+v, want %+v", name, got, expected)
		}
	}
	for _, bad := range []string{"", " ", "Standard", "gigantic"} {
		if _, err := ResolveQuotaProfileLimits(bad); !errors.Is(err, ErrUnknownQuotaProfile) {
			t.Fatalf("ResolveQuotaProfileLimits(%q) error = %v, want ErrUnknownQuotaProfile", bad, err)
		}
	}
}

func TestCheckCoreQuotaWithinProfileFailsClosed(t *testing.T) {
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, 0, 0); err != nil {
		t.Fatalf("zero quota must keep TENANT-011 unlimited meaning: %v", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, 2000, 4096); err != nil {
		t.Fatalf("quota at the small request limits: %v", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileStandard, 8000, 16384); err != nil {
		t.Fatalf("quota at the standard request limits: %v", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileLarge, 32000, 65536); err != nil {
		t.Fatalf("quota at the large request limits: %v", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, 2001, 0); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("cpu over small error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, 0, 4097); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("memory over small error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileStandard, 8001, 16385); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("over standard error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileLarge, 32001, 65537); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("over large error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, -1, 0); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("negative cpu error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile(QuotaProfileSmall, 0, -1); !errors.Is(err, ErrQuotaExceedsProfile) {
		t.Fatalf("negative memory error = %v, want ErrQuotaExceedsProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile("", 0, 0); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("empty profile error = %v, want ErrUnknownQuotaProfile", err)
	}
	if err := CheckCoreQuotaWithinProfile("gigantic", 1, 1); !errors.Is(err, ErrUnknownQuotaProfile) {
		t.Fatalf("unknown profile error = %v, want ErrUnknownQuotaProfile", err)
	}
}
