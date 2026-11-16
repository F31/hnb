package provider

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func networkPolicyInput(action string) LifecycleInput {
	return LifecycleInput{
		TargetID: "515eba09-0a41-5b92-b972-69af1f0f655c", Action: "network-policy",
		Parameters: map[string]any{
			"action": action, "namespace": "default", "name": "hnb-e2e",
			"description": "e2e",
			"podSelector": map[string]any{"app": "web"},
			"policyTypes": []any{"Ingress"},
			"ingress":     []any{map[string]any{"namespace": "frontend", "port": float64(80), "protocol": "TCP"}},
		},
	}
}

func TestApplyAndDeleteNetworkPolicy(t *testing.T) {
	client := fake.NewSimpleClientset()
	execution := ExecutionContext{TenantID: "tenant-a", OperationID: "op", StepID: "step"}
	applyInput := networkPolicyInput("apply")
	outputs, err := applyNetworkPolicyResource(context.Background(), client, execution, applyInput, "default", "hnb-e2e")
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "networkpolicy.created" {
		t.Fatalf("outputs = %+v", outputs)
	}
	created, err := client.NetworkingV1().NetworkPolicies("default").Get(context.Background(), "hnb-e2e", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	created.UID = "uid-1"
	if _, err := client.NetworkingV1().NetworkPolicies("default").Update(context.Background(), created, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	uid := "uid-1"
	if created.Labels["hnb.io/managed-by"] != networkPolicyManagedBy || len(created.Spec.Ingress) != 1 || len(created.Spec.PolicyTypes) != 1 {
		t.Fatalf("policy = %+v", created)
	}
	applyInput.Parameters["description"] = "updated"
	if outputs, err = applyNetworkPolicyResource(context.Background(), client, execution, applyInput, "default", "hnb-e2e"); err != nil || outputs["action"] != "networkpolicy.updated" {
		t.Fatalf("update outputs=%+v err=%v", outputs, err)
	}
	deleteInput := networkPolicyInput("delete")
	deleteInput.Parameters["expectedUID"] = uid
	if outputs, err = deleteNetworkPolicyResource(context.Background(), client, execution, deleteInput, "default", "hnb-e2e"); err != nil || outputs["action"] != "networkpolicy.deleted" {
		t.Fatalf("delete outputs=%+v err=%v", outputs, err)
	}
	if _, err := client.NetworkingV1().NetworkPolicies("default").Get(context.Background(), "hnb-e2e", metav1.GetOptions{}); err == nil {
		t.Fatal("network policy still exists")
	}
}

func TestDeleteNetworkPolicyRejectsUIDMismatch(t *testing.T) {
	client := fake.NewSimpleClientset()
	execution := ExecutionContext{TenantID: "tenant-a", OperationID: "op", StepID: "step"}
	if _, err := applyNetworkPolicyResource(context.Background(), client, execution, networkPolicyInput("apply"), "default", "hnb-e2e"); err != nil {
		t.Fatal(err)
	}
	deleteInput := networkPolicyInput("delete")
	deleteInput.Parameters["expectedUID"] = "wrong"
	if _, err := deleteNetworkPolicyResource(context.Background(), client, execution, deleteInput, "default", "hnb-e2e"); err == nil {
		t.Fatal("mismatched UID was accepted")
	}
}

func TestRollbackNetworkPolicyRestoresPreviousRevision(t *testing.T) {
	client := fake.NewSimpleClientset()
	execution := ExecutionContext{TenantID: "tenant-a", OperationID: "op-1", StepID: "step-1"}
	first := networkPolicyInput("apply")
	first.Parameters["description"] = "first"
	first.Parameters["ingress"] = []any{map[string]any{"namespace": "frontend", "port": float64(8080), "protocol": "TCP"}}
	if _, err := applyNetworkPolicyResource(context.Background(), client, execution, first, "default", "hnb-e2e"); err != nil {
		t.Fatal(err)
	}
	created, err := client.NetworkingV1().NetworkPolicies("default").Get(context.Background(), "hnb-e2e", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	created.UID = "uid-rollback"
	if _, err := client.NetworkingV1().NetworkPolicies("default").Update(context.Background(), created, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	second := networkPolicyInput("apply")
	second.Parameters["description"] = "second"
	second.Parameters["ingress"] = []any{map[string]any{"namespace": "frontend", "port": float64(9090), "protocol": "TCP"}}
	execution.OperationID, execution.StepID = "op-2", "step-2"
	if _, err := applyNetworkPolicyResource(context.Background(), client, execution, second, "default", "hnb-e2e"); err != nil {
		t.Fatal(err)
	}
	rollback := networkPolicyInput("rollback")
	rollback.Parameters["expectedUID"] = "uid-rollback"
	execution.OperationID, execution.StepID = "op-3", "step-3"
	outputs, err := rollbackNetworkPolicyResource(context.Background(), client, execution, rollback, "default", "hnb-e2e")
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "networkpolicy.rolled-back" {
		t.Fatalf("outputs = %+v", outputs)
	}
	restored, err := client.NetworkingV1().NetworkPolicies("default").Get(context.Background(), "hnb-e2e", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Annotations["hnb.io/description"] != "first" || restored.Spec.Ingress[0].Ports[0].Port.IntValue() != 8080 {
		t.Fatalf("rollback did not restore previous revision: %+v", restored)
	}
	if restored.Annotations[networkPolicyPreviousSpec] == "" {
		t.Fatal("rollback did not retain the current revision for undo")
	}
}
