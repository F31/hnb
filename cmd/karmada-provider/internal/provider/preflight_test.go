package provider

import (
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	fakediscovery "k8s.io/client-go/discovery/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestServedResourcesRequiresKubeClient(t *testing.T) {
	prop := &Propagator{}
	if _, err := prop.ServedResources(); err == nil {
		t.Fatal("expected an error when no kube client is configured")
	}
}

func TestServedResourcesReturnsDiscoveredLists(t *testing.T) {
	client := k8sfake.NewSimpleClientset()
	discovery, ok := client.Discovery().(*fakediscovery.FakeDiscovery)
	if !ok {
		t.Fatalf("unexpected discovery type %T", client.Discovery())
	}
	discovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "policy.karmada.io/v1alpha1",
			APIResources: []metav1.APIResource{{Name: "propagationpolicies", Kind: "PropagationPolicy"}},
		},
		{
			GroupVersion: "cluster.karmada.io/v1alpha1",
			APIResources: []metav1.APIResource{{Name: "clusters", Kind: "Cluster"}},
		},
	}

	prop := &Propagator{kubeClient: client}
	lists, err := prop.ServedResources()
	if err != nil {
		t.Fatalf("served resources: %v", err)
	}
	if len(lists) != 2 {
		t.Fatalf("lists = %d, want 2", len(lists))
	}
	seen := map[string]bool{}
	for _, list := range lists {
		seen[list.GroupVersion] = true
	}
	for _, want := range []string{"policy.karmada.io/v1alpha1", "cluster.karmada.io/v1alpha1"} {
		if !seen[want] {
			t.Fatalf("discovery response missing %s: %v", want, seen)
		}
	}
}

func TestServedResourcesToleratesPartialGroupDiscoveryFailure(t *testing.T) {
	client := k8sfake.NewSimpleClientset()
	discoveryClient, ok := client.Discovery().(*fakediscovery.FakeDiscovery)
	if !ok {
		t.Fatalf("unexpected discovery type %T", client.Discovery())
	}
	discoveryClient.Resources = []*metav1.APIResourceList{
		{GroupVersion: "policy.karmada.io/v1alpha1", APIResources: []metav1.APIResource{{Name: "propagationpolicies"}}},
		{GroupVersion: "cluster.karmada.io/v1alpha1", APIResources: []metav1.APIResource{{Name: "clusters"}}},
	}
	// An unrelated aggregated API being down must not crash-loop the provider;
	// the required APIs are still verified against the partial result.
	client.PrependReactor("get", "resource", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, &discovery.ErrGroupDiscoveryFailed{
			Groups: map[schema.GroupVersion]error{
				{Group: "metrics.k8s.io", Version: "v1beta1"}: errors.New("service unavailable"),
			},
		}
	})

	lists, err := (&Propagator{kubeClient: client}).ServedResources()
	if err != nil {
		t.Fatalf("partial discovery must not be fatal: %v", err)
	}
	if len(lists) != 2 {
		t.Fatalf("lists = %d, want the discoverable 2", len(lists))
	}
}

func TestServedResourcesFailsOnFullDiscoveryFailure(t *testing.T) {
	client := k8sfake.NewSimpleClientset()
	client.PrependReactor("get", "resource", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})

	if _, err := (&Propagator{kubeClient: client}).ServedResources(); err == nil {
		t.Fatal("a non-group discovery failure must be returned so the preflight fails closed")
	}
}
