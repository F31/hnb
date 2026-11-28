package engine

import (
	"strings"
	"testing"
)

func clusterwideBody(kind, parameters string) []byte {
	return []byte(`{"apiVersion":"hnb.io/v1","kind":"` + kind + `","metadata":{"idempotencyKey":"cw-1","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"parameters":` + parameters + `}}`)
}

func TestClusterwidePolicyIntentsValidateAndPlan(t *testing.T) {
	apply, err := ParseRuntimeIntent(clusterwideBody("ApplyClusterwidePolicy", `{"action":"apply","name":"allow-web","policy":{"endpointSelector":{"matchLabels":{"app":"web"}},"ingress":[]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !IsClusterIntentKind(apply.Kind) {
		t.Fatal("clusterwide policy is not a cluster intent")
	}
	plan, err := NewPlanner(goldenLifecycleResolver{}).Plan(apply, "tenant-a", "", "", "", "actor-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].StepType != "runtime_target.kubernetes.clusterwide-policy" {
		t.Fatalf("steps = %+v", plan.Steps)
	}
	if _, err := ParseRuntimeIntent(clusterwideBody("ApplyClusterwidePolicy", `{"action":"apply","name":"x","policy":{"unsupported":true}}`)); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("unsupported policy field accepted: %v", err)
	}
	del, err := ParseRuntimeIntent(clusterwideBody("DeleteClusterwidePolicy", `{"action":"delete","name":"allow-web","expectedUID":"uid-a"}`))
	if err != nil {
		t.Fatal(err)
	}
	plan, err = NewPlanner(goldenLifecycleResolver{}).Plan(del, "tenant-a", "", "", "", "actor-a")
	if err != nil || len(plan.Steps) != 1 || plan.Steps[0].StepType != "runtime_target.kubernetes.clusterwide-policy" {
		t.Fatalf("delete plan = %+v err=%v", plan.Steps, err)
	}
}
