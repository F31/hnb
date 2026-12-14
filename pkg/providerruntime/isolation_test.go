package providerruntime

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunRolesIsolatedFailureDoesNotStopPeer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var peerCancelled atomic.Bool
	fail := RoleFunc{RoleName: "broken", RunFunc: func(context.Context) error {
		return errors.New("boom")
	}}
	peer := RoleFunc{RoleName: "healthy", RunFunc: func(ctx context.Context) error {
		<-ctx.Done()
		if errors.Is(ctx.Err(), context.Canceled) {
			peerCancelled.Store(true)
		}
		return nil
	}}

	done := make(chan []RoleOutcome, 1)
	go func() {
		done <- RunRolesIsolated(ctx, nil,
			IsolationSpec{Role: fail, Identity: "hnb-broken-provider"},
			IsolationSpec{Role: peer, Identity: "hnb-healthy-provider"},
		)
	}()

	// The broken role fails immediately; the healthy peer must not be cancelled
	// by that failure. It should still be waiting on ctx.
	select {
	case outcomes := <-done:
		t.Fatalf("RunRolesIsolated returned before ctx cancel; peer was stopped by failure: %+v", outcomes)
	case <-time.After(80 * time.Millisecond):
	}
	cancel()

	select {
	case outcomes := <-done:
		if len(outcomes) != 2 {
			t.Fatalf("outcomes = %d", len(outcomes))
		}
		byRole := map[string]RoleOutcome{}
		for _, o := range outcomes {
			byRole[o.Role] = o
		}
		if byRole["broken"].State != RoleStateFailed || byRole["broken"].Err == nil {
			t.Fatalf("broken outcome = %+v", byRole["broken"])
		}
		if byRole["healthy"].State != RoleStateStopped {
			t.Fatalf("healthy outcome = %+v", byRole["healthy"])
		}
		if byRole["broken"].Identity != "hnb-broken-provider" || byRole["healthy"].Identity != "hnb-healthy-provider" {
			t.Fatalf("identities not distinct: %+v", byRole)
		}
		if !peerCancelled.Load() {
			t.Fatal("healthy peer never observed ctx cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RunRolesIsolated did not return after ctx cancel")
	}
}

func TestRunRolesIsolatedDisabledRoleNeverRuns(t *testing.T) {
	var ran atomic.Bool
	disabled := RoleFunc{RoleName: "network", RunFunc: func(context.Context) error {
		ran.Store(true)
		return nil
	}}
	other := RoleFunc{RoleName: "gateway", RunFunc: func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []RoleOutcome, 1)
	go func() {
		done <- RunRolesIsolated(ctx, nil,
			IsolationSpec{Role: disabled, Identity: "hnb-network-provider", Disabled: true},
			IsolationSpec{Role: other, Identity: "hnb-gateway-provider"},
		)
	}()
	cancel()
	outcomes := <-done
	if ran.Load() {
		t.Fatal("disabled role was started")
	}
	found := false
	for _, o := range outcomes {
		if o.Role == "network" {
			found = true
			if o.State != RoleStateDisabled {
				t.Fatalf("disabled role state = %s", o.State)
			}
		}
	}
	if !found {
		t.Fatal("no outcome for disabled role")
	}
}

func TestRunRolesIsolatedOnOutcomeFiresImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fail := RoleFunc{RoleName: "broken", RunFunc: func(context.Context) error {
		return errors.New("boom")
	}}
	peer := RoleFunc{RoleName: "healthy", RunFunc: func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	}}
	fired := make(chan RoleOutcome, 4)
	done := make(chan []RoleOutcome, 1)
	go func() {
		done <- RunRolesIsolated(ctx, func(o RoleOutcome) { fired <- o },
			IsolationSpec{Role: fail, Identity: "broken-id"},
			IsolationSpec{Role: peer, Identity: "healthy-id"},
		)
	}()

	// The failed role's audit record must fire before ctx cancel / process end.
	select {
	case o := <-fired:
		if o.Role != "broken" || o.State != RoleStateFailed || o.Identity != "broken-id" {
			t.Fatalf("early outcome = %+v", o)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failure not audited immediately")
	}
	cancel()
	<-done
}

func TestRunRolesIsolatedRejectsMissingIdentity(t *testing.T) {
	role := RoleFunc{RoleName: "x", RunFunc: func(context.Context) error { return nil }}
	outcomes := RunRolesIsolated(context.Background(), nil,
		IsolationSpec{Role: role, Identity: ""},
	)
	if len(outcomes) != 1 || outcomes[0].State != RoleStateFailed {
		t.Fatalf("missing identity outcomes = %+v", outcomes)
	}
	if !AllEnabledFailed(outcomes) {
		t.Fatal("missing identity should fail closed")
	}
}

func TestRunRolesIsolatedEmptyIsNotFailure(t *testing.T) {
	outcomes := RunRolesIsolated(context.Background(), nil)
	if len(outcomes) != 0 {
		t.Fatalf("empty outcomes = %+v", outcomes)
	}
	if AllEnabledFailed(outcomes) {
		t.Fatal("empty spec set must not count as all-failed")
	}
}

func TestAllEnabledFailedExcludesDisabled(t *testing.T) {
	outcomes := []RoleOutcome{
		{Role: "off", State: RoleStateDisabled},
		{Role: "bad", State: RoleStateFailed},
	}
	if !AllEnabledFailed(outcomes) {
		t.Fatal("only enabled role failed should be all-failed")
	}
	outcomes = append(outcomes, RoleOutcome{Role: "ok", State: RoleStateStopped})
	if AllEnabledFailed(outcomes) {
		t.Fatal("a stopped peer means not all-failed")
	}
}

// TestRunRolesAllStopVsIsolated documents the semantic difference the gate
// locks: RunRoles (fail-closed all-stop) returns on the first failure and
// cancels peers; RunRolesIsolated keeps peers alive until ctx cancel.
func TestRunRolesAllStopVsIsolated(t *testing.T) {
	makeRoles := func(peerCancelled *atomic.Bool) (RoleFunc, RoleFunc) {
		fail := RoleFunc{RoleName: "broken", RunFunc: func(context.Context) error {
			return errors.New("boom")
		}}
		peer := RoleFunc{RoleName: "healthy", RunFunc: func(ctx context.Context) error {
			<-ctx.Done()
			if errors.Is(ctx.Err(), context.Canceled) {
				peerCancelled.Store(true)
			}
			return nil
		}}
		return fail, peer
	}

	var allStopPeer atomic.Bool
	fail, peer := makeRoles(&allStopPeer)
	if err := RunRoles(context.Background(), fail, peer); err == nil {
		t.Fatal("RunRoles should return the failure")
	}
	// RunRoles returns as soon as one role fails; the peer goroutine observes
	// the deferred cancel asynchronously, so wait briefly for the flag.
	deadline := time.Now().Add(time.Second)
	for !allStopPeer.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !allStopPeer.Load() {
		t.Fatal("RunRoles must cancel peers (all-stop semantics)")
	}
}
