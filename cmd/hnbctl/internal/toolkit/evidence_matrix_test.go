package toolkit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The capability matrix promotes a profile/route/version along several
// dimensions at once — OS, kernel, architecture, Kubernetes version, CNI,
// profile, data-plane backing, route, artifact mode and upgrade path. Each
// dimension is certified independently, and every one of them has leaked at
// least once: an external backing certified by association, a report path that
// could not be opened, a route certified without OS-level evidence. These tests
// pin one positive and one negative control per dimension against the matrix
// hnbctl actually ships, so a future edit cannot widen a claim silently.

const repoRootFromToolkit = "../../../.."

var evidenceReportPath = regexp.MustCompile(`docs/acceptance/reports/[A-Za-z0-9._-]+\.md`)

var allBackings = []string{BackingBundled, BackingInClusterHA, BackingExternal}

func requiredReport(t *testing.T, where, text string) string {
	t.Helper()
	rel := evidenceReportPath.FindString(text)
	if rel == "" {
		t.Fatalf("%s cites no report path; a claim without a readable source is not evidence", where)
	}
	absolute := filepath.Join(repoRootFromToolkit, filepath.FromSlash(rel))
	info, err := os.Stat(absolute)
	if err != nil {
		t.Fatalf("%s cites %q but it does not resolve from the repository root: %v", where, rel, err)
	}
	if info.Size() == 0 {
		t.Fatalf("%s cites %q but the report is empty", where, rel)
	}
	return rel
}

// Dimension: OS + kernel + distribution. An adaptation is bound to one exact
// triple; a neighbouring kernel on the same OS is not inherited evidence.
func TestEvidenceMatrixOSAdaptationIsExactTriple(t *testing.T) {
	ev := CurrentEvidence
	for _, a := range ev.OSAdaptations {
		if a.Status != "certified" {
			continue
		}
		requiredReport(t, "OS adaptation "+a.OS+"/"+a.Distribution, a.Report)
		if a.Arch == "" || a.Kernel == "" || a.Route == "" || a.Distribution == "" {
			t.Fatalf("certified OS adaptation %s is missing route/arch/kernel/distribution", a.OS)
		}
	}
	if !ev.ObservedOSKernelSupported("ubuntu-24.04", "6.8.0-31-generic", "amd64") {
		t.Fatal("certified ubuntu-24.04 triple must be supported")
	}
	if ev.ObservedOSKernelSupported("ubuntu-24.04", "6.8.0-32-generic", "amd64") {
		t.Fatal("a different kernel on the same OS must not inherit certification")
	}
	if ev.ObservedOSKernelSupported("ubuntu-24.04", "6.8.0-31-generic", "arm64") {
		t.Fatal("a different architecture must not inherit certification")
	}
	if ev.ObservedOSKernelSupported("ubuntu-22.04", "6.8.0-31-generic", "amd64") {
		t.Fatal("an uncertified OS must not match an adaptation")
	}
}

// Dimension: architecture. Only certified architectures may gate a provision
// route, and an empty list certifies nothing.
func TestEvidenceGateRefusesUncertifiedArchitecture(t *testing.T) {
	cfg := gateFixture(ProfileMinimal, ModeBootstrap, StrategyProvision)
	if problems := EvidenceGate(cfg, CurrentEvidence); contains(problems, "certified architecture") {
		t.Fatalf("amd64 must satisfy the architecture gate: %v", problems)
	}
	arm := &EvidenceMatrix{Version: "x", CertifiedArch: []string{"arm64"},
		Profiles: []EvidenceProfile{{Name: string(ProfileMinimal), Status: "certified"}},
		Routes:   []EvidenceProfile{{Name: string(ModeBootstrap), Status: "certified"}}}
	if problems := EvidenceGate(cfg, arm); !contains(problems, "certified architecture") {
		t.Fatalf("arm64-only matrix must refuse a provision route: %v", problems)
	}
}

