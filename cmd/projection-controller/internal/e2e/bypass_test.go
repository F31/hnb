package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
	"github.com/F31/hnb/cmd/projection-controller/internal/kube"
	"github.com/F31/hnb/cmd/projection-controller/internal/projection"
)

const (
	testNamespace  = "platform-system"
	controllerName = "hnb-projection-controller"
	tenantA        = "tenant-acme"
	opUUID         = "11111111-1111-4111-8111-111111111111"
)

func gvrOf(res projection.Resource) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: projection.Group, Version: projection.Version, Resource: res.Plural}
}

// newFakeCluster builds a dynamic client whose scheme knows the five projection
// kinds. The apply reactor is installed by this test rather than left to the fake
// for two reasons, both documented in doc.go:
//
//   - the fake tracker requires an object to exist before it can be patched, while
//     an apiserver creates it on first server-side apply;
//   - the fake's apply runs strategic merge against an unstructured object, which
//     fails outright on the `metadata` key ("unable to find api field in struct
//     Unstructured").
//
// The replacement merges at the top level: every key the payload names is taken
// from the payload, keys it does not name are left alone. That is weaker than
// server-side apply (no field ownership, no conflict resolution) and is stated as
// such — it is enough to prove the controller rewrites what it owns.
func newFakeCluster(t *testing.T) *dynamicfake.FakeDynamicClient {
	t.Helper()
	scheme := runtime.NewScheme()
	listKinds := map[schema.GroupVersionResource]string{}
	for _, res := range projection.Resources() {
		gv := schema.GroupVersion{Group: projection.Group, Version: projection.Version}
		scheme.AddKnownTypeWithName(gv.WithKind(res.Kind), &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gv.WithKind(res.Kind+"List"), &unstructured.UnstructuredList{})
		listKinds[gvrOf(res)] = res.Kind + "List"
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds)
	client.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch, ok := action.(k8stesting.PatchAction)
		if !ok || patch.GetPatchType() != types.ApplyPatchType {
			return false, nil, nil
		}
		gvr := patch.GetResource()
		ns := patch.GetNamespace()
		name := patch.GetName()

		payload := map[string]any{}
		if err := json.Unmarshal(patch.GetPatch(), &payload); err != nil {
			return true, nil, err
		}

		obj := &unstructured.Unstructured{Object: map[string]any{}}
		if existing, err := client.Tracker().Get(gvr, ns, name); err == nil {
			obj = existing.(*unstructured.Unstructured).DeepCopy()
		} else if !apierrors.IsNotFound(err) {
			return true, nil, err
		}
		for key, value := range payload {
			if key == "metadata" {
				// Status is applied through the subresource, and its payload names
				// only name and namespace. Replacing metadata wholesale would drop
				// the labels the controller set on the spec apply, which then makes
				// the next ListManaged miss the object. Merge the metadata map the
				// way field ownership would keep it.
				metadata, _ := obj.Object["metadata"].(map[string]any)
				if metadata == nil {
					metadata = map[string]any{}
				}
				if incoming, ok := value.(map[string]any); ok {
					for mk, mv := range incoming {
						metadata[mk] = mv
					}
				}
				obj.Object[key] = metadata
				continue
			}
			obj.Object[key] = value
		}
		obj.SetName(name)
		if ns != "" {
			obj.SetNamespace(ns)
		}

		if _, err := client.Tracker().Get(gvr, ns, name); err == nil {
			err = client.Tracker().Update(gvr, obj, ns)
			return true, obj, err
		}
		err := client.Tracker().Create(gvr, obj, ns)
		return true, obj, err
	})
	return client
}

func newController(t *testing.T, client dynamic.Interface, reader projection.Reader) *projection.Controller {
	t.Helper()
	return &projection.Controller{
		Reader:         reader,
		Writer:         kube.NewWriter(client, testNamespace, controllerName, controllerName),
		ControllerName: controllerName,
		Now:            func() time.Time { return time.Date(2026, 12, 12, 4, 0, 0, 0, time.UTC) },
		Logf:           func(string, ...any) {},
	}
}

// stubReader is the fact side. It has read methods only — the compile-time half of
// "the controller cannot write facts" — so the test proves the runtime half: that
// a reconcile pass with real API calls still does not touch anything else.
type stubReader struct {
	operations []facts.Operation
}

