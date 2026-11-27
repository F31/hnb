package provider

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
)

func gatewayTestClass() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "gateway.networking.k8s.io/v1",
		"kind":       "GatewayClass",
		"metadata":   map[string]any{"name": "traefik"},
		"status": map[string]any{"conditions": []any{
			map[string]any{"type": "Accepted", "status": "True"},
		}},
	}}
}

func gatewayTestDynamic(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	for _, kind := range []string{"GatewayClass", "Gateway", "HTTPRoute"} {
		gvk := schema.GroupVersionKind{Group: "gateway.networking.k8s.io", Version: "v1", Kind: kind}
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(kind+"List"), &unstructured.UnstructuredList{})
	}
	referenceGVK := schema.GroupVersionKind{Group: "gateway.networking.k8s.io", Version: "v1beta1", Kind: "ReferenceGrant"}
	scheme.AddKnownTypeWithName(referenceGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(referenceGVK.GroupVersion().WithKind("ReferenceGrantList"), &unstructured.UnstructuredList{})
	listKinds := map[schema.GroupVersionResource]string{
		gatewayClassGVR:   "GatewayClassList",
		gatewayGVR:        "GatewayList",
		httpRouteGVR:      "HTTPRouteList",
		referenceGrantGVR: "ReferenceGrantList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, objects...)
}

func gatewayInput(action string, listeners []any) LifecycleInput {
	return LifecycleInput{Parameters: map[string]any{
		"action": action, "resourceKind": "Gateway", "namespace": "default", "name": "edge",
		"gatewayClassName": "traefik", "description": "edge gateway", "listeners": listeners,
		"expectedUID": "uid-1",
	}}
}

func TestGatewayApplyUpdateAndRollback(t *testing.T) {
	ctx := context.Background()
	dyn := gatewayTestDynamic(gatewayTestClass())
	typed := fake.NewSimpleClientset()
	input := gatewayInput("apply", []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}})
	outputs, err := gatewayResource(ctx, typed, dyn, ExecutionContext{}, input, "apply", "default", "edge")
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "gateway.created" {
		t.Fatalf("outputs = %+v", outputs)
	}
	updatedInput := gatewayInput("apply", []any{map[string]any{"name": "http", "port": float64(8080), "protocol": "HTTP"}})
	if _, err := gatewayResource(ctx, typed, dyn, ExecutionContext{}, updatedInput, "apply", "default", "edge"); err != nil {
		t.Fatal(err)
	}
	existing, err := dyn.Resource(gatewayGVR).Namespace("default").Get(ctx, "edge", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	existing.SetUID("uid-1")
	if _, err := dyn.Resource(gatewayGVR).Namespace("default").Update(ctx, existing, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	input.Parameters["expectedUID"] = "uid-1"
	outputs, err = gatewayResource(ctx, typed, dyn, ExecutionContext{}, input, "rollback", "default", "edge")
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "gateway.rolled-back" {
		t.Fatalf("outputs = %+v", outputs)
	}
	gateway, err := dyn.Resource(gatewayGVR).Namespace("default").Get(ctx, "edge", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	listeners, _, _ := unstructured.NestedSlice(gateway.Object, "spec", "listeners")
	port := listeners[0].(map[string]any)["port"]
	if port != float64(80) {
		t.Fatalf("rollback listener port = %v", port)
	}
}

func TestGatewayRejectsUnacceptedClass(t *testing.T) {
	ctx := context.Background()
	class := gatewayTestClass()
	class.Object["status"] = map[string]any{"conditions": []any{}}
	dyn := gatewayTestDynamic(class)
	input := gatewayInput("apply", []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}})
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, input, "apply", "default", "edge"); err == nil {
		t.Fatal("unaccepted gateway class was allowed")
	}
}

func TestGatewayDeleteChecksOwnershipAndUID(t *testing.T) {
	ctx := context.Background()
	dyn := gatewayTestDynamic(gatewayTestClass())
	input := gatewayInput("apply", []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}})
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, input, "apply", "default", "edge"); err != nil {
		t.Fatal(err)
	}
	existing, err := dyn.Resource(gatewayGVR).Namespace("default").Get(ctx, "edge", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	existing.SetUID("uid-1")
	if _, err := dyn.Resource(gatewayGVR).Namespace("default").Update(ctx, existing, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	input.Parameters["expectedUID"] = "wrong-uid"
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, input, "delete", "default", "edge"); err == nil {
		t.Fatal("mismatched UID delete was allowed")
	}
	input.Parameters["expectedUID"] = "uid-1"
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, input, "delete", "default", "edge"); err != nil {
		t.Fatal(err)
	}
	if _, err := dyn.Resource(gatewayGVR).Namespace("default").Get(ctx, "edge", metav1.GetOptions{}); err == nil {
		t.Fatal("gateway was not deleted")
	}
}

