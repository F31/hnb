package gitops

import (
	"context"
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func argoApplication(name, revision, bundleDigest, syncStatus string) *unstructured.Unstructured {
	app := &unstructured.Unstructured{}
	app.SetAPIVersion("argoproj.io/v1alpha1")
	app.SetKind("Application")
	app.SetNamespace("argocd")
	app.SetName(name)
	if bundleDigest != "" {
		app.SetAnnotations(map[string]string{AnnBundleDigest: bundleDigest})
	}
	_ = unstructured.SetNestedField(app.Object, revision, "spec", "source", "targetRevision")
	_ = unstructured.SetNestedField(app.Object, syncStatus, "status", "sync", "status")
	_ = unstructured.SetNestedField(app.Object, "Healthy", "status", "health", "status")
	return app
}

func fakeArgoClient(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	gvr := schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme,
		map[schema.GroupVersionResource]string{gvr: "ApplicationList"}, objects...)
}

func TestArgoReaderMapsApplicationState(t *testing.T) {
	reader := NewArgoReader(fakeArgoClient(argoApplication("tenant-alpha-warehouse", digestChart, digestRel, "Synced")))
	apps, err := reader.Applications(context.Background(), "argocd")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	state, ok := apps["tenant-alpha-warehouse"]
	if !ok {
		t.Fatalf("application missing from result: %v", apps)
	}
	if state.TargetRevision != digestChart {
		t.Fatalf("targetRevision = %q", state.TargetRevision)
	}
	if state.BundleDigest != digestRel {
		t.Fatalf("bundle digest = %q", state.BundleDigest)
	}
	if state.SyncStatus != "Synced" || state.Health != "Healthy" {
		t.Fatalf("sync/health = %q/%q", state.SyncStatus, state.Health)
	}
}

func TestArgoReaderTreatsUnknownResourceAsAbsent(t *testing.T) {
	// A cluster without Argo CD answers with a 404 for the resource type. The
	// reader must report "not served", not "list failed".
	notFound := apierrors.NewNotFound(schema.GroupResource{Group: "argoproj.io", Resource: "applications"}, "")
	if !isResourceAbsent(notFound) {
		t.Fatal("a 404 for an unknown resource must be treated as absent")
	}
	if isResourceAbsent(errors.New("connection refused")) {
		t.Fatal("a transport error must not be treated as absent")
	}
	if !isResourceAbsent(errors.New("the server could not find the requested resource")) {
		t.Fatal("the API server's unknown-resource message must be treated as absent")
	}
}

// A nil client is a configuration, not a crash: the controller runs without any
// delivery-controller integration when the flip is off.
func TestArgoReaderWithoutClientIsAbsent(t *testing.T) {
	if _, err := NewArgoReader(nil).Applications(context.Background(), "argocd"); !errors.Is(err, ErrFlavorAbsent) {
		t.Fatalf("err = %v, want ErrFlavorAbsent", err)
	}
}
