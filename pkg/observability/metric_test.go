package observability

import (
	"context"
	"testing"
	"time"
)

type recordingStepRecorder struct {
	records []StepDurationRecord
}

func (r *recordingStepRecorder) RecordProviderStep(_ context.Context, record StepDurationRecord) {
	r.records = append(r.records, record)
}

func TestStepDurationDefaultIsNoop(t *testing.T) {
	SetStepDuration(nil)
	// A no-op recorder must tolerate a real observation without panic,
	// goroutine or backend. This is the state of every offline process.
	StepDuration().RecordProviderStep(context.Background(), StepDurationRecord{
		ProviderID: "p", StepType: "op", Status: StatusSucceeded, Duration: time.Second,
	})
}

func TestSetStepDurationRestoresNoopOnNil(t *testing.T) {
	rec := &recordingStepRecorder{}
	SetStepDuration(rec)
	if StepDuration() != StepDurationRecorder(rec) {
		t.Fatal("injected recorder not active")
	}
	SetStepDuration(nil)
	StepDuration().RecordProviderStep(context.Background(), StepDurationRecord{})
	if len(rec.records) != 0 {
		t.Fatalf("no-op default still recorded %d observations", len(rec.records))
	}
}

func TestStepDurationContractConstants(t *testing.T) {
	// These values are pinned by the provider-latency SLO query; a drift here
	// would silently break le="30" matching without a compile error.
	if ProviderStepDurationName != "hnb.provider.step.duration" {
		t.Fatalf("name = %q", ProviderStepDurationName)
	}
	if ProviderStepDurationUnit != "s" {
		t.Fatalf("unit = %q", ProviderStepDurationUnit)
	}
	if ProviderStepDurationBucketSeconds != 30.0 {
		t.Fatalf("bucket = %v", ProviderStepDurationBucketSeconds)
	}
}
