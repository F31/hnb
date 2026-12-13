// Package conformance turns the provider conformance rows into an automated
// renewal signal. Before this existed the platform checked expiry only while
// planning, so an expired qualification stayed marked production_ready in the
// database, nobody was told to rerun the runner, and a manifest rewrite could
// keep the old report attached indefinitely. None of those are fail-open at
// plan time, but all of them are silent operationally.
package conformance

import (
	"context"
	"log"
	"time"

	"github.com/F31/hnb/cmd/platform-api/internal/store"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	// StateCurrent is the healthy state. It emits no finding, but is published
	// as a zero-valued metric so a provider disappearing from the sweep is
	// distinguishable from a provider that is genuinely current.
	StateCurrent    = "current"
	StateRenewalDue = "renewal_due"
	StateExpired    = "expired"
	StateDrift      = "drift"

	ReasonRenewalDue   = "CONFORMANCE_RENEWAL_DUE"
	ReasonExpired      = "CONFORMANCE_EXPIRED"
	ReasonIdentityDrift = "CONFORMANCE_IDENTITY_DRIFT"

	// DefaultRenewalInterval is how often the sweeper observes qualification.
	DefaultRenewalInterval = 5 * time.Minute
	// DefaultRenewalWindow is how far ahead of expiry a provider enters the
	// renewal-due state. A conformance report can be valid at most 30 days, so
	// seven days leaves time to rerun the trusted runner before it lapses.
	DefaultRenewalWindow = 7 * 24 * time.Hour
)

// ScheduleFromEnv reads the renewal interval and window. Invalid values fall
// back to the defaults rather than disabling the sweep: a typo in an operator
// override must not silently remove the expiry/downgrade automation.
func ScheduleFromEnv(getenv func(string) string) (interval, window time.Duration) {
	interval, window = DefaultRenewalInterval, DefaultRenewalWindow
	if getenv == nil {
		return
	}
	if value := getenv("HNB_CONFORMANCE_RENEWAL_INTERVAL"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			interval = parsed
		} else {
			log.Printf("[conformance-renewal] invalid HNB_CONFORMANCE_RENEWAL_INTERVAL %q, using default", value)
		}
	}
	if value := getenv("HNB_CONFORMANCE_RENEWAL_WINDOW"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			window = parsed
		} else {
			log.Printf("[conformance-renewal] invalid HNB_CONFORMANCE_RENEWAL_WINDOW %q, using default", value)
		}
	}
	return
}

// Finding is an operator-actionable conformance state. State is one of the
// non-current states above; ReasonCode is stable for alert routing.
type Finding struct {
	ProviderID string
	State      string
	ReasonCode string
	Detail     string
	ExpiresAt  *time.Time
}

// ProviderState is the observed state of every listed provider, including
// current ones. It is what the metrics publish so the absence of a series
// never has to be interpreted as health.
type ProviderState struct {
	ProviderID string
	State      string
	ExpiresAt  *time.Time
}

type Report struct {
	Findings []Finding
	States   []ProviderState
}

// Store is the narrow data-access surface used by the sweeper. It deliberately
// excludes SaveManifest: renewal observes qualification, it never promotes one.
type Store interface {
	ListConformanceProviderIDs(context.Context) ([]string, error)
	GetManifest(context.Context, string) (*store.ProviderManifest, error)
	ExpireConformance(context.Context) ([]string, error)
}

// Analyze classifies providers without touching the database. Drift outranks
// expiry: a report bound to a different manifest body is a more serious claim
// than a merely stale one. A provider whose level is not production_ready is
// unqualified already and needs no renewal alert.
func Analyze(manifests []*store.ProviderManifest, now time.Time, renewalWindow time.Duration) Report {
	report := Report{}
	for _, manifest := range manifests {
		if manifest == nil {
			continue
		}
		state := ProviderState{ProviderID: manifest.ProviderID, State: StateCurrent, ExpiresAt: manifest.ConformanceExpiresAt}
		if manifest.ConformanceLevel == "production_ready" {
			switch {
			case !store.ConformanceReportMatches(manifest):
				state.State = StateDrift
				report.Findings = append(report.Findings, Finding{
					ProviderID: manifest.ProviderID, State: StateDrift,
					ReasonCode: ReasonIdentityDrift,
					Detail:     "conformance report is missing, unreadable, or bound to a different manifest identity",
					ExpiresAt:  manifest.ConformanceExpiresAt,
				})
			case manifest.ConformanceExpiresAt == nil || !now.Before(manifest.ConformanceExpiresAt.UTC()):
				state.State = StateExpired
				report.Findings = append(report.Findings, Finding{
					ProviderID: manifest.ProviderID, State: StateExpired,
					ReasonCode: ReasonExpired,
					Detail:     "conformance qualification has expired; rerun the trusted runner and re-register",
					ExpiresAt:  manifest.ConformanceExpiresAt,
				})
			case !manifest.ConformanceExpiresAt.After(now.Add(renewalWindow)):
				state.State = StateRenewalDue
				report.Findings = append(report.Findings, Finding{
					ProviderID: manifest.ProviderID, State: StateRenewalDue,
					ReasonCode: ReasonRenewalDue,
					Detail:     "conformance qualification expires inside the renewal window; schedule a rerun",
					ExpiresAt:  manifest.ConformanceExpiresAt,
				})
			}
		}
		report.States = append(report.States, state)
	}
	return report
}

