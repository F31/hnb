// Package fleetcompat enforces the fleet backend compatibility contract that
// HNB declares in deploy/compat/fleet-backend-compat.yaml.
//
// HNB does not implement a multi-cluster scheduler. It speaks to whatever fleet
// backend the operator installed, and the only thing it may assume about that
// backend is the API surface listed here. Anything else is refused at startup:
// an adapter that half-works against an upgraded backend would propagate
// policies with silently different semantics, which is worse than not starting.
package fleetcompat

import (
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Backend identifies a fleet control plane HNB can bind to.
type Backend string

const (
	BackendKarmada Backend = "karmada"
	BackendOCM     Backend = "ocm"
)

// State is the declared support level of a backend.
type State string

const (
	// StateSupportedWithLimits means an adapter exists and is gated, but the
	// upstream has not been run for real. It is a limit, not a certification.
	StateSupportedWithLimits State = "supported-with-limits"
	// StateUnsupported means the backend is named in the design but has no
	// adapter. Selecting it must fail rather than no-op.
	StateUnsupported State = "unsupported"
)

// Stable reason codes. Operators grep these; the runbook and the contract file
// reference them verbatim. Changing one is an interface change.
const (
	ReasonUnknown         = "FLEET_BACKEND_UNKNOWN"
	ReasonUnsupported     = "FLEET_BACKEND_UNSUPPORTED"
	ReasonDiscoveryFailed = "FLEET_BACKEND_DISCOVERY_FAILED"
	ReasonDiscoveryEmpty  = "FLEET_BACKEND_DISCOVERY_EMPTY"
	ReasonAPIMissing      = "FLEET_BACKEND_API_MISSING"
	ReasonVersionUntested = "FLEET_BACKEND_VERSION_UNTESTED"
)

// Requirement is one group/version/resource the adapter reads or writes.
type Requirement struct {
	Group    string
	Version  string
	Resource string
	Access   string // "read" or "write"
}

// GroupVersion renders the API group version, for example
// "policy.karmada.io/v1alpha1".
func (r Requirement) GroupVersion() string { return r.Group + "/" + r.Version }

func (r Requirement) String() string { return r.GroupVersion() + " " + r.Resource }

// Error carries a stable reason code so the failure is greppable and testable.
type Error struct {
	Reason  string
	Backend Backend
	Detail  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: backend=%s: %s", e.Reason, e.Backend, e.Detail)
}

// IsReason reports whether err is a compatibility error with the given code.
func IsReason(err error, reason string) bool {
	e, ok := err.(*Error)
	return ok && e.Reason == reason
}

// requirements is the API surface each adapter is allowed to speak. It is the
// Go side of deploy/compat/fleet-backend-compat.yaml; the parity test keeps the
// two from drifting apart.
var requirements = map[Backend][]Requirement{
	BackendKarmada: {
		{Group: "policy.karmada.io", Version: "v1alpha1", Resource: "propagationpolicies", Access: "write"},
		{Group: "cluster.karmada.io", Version: "v1alpha1", Resource: "clusters", Access: "read"},
	},
	// OCM has no adapter, so it requires nothing. Listing candidate APIs here
	// would imply a requirement HNB does not enforce.
	BackendOCM: nil,
}

// untestedApiVersions are versions of the same groups that upstream may serve
// but the adapter does not speak. Serving only one of these is a hard failure;
// serving it alongside a required version is a warning.
var untestedApiVersions = map[Backend][]string{
	BackendKarmada: {"policy.karmada.io/v1alpha2"},
}

var states = map[Backend]State{
	BackendKarmada: StateSupportedWithLimits,
	BackendOCM:     StateUnsupported,
}

// Requirements returns a copy of the declared API surface for a backend.
func Requirements(b Backend) []Requirement {
	declared := requirements[b]
	out := make([]Requirement, len(declared))
	copy(out, declared)
	return out
}

// UntestedApiVersions returns the group versions upstream may serve that the
// adapter does not speak.
func UntestedApiVersions(b Backend) []string {
	declared := untestedApiVersions[b]
	out := make([]string, len(declared))
	copy(out, declared)
	return out
}

// StateOf returns the declared support level, or an unknown-backend error.
func StateOf(b Backend) (State, error) {
	state, ok := states[b]
	if !ok {
		return "", &Error{Reason: ReasonUnknown, Backend: b, Detail: "backend is not declared in the fleet compatibility contract"}
	}
	return state, nil
}

// Report is the outcome of a successful preflight.
type Report struct {
	Backend Backend `json:"backend"`
	State   State   `json:"state"`
	// Served lists the required group/versions that were found, in declaration
	// order. It is evidence of what was checked, not a claim about upstream.
	Served []string `json:"served"`
	// UntestedServed lists untested group versions the backend also serves.
	// These do not fail the preflight, but they mean an upgrade is closer than
	// the contract says; surface them in logs.
	UntestedServed []string `json:"untestedServed,omitempty"`
}

// Source returns the API resource lists the backend serves.
type Source func() ([]*metav1.APIResourceList, error)

// VerifyWith discovers the backend through source and verifies the contract.
// The backend state is checked before discovery so an unsupported backend never
// touches the cluster.
func VerifyWith(b Backend, source Source) (Report, error) {
	if _, err := StateOf(b); err != nil {
		return Report{}, err
	}
	state, _ := StateOf(b)
	if state == StateUnsupported {
		return Report{}, &Error{
			Reason:  ReasonUnsupported,
			Backend: b,
			Detail:  "no adapter exists for this backend; refusing to start instead of silently ignoring fleet operations",
		}
	}
	lists, err := source()
	if err != nil {
		return Report{}, &Error{Reason: ReasonDiscoveryFailed, Backend: b, Detail: err.Error()}
	}
	return Verify(b, lists)
}

// Verify checks that every required group/version/resource is served.
//
// A missing group/version whose group is served at an untested version is
// reported as ReasonVersionUntested rather than ReasonAPIMissing: the operator
// needs to know the adapter is stale, not that Karmada is absent.
func Verify(b Backend, lists []*metav1.APIResourceList) (Report, error) {
	state, err := StateOf(b)
	if err != nil {
		return Report{}, err
	}
	if state == StateUnsupported {
		return Report{}, &Error{
			Reason:  ReasonUnsupported,
			Backend: b,
			Detail:  "no adapter exists for this backend; refusing to start instead of silently ignoring fleet operations",
		}
	}
	if len(lists) == 0 {
		return Report{}, &Error{
			Reason:  ReasonDiscoveryEmpty,
			Backend: b,
			Detail:  "backend returned no API resource lists; discovery may be blocked by RBAC or the API server is unreachable",
		}
	}

	served := map[string]map[string]bool{} // "group/version" -> resource -> true
	for _, list := range lists {
		if list == nil {
			continue
		}
		gv, parseErr := schema.ParseGroupVersion(list.GroupVersion)
		if parseErr != nil || gv.Group == "" || gv.Version == "" {
			return Report{}, &Error{
				Reason:  ReasonDiscoveryFailed,
				Backend: b,
				Detail:  fmt.Sprintf("unparseable groupVersion %q in discovery response", list.GroupVersion),
			}
		}
		key := gv.Group + "/" + gv.Version
		if served[key] == nil {
			served[key] = map[string]bool{}
		}
		for _, resource := range list.APIResources {
			served[key][resource.Name] = true
		}
	}

	report := Report{Backend: b, State: state}
	required := requirements[b]
	for _, req := range required {
		gv := req.GroupVersion()
		resources, gvServed := served[gv]
		if gvServed && resources[req.Resource] {
			if len(report.Served) == 0 || report.Served[len(report.Served)-1] != gv {
				report.Served = append(report.Served, gv)
			}
			continue
		}
		if !gvServed {
			for _, version := range untestedApiVersions[b] {
				if strings.HasPrefix(version, req.Group+"/") && served[version] != nil {
					return Report{}, &Error{
						Reason:  ReasonVersionUntested,
						Backend: b,
						Detail: fmt.Sprintf("adapter speaks %s but the backend serves %s; upgrade the adapter before pointing it at this backend",
							gv, version),
					}
				}
			}
			return Report{}, &Error{
				Reason:  ReasonAPIMissing,
				Backend: b,
				Detail:  fmt.Sprintf("required API %s is not served", req),
			}
		}
		// The group/version is served but the resource is not. That is a
		// different install defect: the CRD is missing or renamed.
		return Report{}, &Error{
			Reason:  ReasonAPIMissing,
			Backend: b,
			Detail:  fmt.Sprintf("required resource %q is not served by %s", req.Resource, gv),
		}
	}

	for _, version := range untestedApiVersions[b] {
		if served[version] != nil {
			report.UntestedServed = append(report.UntestedServed, version)
		}
	}
	return report, nil
}
