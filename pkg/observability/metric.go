package observability

import (
	"context"
	"sync/atomic"
	"time"
)

// Provider step duration is the signal behind the provider-latency SLO
// (deploy/monitoring/hnb-slos.yaml). The SLO query divides the number of
// observations finishing within 30s by all completed observations, so the
// instrument name, unit and explicit bucket boundary below are a contract:
// changing any of them silently breaks the SLO query without a code error.
//
// This package defines the producer contract and a no-op default. Emitting
// the histogram to a backend needs a MeterProvider/Collector pipeline and a
// real observation window; those remain outside this repository's offline
// boundary (task 7.5). Keeping the recorder injectable lets the wiring be
// supplied later without touching the driver call sites.
const (
	// ProviderStepDurationName is the OTel instrument name. With unit seconds
	// an OTLP-to-Prometheus exporter renders it as
	// hnb_provider_step_duration_seconds_bucket / _count, matching the SLO.
	ProviderStepDurationName = "hnb.provider.step.duration"
	// ProviderStepDurationUnit is the OTel unit for the instrument.
	ProviderStepDurationUnit = "s"
	// ProviderStepDurationBucketSeconds is the explicit upper bound that maps
	// to the SLO's le="30" query bucket. It must stay equal to the SLO's
	// sli.thresholdSeconds.
	ProviderStepDurationBucketSeconds = 30.0

	AttrProviderID = "provider_id"
	AttrStepType   = "step_type"
	AttrStatus     = "status"

	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusProtocol  = "protocol_error"
	StatusTransport = "transport_error"
)

// StepDurationRecord is one completed provider-step observation.
type StepDurationRecord struct {
	ProviderID string
	StepType   string
	Status     string
	Duration   time.Duration
}

// StepDurationRecorder consumes provider-step observations. Implementations
// may bridge to an OTel Float64Histogram, a test double, or a no-op.
type StepDurationRecorder interface {
	RecordProviderStep(ctx context.Context, record StepDurationRecord)
}

type noopStepDurationRecorder struct{}

func (noopStepDurationRecorder) RecordProviderStep(context.Context, StepDurationRecord) {}

// stepRecorderHolder gives atomic.Value a single concrete type to store: the
// interface must not be stored directly because different implementations have
// different dynamic types, which atomic.Value rejects.
type stepRecorderHolder struct {
	recorder StepDurationRecorder
}

var activeStepRecorder atomic.Value // stores stepRecorderHolder

func init() {
	activeStepRecorder.Store(stepRecorderHolder{recorder: noopStepDurationRecorder{}})
}

// StepDuration returns the process-wide recorder. It is never nil: before a
// backend is wired it is a no-op, so calling it from the driver has no side
// effect, goroutine or network connection.
func StepDuration() StepDurationRecorder {
	return activeStepRecorder.Load().(stepRecorderHolder).recorder
}

// SetStepDuration installs a recorder. Passing nil restores the no-op
// default rather than storing an untyped nil that would panic on use. It is
// intended for wiring at process start and for tests, not per-request swaps.
func SetStepDuration(recorder StepDurationRecorder) {
	if recorder == nil {
		recorder = noopStepDurationRecorder{}
	}
	activeStepRecorder.Store(stepRecorderHolder{recorder: recorder})
}
