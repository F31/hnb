package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/F31/hnb/cmd/platform-api/internal/store"
	"github.com/F31/hnb/pkg/core"
)

func testManifest(id string, expiresAt time.Time) *store.ProviderManifest {
	manifest := &store.ProviderManifest{
		ProviderID:           id,
		Name:                 "Fixture",
		Version:              "1.0.0",
		ProtocolVersion:      "2.0.0",
		Actions:              []string{"import"},
		ConformanceLevel:     "production_ready",
		ConformanceExpiresAt: &expiresAt,
		ResourceRequirements: map[string]any{},
	}
	bindReport(manifest, expiresAt, ManifestDigest(manifest))
	return manifest
}

// ManifestDigest is the identity a freshly qualified manifest is signed over.
// The test signs after the base fields are set, so a later mutation is drift.
func ManifestDigest(m *store.ProviderManifest) string { return store.ManifestIdentityDigest(m) }

func bindReport(m *store.ProviderManifest, expiresAt time.Time, digest string) {
	signed := core.SignedConformanceReport{SignerID: "fixture", Report: core.ConformanceReport{
		ProviderID: m.ProviderID, ProviderVersion: m.Version, ManifestDigest: digest,
		MatrixVersion: "fixture-matrix", TargetKind: "KubernetesTarget", Action: "import",
		ExpiresAt: expiresAt,
	}}
	raw, _ := json.Marshal(signed)
	var asMap map[string]any
	_ = json.Unmarshal(raw, &asMap)
	m.ResourceRequirements["conformanceReport"] = asMap
}

func findingFor(report Report, providerID string) (Finding, bool) {
	for _, finding := range report.Findings {
		if finding.ProviderID == providerID {
			return finding, true
		}
	}
	return Finding{}, false
}

func TestAnalyzeRenewalStates(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	window := 7 * 24 * time.Hour
	cases := []struct {
		id    string
		name  string
		build func() *store.ProviderManifest
		want  string
	}{
		{"current", "current", func() *store.ProviderManifest { return testManifest("current", now.Add(30*24*time.Hour)) }, StateCurrent},
		{"due", "renewal due", func() *store.ProviderManifest { return testManifest("due", now.Add(2*24*time.Hour)) }, StateRenewalDue},
		{"expired", "expired", func() *store.ProviderManifest { return testManifest("expired", now.Add(-time.Second)) }, StateExpired},
		{"boundary", "expiry at now is expired", func() *store.ProviderManifest { return testManifest("boundary", now) }, StateExpired},
		{"edge", "window boundary is due", func() *store.ProviderManifest { return testManifest("edge", now.Add(window)) }, StateRenewalDue},
		{"unqualified", "no level is not qualified", func() *store.ProviderManifest {
			m := testManifest("unqualified", now.Add(2*24*time.Hour))
			m.ConformanceLevel = "none"
			return m
		}, StateCurrent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := Analyze([]*store.ProviderManifest{tc.build()}, now, window)
			finding, found := findingFor(report, tc.id)
			if tc.want == StateCurrent {
				if found {
					t.Fatalf("unexpected finding for current state: %+v", finding)
				}
				return
			}
			if !found {
				t.Fatalf("wanted state %q, no finding emitted", tc.want)
			}
			if finding.State != tc.want {
				t.Fatalf("state=%q want %q (%s)", finding.State, tc.want, finding.ReasonCode)
			}
		})
	}
}

func TestAnalyzeDetectsIdentityDriftBeforeExpiry(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	manifest := testManifest("drifted", now.Add(30*24*time.Hour))
	// A manifest rewrite that keeps the old conformance report is the dangerous
	// case: the plan-time evidence still exists but no longer covers this body.
	manifest.Version = "2.0.0"
	report := Analyze([]*store.ProviderManifest{manifest}, now, 7*24*time.Hour)
	finding, found := findingFor(report, "drifted")
	if !found || finding.State != StateDrift {
		t.Fatalf("identity drift must be reported as drift: %+v found=%v", finding, found)
	}
	if finding.ReasonCode != ReasonIdentityDrift {
		t.Fatalf("reason=%q want %q", finding.ReasonCode, ReasonIdentityDrift)
	}
}

