package providerruntime

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// RoleState is the terminal state of one supervised provider role.
type RoleState string

const (
	// RoleStateFailed means the role returned a non-cancellation error.
	RoleStateFailed RoleState = "failed"
	// RoleStateDisabled means the role was configured off and never started.
	RoleStateDisabled RoleState = "disabled"
	// RoleStateStopped means the role exited cleanly or on context cancellation.
	RoleStateStopped RoleState = "stopped"
)

// RoleOutcome is the terminal record of one role. Role and Identity are always
// populated so conformance and audit records stay distinct even when one role
// fails while the others keep serving.
type RoleOutcome struct {
	Role     string
	Identity string
	State    RoleState
	Err      error
}

// IsolationSpec configures one role under isolated supervision.
//
// Identity is the provider identity used in audit/conformance records; it must
// be distinct per role (the supervisor refuses an empty identity). Disabled
// roles are reported but never run.
type IsolationSpec struct {
	Role     Role
	Identity string
	Disabled bool
}

// RunRolesIsolated supervises multiple roles in one binary with isolation, per
// HARD-005: a single role failing or being disabled does not tear down its
// peers. Unlike RunRoles (fail-closed all-stop), here a failed role only
// affects itself; the remaining roles keep running until the caller cancels
// ctx. Every terminal record carries the role name and provider identity so
// conformance and audit entries remain distinct.
//
// The returned snapshot holds one record per spec. onOutcome, when non-nil, is
// invoked exactly once per role as soon as it reaches a terminal state, so a
// failure can be audited immediately rather than at process shutdown.
func RunRolesIsolated(ctx context.Context, onOutcome func(RoleOutcome), specs ...IsolationSpec) []RoleOutcome {
	outcomes := make([]RoleOutcome, 0, len(specs))
	if len(specs) == 0 {
		return outcomes
	}

	// Fail closed on an unusable tracing setup: no role may run without the
	// shared observability contract, and each role is reported with identity.
	shutdown, err := InitTracing(ctx)
	if err != nil {
		wrapped := fmt.Errorf("tracing: %w", err)
		for _, spec := range specs {
			o := RoleOutcome{Role: spec.Role.Name(), Identity: spec.Identity, State: RoleStateFailed, Err: wrapped}
			outcomes = append(outcomes, o)
			if onOutcome != nil {
				onOutcome(o)
			}
		}
		return outcomes
	}
	defer func() { _ = shutdown(context.Background()) }()

	var mu sync.Mutex
	record := func(o RoleOutcome) {
		mu.Lock()
		outcomes = append(outcomes, o)
		mu.Unlock()
		if onOutcome != nil {
			onOutcome(o)
		}
	}

	var wg sync.WaitGroup
	for _, spec := range specs {
		name := spec.Role.Name()
		if name == "" || spec.Identity == "" {
			// A role without an identity is not admissible: it could not be
			// distinguished in an audit record, which HARD-005 forbids.
			record(RoleOutcome{Role: name, Identity: spec.Identity, State: RoleStateFailed,
				Err: errors.New("role name and provider identity are required")})
			continue
		}
		if spec.Disabled {
			record(RoleOutcome{Role: name, Identity: spec.Identity, State: RoleStateDisabled})
			continue
		}
		wg.Add(1)
		go func(spec IsolationSpec) {
			defer wg.Done()
			o := RoleOutcome{Role: spec.Role.Name(), Identity: spec.Identity, State: RoleStateStopped}
			if runErr := spec.Role.Run(ctx); runErr != nil && !errors.Is(runErr, context.Canceled) {
				o.State = RoleStateFailed
				o.Err = runErr
			}
			record(o)
		}(spec)
	}
	wg.Wait()
	return outcomes
}

// AllEnabledFailed reports whether every role that was enabled ended failed.
// Disabled roles are excluded: a profile with all roles disabled is not a
// failure, it is an intentionally empty profile.
func AllEnabledFailed(outcomes []RoleOutcome) bool {
	enabled, failed := 0, 0
	for _, o := range outcomes {
		if o.State == RoleStateDisabled {
			continue
		}
		enabled++
		if o.State == RoleStateFailed {
			failed++
		}
	}
	return enabled > 0 && failed == enabled
}
