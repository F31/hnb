package gitops

import (
	"fmt"
	"sort"
)

// Drift states. They are deliberately coarse: the platform reports what it can
// see and never infers a remediation.
const (
	StateInSync     = "in-sync"
	StateMissing    = "missing"
	StateSource     = "source-drift"
	StateBundle     = "bundle-drift"
	StateOutOfSync  = "out-of-sync"
	StateUnknown    = "unknown"
	StateRefused    = "refused"
	StateUnassessed = "unassessed"
)

// Drift is the handoff verdict for one unit.
type Drift struct {
	ApplicationID string   `json:"applicationId"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	State         string   `json:"state"`
	Expected      string   `json:"expected,omitempty"`
	Observed      string   `json:"observed,omitempty"`
	Reasons       []string `json:"reasons,omitempty"`
}

// Assess compares the units the facts describe against the delivery controller's
// objects.
//
// It answers exactly one question: does the object still point at the approved
// digest and the bundle this pass would emit? It does NOT interpret sync results
// or health, and it never writes. A unit that the contract refuses is reported as
// refused rather than silently skipped, because a deployment that cannot be
// handed off is a finding, not an absence.
//
// apps == nil means the delivery controller's API is not served; every unit is
// then reported as unassessed with that reason, instead of the platform claiming
// a clean state it never checked.
func Assess(units []Unit, flavor Flavor, apps map[string]ApplicationState, absentReason string) []Drift {
	out := make([]Drift, 0, len(units))
	for _, unit := range units {
		drift := Drift{ApplicationID: unit.ApplicationID, Name: ApplicationName(unit), Kind: string(flavor)}

		bundle, err := Render(unit, flavor)
		if err != nil {
			if refusal, ok := err.(*Refusal); ok {
				drift.State = StateRefused
				drift.Reasons = refusal.Reasons
			} else {
				drift.State = StateRefused
				drift.Reasons = []string{err.Error()}
			}
			out = append(out, drift)
			continue
		}
		drift.Expected = bundle.Digest

		if apps == nil {
			drift.State = StateUnassessed
			drift.Reasons = []string{"delivery controller state not read: " + absentReason}
			out = append(out, drift)
			continue
		}

		state, ok := apps[drift.Name]
		if !ok {
			drift.State = StateMissing
			drift.Reasons = []string{fmt.Sprintf("no %s object %q in the delivery namespace", drift.Kind, drift.Name)}
			out = append(out, drift)
			continue
		}

		switch {
		case state.TargetRevision != bundle.Record.Delivery.Digest:
			drift.State = StateSource
			drift.Observed = state.TargetRevision
			drift.Reasons = []string{fmt.Sprintf("object points at %q, approved digest is %q", state.TargetRevision, bundle.Record.Delivery.Digest)}
		case state.BundleDigest != "" && state.BundleDigest != bundle.Digest:
			drift.State = StateBundle
			drift.Observed = state.BundleDigest
			drift.Reasons = []string{"object was applied from a different handoff bundle than the current facts describe"}
		case state.SyncStatus == "OutOfSync":
			drift.State = StateOutOfSync
			drift.Observed = state.SyncStatus
		case state.SyncStatus == "" || state.SyncStatus == "Unknown":
			drift.State = StateUnknown
			drift.Reasons = []string{"delivery controller has not reported a sync result"}
		default:
			drift.State = StateInSync
			drift.Observed = state.SyncStatus
		}
		out = append(out, drift)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ApplicationID < out[j].ApplicationID })
	return out
}

// CountByState is what the drift report publishes as totals. It exists so the
// endpoint cannot invent a summary that disagrees with its own list.
func CountByState(drifts []Drift) map[string]int {
	counts := map[string]int{}
	for _, d := range drifts {
		counts[d.State]++
	}
	return counts
}