// Dimension: Kubernetes version. Exact match only, and every certified version
// must cite a resolvable report.
func TestEvidenceMatrixKubernetesVersionIsExact(t *testing.T) {
	ev := CurrentEvidence
	for _, k := range ev.Kubernetes {
		if k.Status != "certified" {
			continue
		}
		requiredReport(t, "Kubernetes "+k.Version, k.Report)
	}
	if !ev.VersionCertified("1.36.5") || !ev.VersionCertified("1.36.6") {
		t.Fatal("certified Kubernetes versions must be certified")
	}
	if ev.VersionCertified("1.36.3") || ev.VersionCertified("1.35") || ev.VersionCertified("") {
		t.Fatal("an uncertified or unpinned Kubernetes version must not match")
	}
}

// Dimension: CNI. The version is only meaningful with its plugin name, and the
// report reference must resolve as a path (it carried a " (cilium)" suffix for
// a while, which made the citation unopenable).
func TestEvidenceMatrixCNIIsPluginBound(t *testing.T) {
	ev := CurrentEvidence
	for _, c := range ev.CNI {
		if c.Status != "certified" {
			continue
		}
		if c.Plugin == "" {
			t.Fatalf("certified CNI %s has no plugin name", c.Version)
		}
		requiredReport(t, "CNI "+c.Plugin+"/"+c.Version, c.Report)
	}
	if !ev.CNICertified("cilium", "1.20.1") {
		t.Fatal("certified cilium pin must be certified")
	}
	if ev.CNICertified("calico", "1.20.1") {
		t.Fatal("a different plugin must not inherit a version's certification")
	}
	if ev.CNICertified("cilium", "1.20.0") {
		t.Fatal("a different version must not inherit the plugin's certification")
	}
}

// Dimension: profile × data-plane backing. The cross product is the promoted
// surface: a profile certified for one backing must not pass for another.
func TestEvidenceMatrixBackingCrossProductIsExact(t *testing.T) {
	ev := CurrentEvidence
	if len(ev.Profiles) == 0 {
		t.Fatal("the evidence matrix has no profiles")
	}
	for _, profile := range ev.Profiles {
		declared, ok := ev.ProfileBackings(Profile(profile.Name))
		if !ok {
			t.Fatalf("ProfileBackings did not report %s", profile.Name)
		}
		for _, backing := range allBackings {
			want := profile.Status == "certified" && (len(declared) == 0 || containsStr(declared, backing))
			if got := ev.ProfileCertifiedFor(Profile(profile.Name), backing); got != want {
				t.Fatalf("%s/%s certified=%v, want %v (declared backings %v)", profile.Name, backing, got, want, declared)
			}
		}
		if profile.Status == "certified" {
			requiredReport(t, "profile "+profile.Name, strings.Join(profile.Reasons, " "))
		}
	}
	if !ev.ProfileCertifiedFor(ProfileLiteHA, BackingInClusterHA) {
		t.Fatal("LiteHA/in-cluster-ha must stay certified")
	}
	if ev.ProfileCertifiedFor(ProfileLiteHA, BackingBundled) {
		t.Fatal("LiteHA/bundled has no evidence and must be refused")
	}
	if ev.ProfileCertifiedFor(ProfileLiteHA, BackingExternal) {
		t.Fatal("LiteHA/external has no failover report and must be refused")
	}
}

// Dimension: route. A certified route must be anchored in a certified OS
// adaptation for that route; a blocked route must say why and must be refused.
func TestEvidenceMatrixRouteIsAnchoredInOSAdaptation(t *testing.T) {
	ev := CurrentEvidence
	for _, route := range ev.Routes {
		if route.Status != "certified" {
			continue
		}
		anchored := false
		for _, a := range ev.OSAdaptations {
			if a.Route == route.Name && a.Status == "certified" {
				anchored = true
			}
		}
		if !anchored {
			t.Fatalf("route %s is certified without a certified OS adaptation for it", route.Name)
		}
	}
	for _, route := range ev.Routes {
		if route.Status == "blocked" && len(route.Reasons) == 0 {
			t.Fatalf("blocked route %s has no reason recorded", route.Name)
		}
	}
	blocked := gateFixture(ProfileMinimal, ModeBootstrap, StrategyProvision)
	if problems := EvidenceGate(blocked, CurrentEvidence); !contains(problems, "route bootstrap") {
		t.Fatalf("bootstrap route must be refused: %v", problems)
	}
}

