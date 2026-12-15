package provider

import (
	"testing"

	"github.com/F31/hnb/pkg/tenantlabels"
	"k8s.io/client-go/kubernetes/fake"
)

func TestDesiredDeploymentInTenantNamespaceInjectsTenantLabel(t *testing.T) {
	execution := testExecution("deploy", 1)
	execution.Inputs = stringMapToAny(map[string]string{
		"namespace": "t-acme-w-prod", "name": "demo", "image": "registry.k8s.io/pause:3.10", "replicas": "1",
	})
	executor := NewExecutor(fake.NewClientset(), map[string]struct{}{"t-acme-w-prod": {}}, 10)
	deployment, err := executor.desiredDeployment(execution, "t-acme-w-prod", "demo")
	if err != nil {
		t.Fatalf("desired deployment: %v", err)
	}
	if deployment.Labels[tenantlabels.LabelTenantID] != "tenant-a" {
		t.Fatalf("deployment labels = %#v", deployment.Labels)
	}
	if deployment.Spec.Template.Labels[tenantlabels.LabelTenantID] != "tenant-a" {
		t.Fatalf("pod template labels = %#v", deployment.Spec.Template.Labels)
	}
	if _, leaked := deployment.Spec.Selector.MatchLabels[tenantlabels.LabelTenantID]; leaked {
		t.Fatalf("selector must stay immutable: %#v", deployment.Spec.Selector.MatchLabels)
	}
	if deployment.Spec.Template.Labels["hnb.io/workload"] != "demo" {
		t.Fatalf("selector label lost from template: %#v", deployment.Spec.Template.Labels)
	}
}

func TestDesiredDeploymentInPlatformNamespaceDoesNotInjectTenantLabel(t *testing.T) {
	execution := testExecution("deploy", 1)
	executor := NewExecutor(fake.NewClientset(), allowedNamespaces(), 10)
	deployment, err := executor.desiredDeployment(execution, "hnb-e2e", "demo")
	if err != nil {
		t.Fatalf("desired deployment: %v", err)
	}
	if _, present := deployment.Labels[tenantlabels.LabelTenantID]; present {
		t.Fatalf("platform namespace got tenant label: %#v", deployment.Labels)
	}
	if _, present := deployment.Spec.Template.Labels[tenantlabels.LabelTenantID]; present {
		t.Fatalf("platform pod template got tenant label: %#v", deployment.Spec.Template.Labels)
	}
}

func TestDesiredDeploymentRejectsInvalidTenantIDInTenantNamespace(t *testing.T) {
	execution := testExecution("deploy", 1)
	execution.TenantID = "tenant a"
	execution.Inputs = stringMapToAny(map[string]string{
		"namespace": "t-acme-w-prod", "name": "demo", "image": "registry.k8s.io/pause:3.10", "replicas": "1",
	})
	executor := NewExecutor(fake.NewClientset(), map[string]struct{}{"t-acme-w-prod": {}}, 10)
	if _, err := executor.desiredDeployment(execution, "t-acme-w-prod", "demo"); err == nil {
		t.Fatal("expected invalid tenant label error")
	}
}
