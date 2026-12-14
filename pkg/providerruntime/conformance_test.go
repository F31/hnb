package providerruntime

import (
	"encoding/json"
	"net/http"
	"testing"
)

func conformanceAnchors() Anchors {
	return Anchors{
		ExecutionAttemptID: "attempt-1",
		IdempotencyKey:     "idem-1",
		FencingGeneration:  "7",
		ProviderVersion:    "test",
	}
}

func conformanceEnvelope(t *testing.T, status int, anchors Anchors, code string, retryable *bool) []byte {
	t.Helper()
	env := ExecuteResponse{
		ExecutionAttemptID: anchors.ExecutionAttemptID,
		IdempotencyKey:     anchors.IdempotencyKey,
		FencingGeneration:  anchors.FencingGeneration,
		ProviderVersion:    anchors.ProviderVersion,
	}
	// Build the envelope directly so the test controls the retryable decision
	// under test (WriteExecuteFailure's own behavior is covered by contract_test).
	env.SchemaVersion = ContractVersion
	if status < http.StatusBadRequest {
		env.Status = "succeeded"
	} else {
		env.Status = "failed"
		env.Error = "boom"
		env.ErrorCode = code
		env.Retryable = retryable
	}
	body, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCompatibilitySuitePassesConformantProvider(t *testing.T) {
	a := conformanceAnchors()
	ok := CheckSuccessEnvelope(conformanceEnvelope(t, http.StatusOK, a, "", nil), a)
	badReq := CheckFailureEnvelope(conformanceEnvelope(t, http.StatusBadRequest, a, "INVALID_INPUT", boolPtr(false)), http.StatusBadRequest, a)
	serverErr := CheckFailureEnvelope(conformanceEnvelope(t, http.StatusBadGateway, a, "PROVIDER_ERROR", boolPtr(true)), http.StatusBadGateway, a)
	health := CheckHealthRoutes(HealthMux(nil))
	manifest := CheckManifestActions(map[string]any{"actions": []any{"validate"}})
	report := RunCompatibilitySuite("unit", ok, badReq, serverErr, health, manifest)
	if !report.Passed() {
		t.Fatalf("conformant provider failed: %v", report.FailedCases())
	}
	if len(report.Cases) != 5 {
		t.Fatalf("case count = %d want 5", len(report.Cases))
	}
}

func TestEmptySuiteNeverPasses(t *testing.T) {
	if (ConformanceReport{}).Passed() {
		t.Fatal("empty report passed -- conformance would be a rubber stamp")
	}
	if RunCompatibilitySuite("unit").Passed() {
		t.Fatal("zero-case suite passed")
	}
}

func TestFailureCaseFailsReport(t *testing.T) {
	a := conformanceAnchors()
	report := RunCompatibilitySuite("unit",
		CheckSuccessEnvelope(conformanceEnvelope(t, http.StatusOK, a, "", nil), a),
		CheckManifestActions(nil),
	)
	if report.Passed() {
		t.Fatal("report with a failed case passed")
	}
	if got := report.FailedCases(); len(got) != 1 || got[0] != "manifest_actions" {
		t.Fatalf("FailedCases = %v", got)
	}
}

func TestSuccessEnvelopeRejectsDrift(t *testing.T) {
	a := conformanceAnchors()
	good := conformanceEnvelope(t, http.StatusOK, a, "", nil)
	if c := CheckSuccessEnvelope(good, a); !c.Passed {
		t.Fatalf("good envelope rejected: %s", c.Detail)
	}

	// lost fencing anchor
	var lost Anchors = a
	lost.FencingGeneration = "8"
	if c := CheckSuccessEnvelope(good, lost); c.Passed {
		t.Fatal("envelope with wrong fencingGeneration passed")
	}
	// wrong schema version
	var wrong map[string]any
	if err := json.Unmarshal(good, &wrong); err != nil {
		t.Fatal(err)
	}
	wrong["schemaVersion"] = "1.0.0"
	body, _ := json.Marshal(wrong)
	if c := CheckSuccessEnvelope(body, a); c.Passed {
		t.Fatal("envelope with wrong schemaVersion passed")
	}
	// success carrying a retryable decision
	wrong["schemaVersion"] = ContractVersion
	wrong["retryable"] = false
	body, _ = json.Marshal(wrong)
	if c := CheckSuccessEnvelope(body, a); c.Passed {
		t.Fatal("success envelope with retryable passed")
	}
}

func TestFailureEnvelopeDerivesRetryableFromStatus(t *testing.T) {
	a := conformanceAnchors()
	// 5xx must be retryable; a provider forgetting to set it fails.
	serverNoRetry := conformanceEnvelope(t, http.StatusBadGateway, a, "PROVIDER_ERROR", nil)
	if c := CheckFailureEnvelope(serverNoRetry, http.StatusBadGateway, a); c.Passed {
		t.Fatal("5xx failure without retryable passed")
	}
	// 4xx must NOT be retryable; hard-coding true fails.
	clientRetry := conformanceEnvelope(t, http.StatusBadRequest, a, "INVALID_INPUT", boolPtr(true))
	if c := CheckFailureEnvelope(clientRetry, http.StatusBadRequest, a); c.Passed {
		t.Fatal("4xx failure marked retryable passed")
	}
	// Missing error code fails closed.
	noCode := conformanceEnvelope(t, http.StatusBadRequest, a, "", boolPtr(false))
	if c := CheckFailureEnvelope(noCode, http.StatusBadRequest, a); c.Passed {
		t.Fatal("failure without errorCode passed")
	}
}

func TestHealthRoutesRejectMissingRoute(t *testing.T) {
	if c := CheckHealthRoutes(HealthMux(nil)); !c.Passed {
		t.Fatalf("standard health mux rejected: %s", c.Detail)
	}
	partial := http.NewServeMux()
	partial.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	if c := CheckHealthRoutes(partial); c.Passed {
		t.Fatal("handler missing /readyz and /metrics passed")
	}
	if c := CheckHealthRoutes(nil); c.Passed {
		t.Fatal("nil handler passed")
	}
}

func TestManifestActionsRejectsEmpty(t *testing.T) {
	if c := CheckManifestActions(map[string]any{"actions": []any{}}); c.Passed {
		t.Fatal("empty actions passed")
	}
	if c := CheckManifestActions(map[string]any{"actions": "validate"}); c.Passed {
		t.Fatal("non-array actions passed")
	}
}

func boolPtr(b bool) *bool { return &b }
