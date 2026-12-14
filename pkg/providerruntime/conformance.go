package providerruntime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
)

// This file is the shared v2 compatibility suite for providers built with the
// runtime SDK. It is deliberately in-process: the caller captures the provider
// responses (normally with httptest) and hands them to the checkers, so this
// package NEVER dials a live provider. Passing it proves the provider speaks
// the same auth/idempotency/fencing/error envelope as the SDK contract; it does
// NOT grant production conformance, register a provider, or replace the live
// conformance run that HARD-005 acceptance still requires.

// ConformanceCase is one named compatibility assertion and its outcome.
type ConformanceCase struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// ConformanceReport aggregates the SDK compatibility checks for one provider.
type ConformanceReport struct {
	Provider string           `json:"provider"`
	Cases    []ConformanceCase `json:"cases"`
}

// Passed is fail-closed: an empty or nil suite is never a pass. This prevents a
// provider that collected no observations from claiming conformance.
func (r ConformanceReport) Passed() bool {
	if len(r.Cases) == 0 {
		return false
	}
	for _, c := range r.Cases {
		if !c.Passed {
			return false
		}
	}
	return true
}

// FailedCases returns the names of every failing case, in declaration order.
func (r ConformanceReport) FailedCases() []string {
	var out []string
	for _, c := range r.Cases {
		if !c.Passed {
			out = append(out, c.Name)
		}
	}
	return out
}

// RunCompatibilitySuite collects cases into a report. An empty case list is
// accepted here but never reports a pass (see ConformanceReport.Passed).
func RunCompatibilitySuite(provider string, cases ...ConformanceCase) ConformanceReport {
	return ConformanceReport{Provider: provider, Cases: cases}
}

// Anchors are the execution identity a provider must echo unchanged on every
// response. Losing any of them breaks the idempotency/fencing contract even if
// the rest of the envelope is well-formed.
type Anchors struct {
	ExecutionAttemptID string
	IdempotencyKey     string
	FencingGeneration  string
	ProviderVersion    string
}

// CheckSuccessEnvelope verifies that body is a v2 success envelope carrying the
// expected anchors. A success must not carry an error code or a retryable flag.
func CheckSuccessEnvelope(body []byte, want Anchors) ConformanceCase {
	const name = "success_envelope"
	var env ExecuteResponse
	if err := json.Unmarshal(body, &env); err != nil {
		return ConformanceCase{Name: name, Detail: "decode: " + err.Error()}
	}
	if detail := checkAnchors(env, want); detail != "" {
		return ConformanceCase{Name: name, Detail: detail}
	}
	switch {
	case env.SchemaVersion != ContractVersion:
		return ConformanceCase{Name: name, Detail: fmt.Sprintf("schemaVersion=%q want %q", env.SchemaVersion, ContractVersion)}
	case env.Status != "succeeded":
		return ConformanceCase{Name: name, Detail: fmt.Sprintf("status=%q want succeeded", env.Status)}
	case env.ErrorCode != "" || env.Error != "":
		return ConformanceCase{Name: name, Detail: "success envelope carries an error"}
	case env.Retryable != nil:
		return ConformanceCase{Name: name, Detail: "success envelope carries a retryable decision"}
	default:
		return ConformanceCase{Name: name, Passed: true}
	}
}

// CheckFailureEnvelope verifies a v2 failure envelope. The expected retryable
// value is derived from the HTTP status with the same rule as
// WriteExecuteFailure: 5xx is retryable, 4xx is not. The provider cannot pass
// this check by hard-coding retryable to a single value.
func CheckFailureEnvelope(body []byte, httpStatus int, want Anchors) ConformanceCase {
	const name = "failure_envelope"
	var env ExecuteResponse
	if err := json.Unmarshal(body, &env); err != nil {
		return ConformanceCase{Name: name, Detail: "decode: " + err.Error()}
	}
	if detail := checkAnchors(env, want); detail != "" {
		return ConformanceCase{Name: name, Detail: detail}
	}
	wantRetryable := httpStatus >= http.StatusInternalServerError
	switch {
	case env.SchemaVersion != ContractVersion:
		return ConformanceCase{Name: name, Detail: fmt.Sprintf("schemaVersion=%q want %q", env.SchemaVersion, ContractVersion)}
	case env.Status != "failed":
		return ConformanceCase{Name: name, Detail: fmt.Sprintf("status=%q want failed", env.Status)}
	case env.ErrorCode == "":
		return ConformanceCase{Name: name, Detail: "failure envelope has no errorCode"}
	case env.Retryable == nil:
		return ConformanceCase{Name: name, Detail: "failure envelope has no retryable decision"}
	case *env.Retryable != wantRetryable:
		return ConformanceCase{Name: name, Detail: fmt.Sprintf("retryable=%v want %v for status %d", *env.Retryable, wantRetryable, httpStatus)}
	default:
		return ConformanceCase{Name: name, Passed: true}
	}
}

// CheckHealthRoutes drives the handler through the three shared health routes
// in-process. A handler missing any route, or answering a non-200 readiness
// probe, fails the case.
func CheckHealthRoutes(handler http.Handler) ConformanceCase {
	const name = "health_routes"
	if handler == nil {
		return ConformanceCase{Name: name, Detail: "nil handler"}
	}
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			return ConformanceCase{Name: name, Detail: fmt.Sprintf("%s status=%d want 200", path, rec.Code)}
		}
	}
	return ConformanceCase{Name: name, Passed: true}
}

// CheckManifestActions verifies that the declared provider manifest names at
// least one action and that actions is a JSON array, matching the v1
// manifest_actions conformance expectation without trusting a free-form value.
func CheckManifestActions(manifest map[string]any) ConformanceCase {
	const name = "manifest_actions"
	if manifest == nil {
		return ConformanceCase{Name: name, Detail: "nil manifest"}
	}
	actions, ok := manifest["actions"].([]any)
	if !ok {
		return ConformanceCase{Name: name, Detail: "actions is not an array"}
	}
	if len(actions) == 0 {
		return ConformanceCase{Name: name, Detail: "no actions declared"}
	}
	return ConformanceCase{Name: name, Passed: true}
}

func checkAnchors(env ExecuteResponse, want Anchors) string {
	switch {
	case env.ExecutionAttemptID != want.ExecutionAttemptID:
		return fmt.Sprintf("executionAttemptId=%q want %q", env.ExecutionAttemptID, want.ExecutionAttemptID)
	case env.IdempotencyKey != want.IdempotencyKey:
		return fmt.Sprintf("idempotencyKey=%q want %q", env.IdempotencyKey, want.IdempotencyKey)
	case env.FencingGeneration != want.FencingGeneration:
		return fmt.Sprintf("fencingGeneration=%q want %q", env.FencingGeneration, want.FencingGeneration)
	case env.ProviderVersion != want.ProviderVersion:
		return fmt.Sprintf("providerVersion=%q want %q", env.ProviderVersion, want.ProviderVersion)
	default:
		return ""
	}
}
