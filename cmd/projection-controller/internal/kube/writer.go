// Package kube writes projection objects through the dynamic client.
//
// Server-side apply is used rather than create/update because it makes the
// intent explicit: this controller owns exactly the fields it sets, and
// re-applying the same content is a no-op. Status goes through the status
// subresource so a spec write can never overwrite an observation.
package kube

import (
	"context"
	"encoding/json"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	"github.com/F31/hnb/cmd/projection-controller/internal/projection"
)

// Writer applies and deletes projection objects in one namespace.
type Writer struct {
	client       dynamic.Interface
	namespace    string
	fieldManager string
	managedBy    string
}

// NewWriter builds a writer. `fieldManager` is the server-side-apply field
// owner recorded in managedFields; `managedBy` is the value of the
// app.kubernetes.io/managed-by label used to scope pruning.
func NewWriter(client dynamic.Interface, namespace, fieldManager, managedBy string) *Writer {
	return &Writer{
		client:       client,
		namespace:    namespace,
		fieldManager: fieldManager,
		managedBy:    managedBy,
	}
}

func gvr(res projection.Resource) schema.GroupVersionResource {
	return schema.GroupVersionResource{
		Group:    projection.Group,
		Version:  projection.Version,
		Resource: res.Plural,
	}
}

func (w *Writer) resource(res projection.Resource) dynamic.ResourceInterface {
	return w.client.Resource(gvr(res)).Namespace(w.namespace)
}

// Get returns nil when the object is absent, so the caller can treat "absent"
// as a normal state instead of an error.
func (w *Writer) Get(ctx context.Context, res projection.Resource, name string) (*projection.Object, error) {
	obj, err := w.resource(res).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get %s %s: %w", res.Kind, name, err)
	}
	return fromUnstructured(res, obj), nil
}

// ApplySpec server-side-applies metadata and spec. It does not touch status.
func (w *Writer) ApplySpec(ctx context.Context, obj *projection.Object) error {
	payload := map[string]any{
		"apiVersion": projection.Group + "/" + projection.Version,
		"kind":       obj.Resource.Kind,
		"metadata": map[string]any{
			"name":        obj.Name,
			"namespace":   w.namespace,
			"labels":      stringMap(obj.Labels),
			"annotations": stringMap(obj.Annotations),
		},
		"spec": obj.Spec,
	}
	return w.apply(ctx, obj, payload, "")
}

// ApplyStatus server-side-applies the status subresource.
func (w *Writer) ApplyStatus(ctx context.Context, obj *projection.Object) error {
	payload := map[string]any{
		"apiVersion": projection.Group + "/" + projection.Version,
		"kind":       obj.Resource.Kind,
		"metadata": map[string]any{
			"name":      obj.Name,
			"namespace": w.namespace,
		},
		"status": obj.Status,
	}
	return w.apply(ctx, obj, payload, "status")
}

func (w *Writer) apply(ctx context.Context, obj *projection.Object, payload map[string]any, subresource string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s %s: %w", obj.Resource.Kind, obj.Name, err)
	}
	force := true
	options := metav1.PatchOptions{FieldManager: w.fieldManager, Force: &force}
	var applyErr error
	if subresource == "" {
		_, applyErr = w.resource(obj.Resource).Patch(ctx, obj.Name, types.ApplyPatchType, raw, options)
	} else {
		_, applyErr = w.resource(obj.Resource).Patch(ctx, obj.Name, types.ApplyPatchType, raw, options, subresource)
	}
	if applyErr != nil {
		return fmt.Errorf("apply %s %s: %w", obj.Resource.Kind, obj.Name, applyErr)
	}
	return nil
}

// ListManaged lists only objects this controller labelled, so pruning can never
// reach a projection owned by someone else.
func (w *Writer) ListManaged(ctx context.Context, res projection.Resource) ([]*projection.Object, error) {
	selector := fmt.Sprintf("%s=%s,%s=%s",
		projection.LabelFactTable, res.FactTable,
		projection.LabelManagedBy, w.managedBy)
	list, err := w.resource(res).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", res.Plural, err)
	}
	out := make([]*projection.Object, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, fromUnstructured(res, &list.Items[i]))
	}
	return out, nil
}

// Delete removes one projection object. A missing object is success: deletion is
// convergent, not a one-shot.
func (w *Writer) Delete(ctx context.Context, res projection.Resource, name string) error {
	err := w.resource(res).Delete(ctx, name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete %s %s: %w", res.Kind, name, err)
	}
	return nil
}

func fromUnstructured(res projection.Resource, in *unstructured.Unstructured) *projection.Object {
	obj := &projection.Object{
		Resource:    res,
		Name:        in.GetName(),
		Labels:      in.GetLabels(),
		Annotations: in.GetAnnotations(),
	}
	if spec, ok := in.Object["spec"].(map[string]any); ok {
		obj.Spec = spec
	} else {
		obj.Spec = map[string]any{}
	}
	if status, ok := in.Object["status"].(map[string]any); ok {
		obj.Status = status
	} else {
		obj.Status = map[string]any{}
	}
	return obj
}

func stringMap(in map[string]string) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