func TestHTTPRouteApplyValidatesGatewayAndBackend(t *testing.T) {
	ctx := context.Background()
	dyn := gatewayTestDynamic(gatewayTestClass())
	gatewayParams := map[string]any{
		"action": "apply", "resourceKind": "Gateway", "namespace": "default", "name": "edge",
		"gatewayClassName": "traefik", "listeners": []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}},
	}
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, LifecycleInput{Parameters: gatewayParams}, "apply", "default", "edge"); err != nil {
		t.Fatal(err)
	}
	service := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 80}}}}
	typed := fake.NewSimpleClientset(service)
	params := map[string]any{
		"action": "apply", "resourceKind": "HTTPRoute", "namespace": "default", "name": "web-route",
		"parentRefs": []any{map[string]any{"name": "edge", "sectionName": "http"}},
		"hostnames":  []any{"web.example.com"},
		"rules":      []any{map[string]any{"path": "/", "pathType": "PathPrefix", "backendRefs": []any{map[string]any{"name": "web", "port": float64(80)}}}},
	}
	input := LifecycleInput{Parameters: params}
	outputs, err := httpRouteResource(ctx, typed, dyn, ExecutionContext{}, input, "apply", "default", "web-route")
	if err != nil {
		t.Fatal(err)
	}
	if outputs["action"] != "httproute.created" {
		t.Fatalf("outputs = %+v", outputs)
	}
	missing := map[string]any{"name": "missing", "port": float64(80)}
	params["rules"] = []any{map[string]any{"backendRefs": []any{missing}}}
	if _, err := httpRouteResource(ctx, typed, dyn, ExecutionContext{}, input, "apply", "default", "web-route"); err == nil {
		t.Fatal("missing backend service was allowed")
	}
}

func TestGatewayRejectsHTTPSListenerWithoutCertificate(t *testing.T) {
	ctx := context.Background()
	dyn := gatewayTestDynamic(gatewayTestClass())
	input := gatewayInput("apply", []any{map[string]any{"name": "https", "port": float64(443), "protocol": "HTTPS"}})
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, input, "apply", "default", "edge"); err == nil {
		t.Fatal("HTTPS listener without certificate was allowed")
	}
}

func TestHTTPRouteCrossNamespaceBackendRequiresReferenceGrant(t *testing.T) {
	ctx := context.Background()
	dyn := gatewayTestDynamic(gatewayTestClass())
	gatewayParams := map[string]any{
		"action": "apply", "resourceKind": "Gateway", "namespace": "default", "name": "edge",
		"gatewayClassName": "traefik", "listeners": []any{map[string]any{"name": "http", "port": float64(80), "protocol": "HTTP"}},
	}
	if _, err := gatewayResource(ctx, fake.NewSimpleClientset(), dyn, ExecutionContext{}, LifecycleInput{Parameters: gatewayParams}, "apply", "default", "edge"); err != nil {
		t.Fatal(err)
	}
	service := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "backend"}, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 80}}}}
	typed := fake.NewSimpleClientset(service)
	params := map[string]any{
		"action": "apply", "resourceKind": "HTTPRoute", "namespace": "default", "name": "web-route",
		"parentRefs": []any{map[string]any{"name": "edge"}},
		"rules":      []any{map[string]any{"backendRefs": []any{map[string]any{"namespace": "backend", "name": "web", "port": float64(80)}}}},
	}
	input := LifecycleInput{Parameters: params}
	if _, err := httpRouteResource(ctx, typed, dyn, ExecutionContext{}, input, "apply", "default", "web-route"); err == nil {
		t.Fatal("cross-namespace backend without ReferenceGrant was allowed")
	}
	grant := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "gateway.networking.k8s.io/v1beta1", "kind": "ReferenceGrant",
		"metadata": map[string]any{"name": "allow-web", "namespace": "backend"},
		"spec": map[string]any{
			"from": []any{map[string]any{"group": "gateway.networking.k8s.io", "kind": "HTTPRoute", "namespace": "default"}},
			"to":   []any{map[string]any{"group": "", "kind": "Service", "name": "web"}},
		},
	}}
	if _, err := dyn.Resource(referenceGrantGVR).Namespace("backend").Create(ctx, grant, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := httpRouteResource(ctx, typed, dyn, ExecutionContext{}, input, "apply", "default", "web-route"); err != nil {
		t.Fatal(err)
	}
	route, err := dyn.Resource(httpRouteGVR).Namespace("default").Get(ctx, "web-route", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rules, _, _ := unstructured.NestedSlice(route.Object, "spec", "rules")
	backends, _ := rules[0].(map[string]any)["backendRefs"].([]any)
	if backends[0].(map[string]any)["namespace"] != "backend" {
		t.Fatalf("backendRef namespace not persisted: %+v", backends)
	}
}