func (s *stubReader) RuntimeTargets(context.Context) ([]facts.RuntimeTarget, error) { return nil, nil }
func (s *stubReader) Operations(context.Context) ([]facts.Operation, error)         { return s.operations, nil }
func (s *stubReader) Releases(context.Context) ([]facts.Release, error)             { return nil, nil }
func (s *stubReader) BackupPolicies(context.Context) ([]facts.BackupPolicy, error)  { return nil, nil }
func (s *stubReader) MaintenancePolicies(context.Context) ([]facts.MaintenancePolicy, error) {
	return nil, nil
}
func (s *stubReader) VerifiedArtifactDigests(context.Context, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func oneOperation() facts.Operation {
	return facts.Operation{
		ID:             opUUID,
		TenantID:       tenantA,
		OperationType:  "deploy",
		Status:         "succeeded",
		InitiatedBy:    "user:alice",
		ApprovedBy:     "user:bob",
		IdempotencyKey: "idem-1",
		PlanDigest:     strings.Repeat("a", 64),
		CreatedAt:      time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC),
		UpdatedAt:      time.Date(2026, 12, 12, 3, 30, 0, 0, time.UTC),
	}
}

func listKind(t *testing.T, client dynamic.Interface, res projection.Resource) []unstructured.Unstructured {
	t.Helper()
	list, err := client.Resource(gvrOf(res)).Namespace(testNamespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list %s: %v", res.Plural, err)
	}
	return list.Items
}

// TestReconcileTouchesNothingOutsideTheProjectionGroup is the core 6.7 assertion.
//
// It does not inspect what the controller says it does; it inspects the API calls
// it made. A full pass — five kinds, one create, two status writes — must stay
// inside platform.hnb.io with the four verbs the Role grants. Anything else (a Pod,
// a Job, a HelmRelease, a plain create) would mean an applied projection can reach
// the execution plane, which is exactly the bypass the requirement forbids.
func TestReconcileTouchesNothingOutsideTheProjectionGroup(t *testing.T) {
	client := newFakeCluster(t)
	controller := newController(t, client, &stubReader{operations: []facts.Operation{oneOperation()}})

	reports, err := controller.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(reports) != len(projection.Resources()) {
		t.Fatalf("expected one report per kind, got %d", len(reports))
	}

	allowed := map[string]bool{"get": true, "list": true, "patch": true, "delete": true}
	actions := client.Actions()
	if len(actions) == 0 {
		t.Fatal("no API calls recorded; the pass would have proved nothing")
	}
	for _, action := range actions {
		gvr := action.GetResource()
		if gvr.Group != projection.Group {
			t.Errorf("verb %q on %s/%s: the projection writer reached outside %s",
				action.GetVerb(), gvr.Group, gvr.Resource, projection.Group)
		}
		if !allowed[action.GetVerb()] {
			t.Errorf("verb %q on %s is not in the granted set (get/list/patch/delete)", action.GetVerb(), gvr.Resource)
		}
	}

	// The write side of the same claim, observed on the cluster instead of on the
	// call log: exactly one projection object exists, and no execution object does.
	objects := listKind(t, client, projection.HnbOperation)
	if len(objects) != 1 {
		t.Fatalf("expected exactly one HnbOperation, got %d", len(objects))
	}
	if objects[0].GetName() == "" {
		t.Fatal("projected object has no name")
	}
}

// TestManualProjectionIsNotPruned covers the reverse direction: an object that
// looks like a projection but was not written by this controller must survive a
// reconcile pass, even when no fact row backs it.
//
// Pruning is gated on spec.provenance.controller, not on the managed-by label, so
// a hand-written object — or one written by another controller that reused the
// labels — is left alone. Reporting it as drift is not enough on its own: deleting
// it would be this controller asserting ownership it does not have, and would let
// a GitOps tool's object disappear because it happened to share a label.
func TestManualProjectionIsNotPruned(t *testing.T) {
	client := newFakeCluster(t)
	manual := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": projection.Group + "/" + projection.Version,
		"kind":       projection.HnbOperation.Kind,
		"metadata": map[string]any{
			"name":      "acme-manual-handoff",
			"namespace": testNamespace,
			// Same labels the controller uses: the label is not the ownership test.
			"labels": map[string]any{
				projection.LabelFactTable: projection.HnbOperation.FactTable,
				projection.LabelManagedBy: controllerName,
			},
		},
		"spec": map[string]any{
			"operationId":   "hand-written",
			"tenantId":      tenantA,
			"operationType": "deploy",
			"provenance": map[string]any{
				"controller": "some-other-tool",
				"factTable":  projection.HnbOperation.FactTable,
				"factId":     "hand-written",
				"digest":     "sha256:" + strings.Repeat("0", 64),
			},
		},
	}}
	if err := client.Tracker().Create(gvrOf(projection.HnbOperation), manual, testNamespace); err != nil {
		t.Fatalf("seed manual object: %v", err)
	}

	controller := newController(t, client, &stubReader{operations: []facts.Operation{oneOperation()}})
	if _, err := controller.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	found := false
	for _, obj := range listKind(t, client, projection.HnbOperation) {
		if obj.GetName() == "acme-manual-handoff" {
			found = true
		}
	}
	if !found {
		t.Fatal("an object labelled like a projection but owned by another controller was pruned")
	}
}

