package provider

import (
	"context"
	"strings"
	"testing"
)

type recordingExecutor struct {
	calls  int
	inputs map[string]any
}

func (e *recordingExecutor) Execute(_ context.Context, execution ExecutionContext) (Result, error) {
	e.calls++
	e.inputs = execution.Inputs
	return Result{}, nil
}

func TestMultiExecutorRoutesByTarget(t *testing.T) {
	targetID := "47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc"
	defaultExecutor := &recordingExecutor{}
	targetExecutor := &recordingExecutor{}
	router := NewMultiExecutor(defaultExecutor, "", map[string]ExecutorAPI{targetID: targetExecutor})

	if _, err := router.Execute(context.Background(), ExecutionContext{Inputs: map[string]any{"target_id": targetID, "namespace": "hnb-app"}}); err != nil {
		t.Fatal(err)
	}
	if targetExecutor.calls != 1 || defaultExecutor.calls != 0 {
		t.Fatalf("target calls=%d default calls=%d", targetExecutor.calls, defaultExecutor.calls)
	}
	if _, ok := targetExecutor.inputs["target_id"]; ok {
		t.Fatalf("target_id leaked into executor inputs: %#v", targetExecutor.inputs)
	}
	if targetExecutor.inputs["namespace"] != "hnb-app" {
		t.Fatalf("inputs = %#v", targetExecutor.inputs)
	}
}

func TestMultiExecutorFallsBackWithoutTarget(t *testing.T) {
	defaultExecutor := &recordingExecutor{}
	router := NewMultiExecutor(defaultExecutor, "", nil)
	if _, err := router.Execute(context.Background(), ExecutionContext{Inputs: map[string]any{"namespace": "hnb-app"}}); err != nil {
		t.Fatal(err)
	}
	if defaultExecutor.calls != 1 {
		t.Fatalf("default calls = %d", defaultExecutor.calls)
	}
}

func TestMultiExecutorUsesDefaultTargetID(t *testing.T) {
	targetID := "8b779d1f-8716-5fc8-9950-766ae626e70f"
	defaultExecutor := &recordingExecutor{}
	router := NewMultiExecutor(defaultExecutor, targetID, nil)
	if _, err := router.Execute(context.Background(), ExecutionContext{Inputs: map[string]any{"target_id": targetID}}); err != nil {
		t.Fatal(err)
	}
	if defaultExecutor.calls != 1 {
		t.Fatalf("default calls = %d", defaultExecutor.calls)
	}
}

func TestMultiExecutorRejectsUnknownOrMalformedTarget(t *testing.T) {
	router := NewMultiExecutor(&recordingExecutor{}, "", nil)
	for _, targetID := range []string{"not-a-uuid", "47f3334e-54d1-5e6f-9bad-edb6fa4bbbfb"} {
		_, err := router.Execute(context.Background(), ExecutionContext{Inputs: map[string]any{"target_id": targetID}})
		if err == nil || !strings.Contains(err.Error(), "not configured") && !strings.Contains(err.Error(), "canonical UUID") {
			t.Fatalf("target %q error = %v", targetID, err)
		}
	}
}
