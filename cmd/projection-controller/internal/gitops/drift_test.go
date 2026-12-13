package gitops

import (
	"testing"
)

func TestAssessReportsInSync(t *testing.T) {
	unit := fixtureUnit()
	bundle, err := Render(unit, ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	apps := map[string]ApplicationState{
		ApplicationName(unit): {
			Name:           ApplicationName(unit),
			TargetRevision: bundle.Record.Delivery.Digest,
			BundleDigest:   bundle.Digest,
			SyncStatus:     "Synced",
			Health:         "Healthy",
		},
	}
	drifts := Assess([]Unit{unit}, ArgoCD, apps, "")
	if len(drifts) != 1 {
		t.Fatalf("got %d verdicts, want 1", len(drifts))
	}
	if drifts[0].State != StateInSync {
		t.Fatalf("state = %s (%v), want %s", drifts[0].State, drifts[0].Reasons, StateInSync)
	}
}

func TestAssessDetectsRepointedSource(t *testing.T) {
	unit := fixtureUnit()
	bundle, err := Render(unit, ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	// A tag is the interesting case: it is what a bypass looks like in practice,
	// because it deploys something nobody approved while looking like a version.
	apps := map[string]ApplicationState{
		ApplicationName(unit): {
			TargetRevision: "1.4.2",
			BundleDigest:   bundle.Digest,
			SyncStatus:     "Synced",
		},
	}
	drift := Assess([]Unit{unit}, ArgoCD, apps, "")[0]
	if drift.State != StateSource {
		t.Fatalf("state = %s, want %s", drift.State, StateSource)
	}
	if drift.Observed != "1.4.2" {
		t.Fatalf("observed = %q, want the repointed revision", drift.Observed)
	}
}

func TestAssessDetectsDifferentBundle(t *testing.T) {
	unit := fixtureUnit()
	apps := map[string]ApplicationState{
		ApplicationName(unit): {
			TargetRevision: digestChart,
			BundleDigest:   "sha256:9999999999999999999999999999999999999999999999999999999999999999",
			SyncStatus:     "Synced",
		},
	}
	drift := Assess([]Unit{unit}, ArgoCD, apps, "")[0]
	if drift.State != StateBundle {
		t.Fatalf("state = %s, want %s", drift.State, StateBundle)
	}
}

func TestAssessReportsMissingAndOutOfSync(t *testing.T) {
	unit := fixtureUnit()
	drift := Assess([]Unit{unit}, ArgoCD, map[string]ApplicationState{}, "")[0]
	if drift.State != StateMissing {
		t.Fatalf("state = %s, want %s", drift.State, StateMissing)
	}

	bundle, err := Render(unit, ArgoCD)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	apps := map[string]ApplicationState{
		ApplicationName(unit): {
			TargetRevision: bundle.Record.Delivery.Digest,
			BundleDigest:   bundle.Digest,
			SyncStatus:     "OutOfSync",
		},
	}
	if got := Assess([]Unit{unit}, ArgoCD, apps, "")[0].State; got != StateOutOfSync {
		t.Fatalf("state = %s, want %s", got, StateOutOfSync)
	}
}

// A deployment the contract refuses must show up as refused. Silently dropping
// it would make "no drift" mean "we could not describe it".
func TestAssessReportsRefusedUnits(t *testing.T) {
	unit := fixtureUnit()
	unit.ApprovedBy = ""
	drift := Assess([]Unit{unit}, ArgoCD, map[string]ApplicationState{}, "")[0]
	if drift.State != StateRefused {
		t.Fatalf("state = %s, want %s", drift.State, StateRefused)
	}
	if len(drift.Reasons) == 0 {
		t.Fatal("refusal carries no reason")
	}
}

// When the delivery API is not served, every unit must be unassessed. Reporting
// in-sync here would be the worst possible failure mode: a clean dashboard over
// a check that never ran.
func TestAssessDoesNotClaimCleanStateWithoutClusterData(t *testing.T) {
	unit := fixtureUnit()
	drift := Assess([]Unit{unit}, ArgoCD, nil, "argoproj.io/v1alpha1 applications not served")[0]
	if drift.State != StateUnassessed {
		t.Fatalf("state = %s, want %s", drift.State, StateUnassessed)
	}
	if drift.Reasons[0] == "" {
		t.Fatal("unassessed verdict must carry the reason")
	}
}

func TestCountByStateMatchesList(t *testing.T) {
	units := []Unit{fixtureUnit()}
	app := fixtureUnit()
	app.ApplicationID = "6f1cf2aa-7777-4c1d-9d5e-000000000007"
	app.Name = "second"
	app.ApprovedBy = ""
	units = append(units, app)

	drifts := Assess(units, ArgoCD, map[string]ApplicationState{}, "")
	counts := CountByState(drifts)
	total := 0
	for state, n := range counts {
		total += n
		if n == 0 {
			t.Fatalf("state %q reported with a zero count", state)
		}
	}
	if total != len(drifts) {
		t.Fatalf("counts sum to %d, list has %d entries", total, len(drifts))
	}
	if counts[StateMissing] != 1 || counts[StateRefused] != 1 {
		t.Fatalf("unexpected counts: %v", counts)
	}
}
