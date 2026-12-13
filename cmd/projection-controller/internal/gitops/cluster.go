package gitops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// ErrFlavorAbsent means the cluster does not serve the delivery controller's
// API at all. It is not an error condition for the platform: a cluster that
// delivers with Flux has no `argoproj.io` group, and reporting "no drift" would
// be a lie while reporting a failure would be noise.
var ErrFlavorAbsent = errors.New("delivery controller API is not served by this cluster")

// ApplicationState is the read-only view of one delivery-controller object that
// drift assessment needs. Nothing else is read: the platform does not interpret
// sync results, it only records whether the object still points at the approved
// digest.
type ApplicationState struct {
	Name           string
	Namespace      string
	TargetRevision string
	BundleDigest   string
	SyncStatus     string
	Health         string
}

// ClusterReader reads delivery-controller state. It is a read interface with a
// single method on purpose: the platform must not be able to write, sync or
// retry anything through this path (PROV-012, R0 6.7).
type ClusterReader interface {
	Applications(ctx context.Context, namespace string) (map[string]ApplicationState, error)
}

// ArgoReader reads Argo CD `Application` objects.
type ArgoReader struct {
	Client dynamic.Interface
	// GVR is overridable so the test can point at a fake scheme.
	GVR schema.GroupVersionResource
}

// NewArgoReader builds a reader for `argoproj.io/v1alpha1 applications`.
func NewArgoReader(client dynamic.Interface) *ArgoReader {
	return &ArgoReader{
		Client: client,
		GVR:    schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"},
	}
}

// Applications lists every Application in one namespace. One list per pass is
// enough: drift assessment needs the whole set, not point lookups.
func (r *ArgoReader) Applications(ctx context.Context, namespace string) (map[string]ApplicationState, error) {
	if r == nil || r.Client == nil {
		return nil, ErrFlavorAbsent
	}
	list, err := r.Client.Resource(r.GVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if isResourceAbsent(err) {
			return nil, fmt.Errorf("%w: %v", ErrFlavorAbsent, err)
		}
		return nil, fmt.Errorf("list %s in %s: %w", r.GVR.Resource, namespace, err)
	}

	out := make(map[string]ApplicationState, len(list.Items))
	for i := range list.Items {
		item := list.Items[i]
		state := ApplicationState{Name: item.GetName(), Namespace: item.GetNamespace()}
		state.TargetRevision, _, _ = unstructured.NestedString(item.Object, "spec", "source", "targetRevision")
		state.SyncStatus, _, _ = unstructured.NestedString(item.Object, "status", "sync", "status")
		state.Health, _, _ = unstructured.NestedString(item.Object, "status", "health", "status")
		if annotations := item.GetAnnotations(); annotations != nil {
			state.BundleDigest = annotations[AnnBundleDigest]
		}
		out[state.Name] = state
	}
	return out, nil
}

// isResourceAbsent recognises the two ways a missing CRD surfaces: a typed
// no-match error from a REST mapper, and the API server's 404 for an unknown
// resource ("the server could not find the requested resource"). A 404 on a
// namespace looks the same, and treating it as "nothing is served here" is the
// right answer for drift: there is nothing to compare against.
func isResourceAbsent(err error) bool {
	if err == nil {
		return false
	}
	if apierrors.IsNotFound(err) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "could not find the requested resource") ||
		strings.Contains(msg, "no matches for kind")
}
