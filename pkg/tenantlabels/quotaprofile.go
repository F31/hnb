package tenantlabels

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The platform quota-profile catalog backs the hnb.cloud/quota-profile label
// required by the 4.5 quota admission policy (kyverno tenant-quota.yaml /
// OPA HnbTenantQuota). A profile is a named, closed set of ResourceQuota hard
// limits. There is no implicit default: callers must name a profile from the
// catalog, and empty or unknown names are rejected.
//
// The catalog is authored data, not a capacity certification. This package
// renders the desired ResourceQuota for a tenant namespace (RenderTenantQuota)
// but does not apply it to any cluster and does not evaluate admission
// policies; the pkg/network isolation paths call the Kubernetes API through a
// dynamic client and have only been exercised against a fake client.
//
// The catalog also exposes its numbers in the explicit TENANT-011 storage
// units (CPU millicores, memory MiB) via ResolveQuotaProfileLimits, and
// CheckCoreQuotaWithinProfile compares caller-supplied quota values in those
// units against the assigned profile (0 keeps its TENANT-011 meaning of
// "unlimited" and is not treated as exceeding the profile). The check is
// unit-explicit library code only: it is not wired into the apiserver
// namespace quota path because core.Quota persisted units and a schema
// version migration are still pending, and silently reinterpreting existing
// values is refused.
const (
	// QuotaProfileSmall is the smallest closed-set quota profile.
	QuotaProfileSmall = "small"
	// QuotaProfileStandard is the default-sized closed-set quota profile.
	QuotaProfileStandard = "standard"
	// QuotaProfileLarge is the largest closed-set quota profile.
	QuotaProfileLarge = "large"
)

// ResourceQuota hard keys every profile must declare. They mirror
// defaults.tenantQuotaHardKeys in docs/security/admission-policies.yaml and the
// Kyverno/OPA quota guards.
const (
	QuotaHardPods           = "pods"
	QuotaHardRequestsCPU    = "requests.cpu"
	QuotaHardRequestsMemory = "requests.memory"
	QuotaHardLimitsCPU      = "limits.cpu"
	QuotaHardLimitsMemory   = "limits.memory"
)

// QuotaProfile is a resolved quota profile with its ResourceQuota hard limits.
type QuotaProfile struct {
	Name       string
	HardLimits map[string]string
}

// ErrUnknownQuotaProfile is returned for an empty or non-catalog profile name.
var ErrUnknownQuotaProfile = errors.New("tenantlabels: unknown quota profile")

// QuotaHardKeys returns the ResourceQuota hard keys required in every profile.
func QuotaHardKeys() []string {
	return []string{
		QuotaHardPods,
		QuotaHardRequestsCPU,
		QuotaHardRequestsMemory,
		QuotaHardLimitsCPU,
		QuotaHardLimitsMemory,
	}
}

var quotaProfileCatalog = map[string]map[string]string{
	QuotaProfileSmall: {
		QuotaHardPods:           "10",
		QuotaHardRequestsCPU:    "2",
		QuotaHardRequestsMemory: "4Gi",
		QuotaHardLimitsCPU:      "4",
		QuotaHardLimitsMemory:   "8Gi",
	},
	QuotaProfileStandard: {
		QuotaHardPods:           "50",
		QuotaHardRequestsCPU:    "8",
		QuotaHardRequestsMemory: "16Gi",
		QuotaHardLimitsCPU:      "16",
		QuotaHardLimitsMemory:   "32Gi",
	},
	QuotaProfileLarge: {
		QuotaHardPods:           "200",
		QuotaHardRequestsCPU:    "32",
		QuotaHardRequestsMemory: "64Gi",
		QuotaHardLimitsCPU:      "64",
		QuotaHardLimitsMemory:   "128Gi",
	},
}

