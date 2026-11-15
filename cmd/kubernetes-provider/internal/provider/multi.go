package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// ExecutorAPI is the per-cluster execution surface used by the HTTP handler.
type ExecutorAPI interface {
	Execute(ctx context.Context, execution ExecutionContext) (Result, error)
}

// MultiExecutor routes a step to the cluster client registered for the
// binding's target_id. Plans without target_id continue to use the default
// cluster for backward compatibility.
type MultiExecutor struct {
	defaultExecutor ExecutorAPI
	defaultTargetID string
	targets         map[string]ExecutorAPI
}

func NewMultiExecutor(defaultExecutor ExecutorAPI, defaultTargetID string, targets map[string]ExecutorAPI) *MultiExecutor {
	return &MultiExecutor{defaultExecutor: defaultExecutor, defaultTargetID: defaultTargetID, targets: targets}
}

func (m *MultiExecutor) Execute(ctx context.Context, execution ExecutionContext) (Result, error) {
	targetID, hasTarget := execution.Inputs["target_id"]
	if !hasTarget || strings.TrimSpace(fmt.Sprint(targetID)) == "" {
		if m.defaultExecutor == nil {
			return Result{}, invalid("target_id is required when no default cluster is configured")
		}
		return m.defaultExecutor.Execute(ctx, execution)
	}
	parsed, err := uuid.Parse(strings.TrimSpace(fmt.Sprint(targetID)))
	if err != nil || parsed.String() != strings.TrimSpace(fmt.Sprint(targetID)) {
		return Result{}, invalid("target_id must be a canonical UUID")
	}
	canonical := parsed.String()
	executor := m.targets[canonical]
	if executor == nil && m.defaultExecutor != nil && canonical == m.defaultTargetID {
		executor = m.defaultExecutor
	}
	if executor == nil {
		return Result{}, invalid("target %q is not configured on this provider", canonical)
	}
	capacity := len(execution.Inputs) - 1
	if capacity < 0 {
		capacity = 0
	}
	inputs := make(map[string]any, capacity)
	for key, value := range execution.Inputs {
		if key != "target_id" {
			inputs[key] = value
		}
	}
	execution.Inputs = inputs
	return executor.Execute(ctx, execution)
}
