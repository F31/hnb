package engine

import (
	"strings"
	"testing"
)

func TestValidateNodeAdditionsAcceptsBoundedLabels(t *testing.T) {
	parameters := map[string]any{"nodes": []any{map[string]any{
		"name": "worker-1", "role": "worker",
		"labels": map[string]any{"topology.kubernetes.io/zone": "az-1", "hnb.io/workload-host": "true"},
	}}}
	if err := validateNodeAdditions(parameters); err != nil {
		t.Fatal(err)
	}
	parameters["nodes"] = []any{map[string]any{
		"name": "worker-1", "role": "worker",
		"labels": map[string]any{"bad key": "bad value"},
	}}
	if err := validateNodeAdditions(parameters); err == nil || !strings.Contains(err.Error(), "label") {
		t.Fatalf("invalid label accepted: %v", err)
	}
}

func TestValidateNodeAdditionsAcceptsBoundedTaints(t *testing.T) {
	parameters := map[string]any{"nodes": []any{map[string]any{
		"name": "worker-1", "role": "worker", "taints": []any{"dedicated=hnb:NoSchedule"},
	}}}
	if err := validateNodeAdditions(parameters); err != nil {
		t.Fatal(err)
	}
	parameters["nodes"] = []any{map[string]any{
		"name": "worker-1", "role": "worker", "taints": []any{"bad taint"},
	}}
	if err := validateNodeAdditions(parameters); err == nil || !strings.Contains(err.Error(), "taint") {
		t.Fatalf("invalid taint accepted: %v", err)
	}
}