// QuotaProfileNames returns the closed catalog of profile names in sorted
// order.
func QuotaProfileNames() []string {
	names := make([]string, 0, len(quotaProfileCatalog))
	for name := range quotaProfileCatalog {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ResolveQuotaProfile returns the named profile from the closed catalog. An
// empty or unknown name fails closed with ErrUnknownQuotaProfile. The returned
// HardLimits map is a copy; mutating it cannot alter the catalog.
func ResolveQuotaProfile(name string) (QuotaProfile, error) {
	hard, ok := quotaProfileCatalog[name]
	if !ok {
		return QuotaProfile{}, fmt.Errorf("%w: %q", ErrUnknownQuotaProfile, name)
	}
	limits := make(map[string]string, len(hard))
	for key, value := range hard {
		limits[key] = value
	}
	return QuotaProfile{Name: name, HardLimits: limits}, nil
}

// WithQuotaProfile returns a copy of base with the assigned quota-profile
// label added. The profile must exist in the closed catalog; a different
// existing hnb.cloud/quota-profile label fails closed.
func WithQuotaProfile(base map[string]string, profile string) (map[string]string, error) {
	if _, err := ResolveQuotaProfile(profile); err != nil {
		return nil, err
	}
	return merge(base, map[string]string{LabelQuotaProfile: profile})
}

// WithTenantNamespaceLabels returns a copy of base with the tenant,
// workspace and quota-profile labels added. Every value is validated and an
// empty or unknown quota profile fails closed (there is no implicit default).
func WithTenantNamespaceLabels(base map[string]string, tenantID, workspaceID, quotaProfile string) (map[string]string, error) {
	withIdentity, err := WithNamespaceLabels(base, tenantID, workspaceID)
	if err != nil {
		return nil, err
	}
	return WithQuotaProfile(withIdentity, quotaProfile)
}

// TenantQuotaName is the deterministic name of the ResourceQuota object a
// tenant namespace carries for its assigned profile.
const TenantQuotaName = "hnb-tenant-quota"

// TenantQuota is the rendered, provider-neutral ResourceQuota for a tenant
// namespace: the object name, the labels written onto it and the five
// closed-catalog hard limits.
type TenantQuota struct {
	Name       string
	Labels     map[string]string
	HardLimits map[string]string
}

// RenderTenantQuota resolves the profile and returns the desired ResourceQuota
// for a tenant namespace. tenantID/workspaceID must be valid label values and
// quotaProfile must exist in the closed catalog; the namespace itself is not
// validated here. Labels always carry hnb.cloud/quota-profile so the rendered
// object matches the namespace it belongs to. The result is data only: it is
// not applied to any cluster and all maps are copies.
func RenderTenantQuota(tenantID, workspaceID, quotaProfile string) (TenantQuota, error) {
	labels, err := WithTenantNamespaceLabels(nil, tenantID, workspaceID, quotaProfile)
	if err != nil {
		return TenantQuota{}, err
	}
	profile, err := ResolveQuotaProfile(quotaProfile)
	if err != nil {
		return TenantQuota{}, err
	}
	return TenantQuota{
		Name:       TenantQuotaName,
		Labels:     labels,
		HardLimits: profile.HardLimits,
	}, nil
}

// QuotaProfileLimits is a resolved quota profile expressed in the explicit
// TENANT-011 storage units: CPU in millicores (1000m = 1 core), memory in
// MiB. Zero has the TENANT-011 meaning of "unlimited" (not "not allowed").
type QuotaProfileLimits struct {
	Name              string
	CPURequestsMillis int64
	CPULimitsMillis   int64
	MemoryRequestsMiB int64
	MemoryLimitsMiB   int64
}

// ErrQuotaExceedsProfile is returned when quota values in TENANT-011 units
// exceed the limits of the assigned closed-catalog profile.
var ErrQuotaExceedsProfile = errors.New("tenantlabels: quota exceeds assigned profile")

// ResolveQuotaProfileLimits parses the named profile from the closed catalog
// into explicit TENANT-011 units (CPU millicores, memory MiB). An empty or
// unknown profile fails closed with ErrUnknownQuotaProfile; a catalog value
// that cannot be parsed fails closed with ErrQuotaExceedsProfile so a bad
// table can never be treated as unlimited.
func ResolveQuotaProfileLimits(name string) (QuotaProfileLimits, error) {
	profile, err := ResolveQuotaProfile(name)
	if err != nil {
		return QuotaProfileLimits{}, err
	}
	parseCPU := func(key string) (int64, error) {
		raw := profile.HardLimits[key]
		cores, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || cores <= 0 {
			return 0, fmt.Errorf("%w: profile %q has invalid %s value %q", ErrQuotaExceedsProfile, name, key, raw)
		}
		return cores * 1000, nil
	}
	parseMemory := func(key string) (int64, error) {
		raw := profile.HardLimits[key]
		if !strings.HasSuffix(raw, "Gi") {
			return 0, fmt.Errorf("%w: profile %q has invalid %s value %q", ErrQuotaExceedsProfile, name, key, raw)
		}
		gib, err := strconv.ParseInt(strings.TrimSuffix(raw, "Gi"), 10, 64)
		if err != nil || gib <= 0 {
			return 0, fmt.Errorf("%w: profile %q has invalid %s value %q", ErrQuotaExceedsProfile, name, key, raw)
		}
		return gib * 1024, nil
	}
	reqCPU, err := parseCPU(QuotaHardRequestsCPU)
	if err != nil {
		return QuotaProfileLimits{}, err
	}
	limitCPU, err := parseCPU(QuotaHardLimitsCPU)
	if err != nil {
		return QuotaProfileLimits{}, err
	}
	reqMem, err := parseMemory(QuotaHardRequestsMemory)
	if err != nil {
		return QuotaProfileLimits{}, err
	}
	limitMem, err := parseMemory(QuotaHardLimitsMemory)
	if err != nil {
		return QuotaProfileLimits{}, err
	}
	return QuotaProfileLimits{
		Name:              profile.Name,
		CPURequestsMillis: reqCPU,
		CPULimitsMillis:   limitCPU,
		MemoryRequestsMiB: reqMem,
		MemoryLimitsMiB:   limitMem,
	}, nil
}

// CheckCoreQuotaWithinProfile compares quota values expressed in TENANT-011
// units (CPU millicores, memory MiB) against the assigned profile's request
// limits. A zero value keeps the TENANT-011 meaning of "unlimited" and is not
// treated as exceeding the profile (this mirrors the existing core.Quota
// comparison semantics); a negative value is rejected. The check is
// unit-explicit: callers must pass values already in millicores/MiB, and no
// implicit conversion is performed. On an empty or unknown profile it fails
// closed with ErrUnknownQuotaProfile; on an exceeded value it returns
// ErrQuotaExceedsProfile naming the field.
func CheckCoreQuotaWithinProfile(quotaProfile string, cpuMillis, memoryMiB int64) error {
	limits, err := ResolveQuotaProfileLimits(quotaProfile)
	if err != nil {
		return err
	}
	if cpuMillis < 0 || memoryMiB < 0 {
		return fmt.Errorf("%w: negative quota value is not allowed", ErrQuotaExceedsProfile)
	}
	if cpuMillis > 0 && cpuMillis > limits.CPURequestsMillis {
		return fmt.Errorf("%w: cpu %d millicores exceeds %q requests.cpu %d millicores", ErrQuotaExceedsProfile, cpuMillis, limits.Name, limits.CPURequestsMillis)
	}
	if memoryMiB > 0 && memoryMiB > limits.MemoryRequestsMiB {
		return fmt.Errorf("%w: memory %d MiB exceeds %q requests.memory %d MiB", ErrQuotaExceedsProfile, memoryMiB, limits.Name, limits.MemoryRequestsMiB)
	}
	return nil
}