// Renewer periodically expires stale qualifications and reports renewal work.
type Renewer struct {
	store    Store
	interval time.Duration
	window   time.Duration
	onReport func(Report)
	now      func() time.Time
}

func NewRenewer(st Store, interval, window time.Duration, onReport func(Report), now func() time.Time) *Renewer {
	if now == nil {
		now = time.Now
	}
	if onReport == nil {
		onReport = func(Report) {}
	}
	return &Renewer{store: st, interval: interval, window: window, onReport: onReport, now: now}
}

// Sweep reads every qualified provider, expires stale rows through the store's
// own atomic downgrade, then publishes the analysis. A list failure returns an
// error and calls no observer; a single unreadable manifest becomes a drift
// finding rather than being silently dropped.
func (r *Renewer) Sweep(ctx context.Context) (Report, error) {
	ids, err := r.store.ListConformanceProviderIDs(ctx)
	if err != nil {
		return Report{}, err
	}
	manifests := make([]*store.ProviderManifest, 0, len(ids))
	for _, id := range ids {
		manifest, getErr := r.store.GetManifest(ctx, id)
		if getErr != nil {
			// A listed provider that cannot be read is not current. Synthesise a
			// minimal manifest so Analyze emits a drift finding for it.
			manifests = append(manifests, &store.ProviderManifest{
				ProviderID: id, ConformanceLevel: "production_ready",
				ResourceRequirements: map[string]any{},
			})
			continue
		}
		manifests = append(manifests, manifest)
	}
	report := Analyze(manifests, r.now(), r.window)
	if _, err := r.store.ExpireConformance(ctx); err != nil {
		return Report{}, err
	}
	r.onReport(report)
	return report, nil
}

func (r *Renewer) Run(ctx context.Context) {
	if r.store == nil || r.interval <= 0 {
		return
	}
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			report, err := r.Sweep(ctx)
			if err != nil {
				log.Printf("[conformance-renewal] sweep failed: %v", err)
				continue
			}
			Publish(report)
			for _, finding := range report.Findings {
				log.Printf("[conformance-renewal] provider=%s state=%s reason=%s",
					finding.ProviderID, finding.State, finding.ReasonCode)
			}
		}
	}
}

var (
	conformanceState = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "hnb_conformance_state",
		Help: "Conformance qualification state per provider (1 for the labelled state, 0 otherwise).",
	}, []string{"provider_id", "state"})
	conformanceExpiry = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "hnb_conformance_expiry_timestamp_seconds",
		Help: "Expiry timestamp of the provider conformance qualification.",
	}, []string{"provider_id"})
	conformanceLastSweep = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "hnb_conformance_last_sweep_timestamp_seconds",
		Help: "Timestamp of the last completed conformance renewal sweep.",
	})
)

// Publish resets all state series first so a provider whose drift was fixed
// cannot keep a stale drift=1 series alive. Every listed provider is published,
// including current ones.
func Publish(report Report) {
	conformanceState.Reset()
	conformanceExpiry.Reset()
	for _, state := range report.States {
		for _, name := range []string{StateCurrent, StateRenewalDue, StateExpired, StateDrift} {
			value := 0.0
			if state.State == name {
				value = 1
			}
			conformanceState.WithLabelValues(state.ProviderID, name).Set(value)
		}
		if state.ExpiresAt != nil {
			conformanceExpiry.WithLabelValues(state.ProviderID).Set(float64(state.ExpiresAt.UTC().Unix()))
		}
	}
	conformanceLastSweep.Set(float64(time.Now().UTC().Unix()))
}