func TestAnalyzeDriftFailsClosedOnUnreadableReport(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	manifest := testManifest("broken", now.Add(30*24*time.Hour))
	manifest.ResourceRequirements["conformanceReport"] = "not-a-report"
	report := Analyze([]*store.ProviderManifest{manifest}, now, 7*24*time.Hour)
	finding, found := findingFor(report, "broken")
	if !found || finding.State != StateDrift {
		t.Fatalf("unreadable report must fail closed as drift: %+v found=%v", finding, found)
	}
}

type fakeRenewalStore struct {
	ids        []string
	manifests  map[string]*store.ProviderManifest
	expired    []string
	expireErr  error
	listErr    error
	getErr     error
}

func (f *fakeRenewalStore) ListConformanceProviderIDs(context.Context) ([]string, error) {
	return f.ids, f.listErr
}
func (f *fakeRenewalStore) GetManifest(_ context.Context, id string) (*store.ProviderManifest, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	m, ok := f.manifests[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return m, nil
}
func (f *fakeRenewalStore) ExpireConformance(context.Context) ([]string, error) {
	return f.expired, f.expireErr
}

func TestSweepExpiresAndReports(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	manifest := testManifest("expired", now.Add(-time.Hour))
	st := &fakeRenewalStore{ids: []string{"expired"}, manifests: map[string]*store.ProviderManifest{"expired": manifest}, expired: []string{"expired"}}
	var got Report
	renewer := NewRenewer(st, time.Hour, 7*24*time.Hour, func(r Report) { got = r }, func() time.Time { return now })
	report, err := renewer.Sweep(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if finding, ok := findingFor(report, "expired"); !ok || finding.State != StateExpired {
		t.Fatalf("sweep missed expiry: %+v ok=%v", finding, ok)
	}
	if len(got.Findings) != len(report.Findings) {
		t.Fatalf("observer callback got %d findings, want %d", len(got.Findings), len(report.Findings))
	}
}

func TestSweepFailsClosedOnListError(t *testing.T) {
	st := &fakeRenewalStore{listErr: errors.New("db down")}
	renewer := NewRenewer(st, time.Hour, 7*24*time.Hour, func(Report) {
		t.Fatal("observer must not be called when the sweep cannot list providers")
	}, nil)
	if _, err := renewer.Sweep(context.Background()); err == nil {
		t.Fatal("list failure must surface, not silently report an empty set")
	}
}

func TestSweepSkipMissingManifestIsNotCurrent(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	st := &fakeRenewalStore{ids: []string{"ghost"}}
	renewer := NewRenewer(st, time.Hour, 7*24*time.Hour, nil, func() time.Time { return now })
	report, err := renewer.Sweep(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	finding, ok := findingFor(report, "ghost")
	if !ok || finding.State != StateDrift {
		t.Fatalf("a listed provider that cannot be read must be drift, not silently current: %+v ok=%v", finding, ok)
	}
}

func TestScheduleFromEnvFallsBackOnInvalidValues(t *testing.T) {
	values := map[string]string{}
	getenv := func(k string) string { return values[k] }
	interval, window := ScheduleFromEnv(getenv)
	if interval != DefaultRenewalInterval || window != DefaultRenewalWindow {
		t.Fatalf("defaults = %v / %v", interval, window)
	}
	values["HNB_CONFORMANCE_RENEWAL_INTERVAL"] = "garbage"
	values["HNB_CONFORMANCE_RENEWAL_WINDOW"] = "-1h"
	interval, window = ScheduleFromEnv(getenv)
	if interval != DefaultRenewalInterval || window != DefaultRenewalWindow {
		t.Fatalf("invalid overrides must fall back, got %v / %v", interval, window)
	}
	values["HNB_CONFORMANCE_RENEWAL_INTERVAL"] = "1m"
	values["HNB_CONFORMANCE_RENEWAL_WINDOW"] = "48h"
	interval, window = ScheduleFromEnv(getenv)
	if interval != time.Minute || window != 48*time.Hour {
		t.Fatalf("valid overrides = %v / %v", interval, window)
	}
}