// Dimension: artifact mode. An offline delivery is not certified until the
// dependency closure and no-public-network E2E exist, and that gate must not be
// bypassed by a certified profile and route.
func TestEvidenceGateRefusesOfflineUntilClosure(t *testing.T) {
	if CurrentEvidence.OfflineReady {
		t.Fatal("offline delivery is still BLOCKED (7.2/7.3); flip this only with the closure report")
	}
	cfg := gateFixture(ProfileMinimal, ModeExisting, StrategyExisting)
	cfg.Spec.Artifacts.Mode = ArtifactsOffline
	problems := EvidenceGate(cfg, CurrentEvidence)
	if !contains(problems, "offline delivery") {
		t.Fatalf("offline mode must be refused without closure evidence: %v", problems)
	}
	cfg.Spec.Artifacts.Mode = ArtifactsOnline
	if problems := EvidenceGate(cfg, CurrentEvidence); len(problems) != 0 {
		t.Fatalf("certified Minimal/existing/online must pass: %v", problems)
	}
}

// Dimension: profile upgrade path. A path may only be certified for a backing
// the target profile is itself certified for, and blocked paths stay blocked.
func TestEvidenceMatrixUpgradePathsRespectTargetCoverage(t *testing.T) {
	ev := CurrentEvidence
	for _, path := range ev.ProfilePaths {
		if path.Status != "certified" {
			if len(path.Reasons) == 0 && path.Report == "" {
				t.Fatalf("blocked path %s->%s has neither reason nor report", path.From, path.To)
			}
			continue
		}
		requiredReport(t, "upgrade path "+path.From+"->"+path.To, path.Report+strings.Join(path.Reasons, " "))
		for _, backing := range path.Backings {
			if !ev.ProfileCertifiedFor(Profile(path.To), backing) {
				t.Fatalf("path %s->%s is certified for %s but the target profile is not", path.From, path.To, backing)
			}
		}
		if !ev.UpgradePathCertifiedFor(ProfileMinimal, ProfileLiteHA, BackingInClusterHA) {
			t.Fatal("Minimal->LiteHA/in-cluster-ha must stay certified")
		}
		if ev.UpgradePathCertifiedFor(ProfileMinimal, ProfileLiteHA, BackingExternal) {
			t.Fatal("Minimal->LiteHA/external has no report and must be refused")
		}
	}
}

// The shipped default backing of every profile has to be the backing its own
// evidence covers; otherwise EvidenceGate would refuse the default install.
func TestEvidenceGateAcceptsEachProfileAlongItsOwnDefaultBacking(t *testing.T) {
	for _, profile := range CurrentEvidence.Profiles {
		shape, ok := ProfileShape(Profile(profile.Name))
		if !ok {
			t.Fatalf("profile %s has no shape", profile.Name)
		}
		cfg := gateFixture(Profile(profile.Name), ModeExisting, StrategyExisting)
		problems := EvidenceGate(cfg, CurrentEvidence)
		if profile.Status == "certified" {
			if len(problems) != 0 {
				t.Fatalf("certified profile %s must pass its default install gate: %v", profile.Name, problems)
			}
			continue
		}
		if !contains(problems, "profile "+profile.Name) {
			t.Fatalf("blocked profile %s must be refused, got %v", profile.Name, problems)
		}
		if shape.Backings != "" && !contains(problems, "backing "+shape.Backings) {
			t.Fatalf("refusal for %s must name the backing it was judged against: %v", profile.Name, problems)
		}
	}
}

func gateFixture(profile Profile, mode Mode, strategy Strategy) *DeploymentConfig {
	cfg := &DeploymentConfig{}
	cfg.Spec.Profile = profile
	cfg.Spec.Mode = mode
	cfg.Spec.Cluster.Strategy = strategy
	cfg.Spec.Artifacts.Mode = ArtifactsOnline
	return cfg
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if strings.Contains(item, want) {
			return true
		}
	}
	return false
}
