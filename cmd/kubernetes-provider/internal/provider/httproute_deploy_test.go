package provider

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
)

func httpRouteDeployExecution(generation int64) ExecutionContext {
	execution := testExecution("httproute.deploy", generation)
	execution.Inputs = stringMapToAny(map[string]string{
		"namespace": "hnb-e2e", "name": "demo-route", "hostname": "app.example.test",
		"gateway_name": "hnb-lab", "gateway_namespace": "hnb-gateway",
		"gateway_section_name": "web", "service_name": "demo-svc", "service_port": "8080",
	})
	return execution
}

func gatewayObject(namespace, name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "gateway.networking.k8s.io/v1",
		"kind":       "Gateway",
		"metadata":   map[string]any{"namespace": namespace, "name": name},
	}}
}

func newHTTPRouteDynamicFake(objects ...runtime.Object) *fake.FakeDynamicClient {
	dyn := newHTTPRouteDynamicFakeWithoutGateway(objects...)
	_, _ = dyn.Resource(gatewayGVR).Namespace("hnb-gateway").Create(context.Background(), gatewayObject("hnb-gateway", "hnb-lab"), metav1.CreateOptions{})
	return dyn
}

func newHTTPRouteDynamicFakeWithoutGateway(objects ...runtime.Object) *fake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	return fake.NewSimpleDynamicClientWithCustomListKinds(scheme,
		map[schema.GroupVersionResource]string{httpRouteGVR: "HTTPRouteList", gatewayGVR: "GatewayList"}, objects...)
}

func managedHTTPRoute(execution ExecutionContext) *unstructured.Unstructured {
	route := desiredHTTPRoute(execution, "hnb-e2e", "demo-route", "app.example.test", "hnb-lab", "hnb-gateway", "web", "demo-svc", 8080)
	route.SetUID(types.UID("route-uid"))
	route.SetResourceVersion("1")
	return route
}

func TestHTTPRouteDeployCreatesManagedRoute(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	dyn := newHTTPRouteDynamicFake()
	result, err := NewExecutorWithDynamic(k8sfake.NewClientset(), dyn, allowedNamespaces(), 10).Execute(context.Background(), execution)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outputs["action"] != "httproute.deploy" || result.Outputs["name"] != "demo-route" {
		t.Fatalf("result = %#v", result)
	}
	route, err := dyn.Resource(httpRouteGVR).Namespace("hnb-e2e").Get(context.Background(), "demo-route", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if route.GetAnnotations()[managedByAnnotation] != managedByValue || route.GetAnnotations()[tenantAnnotation] != "tenant-a" {
		t.Fatalf("annotations = %v", route.GetAnnotations())
	}
	parents, _, _ := unstructured.NestedSlice(route.Object, "spec", "parentRefs")
	if len(parents) != 1 || parents[0].(map[string]any)["name"] != "hnb-lab" {
		t.Fatalf("parents = %#v", parents)
	}
	hosts, _, _ := unstructured.NestedStringSlice(route.Object, "spec", "hostnames")
	if len(hosts) != 1 || hosts[0] != "app.example.test" {
		t.Fatalf("hostnames = %#v", hosts)
	}
}

func TestHTTPRouteDeployExactReplay(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	dyn := newHTTPRouteDynamicFake(managedHTTPRoute(execution))
	result, err := NewExecutorWithDynamic(k8sfake.NewClientset(), dyn, allowedNamespaces(), 10).Execute(context.Background(), execution)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outputs["uid"] != "route-uid" {
		t.Fatalf("result = %#v", result)
	}
}

func TestHTTPRouteDeployEqualGenerationSpecConflict(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	stored := managedHTTPRoute(execution)
	if err := unstructured.SetNestedStringSlice(stored.Object, []string{"other.example.test"}, "spec", "hostnames"); err != nil {
		t.Fatal(err)
	}
	dyn := newHTTPRouteDynamicFake(stored)
	if _, err := NewExecutorWithDynamic(k8sfake.NewClientset(), dyn, allowedNamespaces(), 10).Execute(context.Background(), execution); err == nil ||
		!strings.Contains(err.Error(), "not an exact replay") {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPRouteDeployRejectsForeignRoute(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	foreign := managedHTTPRoute(execution)
	foreign.SetAnnotations(map[string]string{managedByAnnotation: "other-provider", tenantAnnotation: "tenant-a"})
	dyn := newHTTPRouteDynamicFake(foreign)
	if _, err := NewExecutorWithDynamic(k8sfake.NewClientset(), dyn, allowedNamespaces(), 10).Execute(context.Background(), execution); err == nil ||
		!strings.Contains(err.Error(), "not owned") {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPRouteDeployRequiresGateway(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	dyn := newHTTPRouteDynamicFakeWithoutGateway()
	if _, err := NewExecutorWithDynamic(k8sfake.NewClientset(), dyn, allowedNamespaces(), 10).Execute(context.Background(), execution); err == nil ||
		!strings.Contains(err.Error(), "gateway not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPRouteDeployRequiresDynamicClient(t *testing.T) {
	execution := httpRouteDeployExecution(1)
	if _, err := NewExecutor(k8sfake.NewClientset(), allowedNamespaces(), 10).Execute(context.Background(), execution); err == nil ||
		!strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("err = %v", err)
	}
}