// TestTamperedProjectionIsReportedAndRestored covers the case the digest exists
// for: someone edits a projected object and leaves provenance.digest in place, so
// the object claims to describe content it no longer carries.
//
// Comparing the recorded digest with the fact digest would miss this, because both
// of those values are unchanged. The controller re-hashes the object's own spec, so
// the tamper surfaces as drift, and the next apply rewrites the content.
func TestTamperedProjectionIsReportedAndRestored(t *testing.T) {
	client := newFakeCluster(t)
	controller := newController(t, client, &stubReader{operations: []facts.Operation{oneOperation()}})

	if _, err := controller.RunOnce(context.Background()); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	objects := listKind(t, client, projection.HnbOperation)
	if len(objects) != 1 {
		t.Fatalf("expected one HnbOperation after first pass, got %d", len(objects))
	}
	name := objects[0].GetName()

	// Edit a projected field, leave provenance.digest as the controller wrote it.
	tampered := objects[0].DeepCopy()
	spec := tampered.Object["spec"].(map[string]any)
	spec["operationType"] = "destroy-everything"
	if err := client.Tracker().Update(gvrOf(projection.HnbOperation), tampered, testNamespace); err != nil {
		t.Fatalf("tamper: %v", err)
	}

	reports, err := controller.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	drifted := false
	for _, report := range reports {
		for _, entry := range report.Drifted {
			if strings.HasPrefix(entry, name+":") && strings.Contains(entry, "does not match its recorded digest") {
				drifted = true
			}
		}
	}
	if !drifted {
		t.Fatalf("a tampered projection was not reported as drift; reports = %+v", reports)
	}

	restored := listKind(t, client, projection.HnbOperation)
	if len(restored) != 1 {
		t.Fatalf("expected one HnbOperation after restore, got %d", len(restored))
	}
	got, _, _ := unstructured.NestedString(restored[0].Object, "spec", "operationType")
	if got != "deploy" {
		t.Fatalf("operationType after reconcile = %q, want the fact value %q", got, "deploy")
	}
}

// TestReconcileDoesNotCreateFacts stops short of a tautology: the Reader interface
// has no write method, but the pass also must not reach around it. Since the reader
// here is a plain struct the test can inspect, the assertion is that no call was
// made against any resource outside the projection group — a fact write would show
// up as an action, and PostgreSQL is not a dynamic resource, so the practical form
// is the action log already covered above plus this: the pass reports zero errors
// and stops there.
//
// The remaining risk this test cannot remove is a future code path that opens its
// own database handle. That is caught structurally, not at runtime: `facts.Store`
// contains no write statement, and the package has no exported write method to call.
func TestReconcileDoesNotCreateFacts(t *testing.T) {
	client := newFakeCluster(t)
	reader := &stubReader{operations: []facts.Operation{oneOperation()}}
	controller := newController(t, client, reader)

	if _, err := controller.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	for _, action := range client.Actions() {
		if action.GetVerb() == "create" {
			t.Errorf("a plain create reached the cluster for %s; apply is the only write path",
				action.GetResource().Resource)
		}
	}
	if len(reader.operations) != 1 {
		t.Fatalf("the fact slice changed during a read-only pass: %d", len(reader.operations))
	}
}

// TestApplyFailureIsSurfaced keeps the pass honest about failure: a reconcile that
// cannot write must report the error, not silently count the object as created. An
// e2e that swallows write errors would report success while the cluster stayed
// empty.
func TestApplyFailureIsSurfaced(t *testing.T) {
	client := newFakeCluster(t)
	client.PrependReactor("patch", "hnboperations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("admission webhook denied the request")
	})
	controller := newController(t, client, &stubReader{operations: []facts.Operation{oneOperation()}})

	if _, err := controller.RunOnce(context.Background()); err == nil {
		t.Fatal("a denied apply was reported as a successful pass")
	} else if !strings.Contains(err.Error(), "admission webhook denied") {
		t.Fatalf("error lost the server message: %v", err)
	}
}
