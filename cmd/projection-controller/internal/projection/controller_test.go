package projection

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

type fakeReader struct {
	targets     []facts.RuntimeTarget
	operations  []facts.Operation
	releases    []facts.Release
	verified    map[string]bool
	policies    []facts.BackupPolicy
	maintenance []facts.MaintenancePolicy
}

func (f *fakeReader) RuntimeTargets(context.Context) ([]facts.RuntimeTarget, error) {
	return f.targets, nil
}

func (f *fakeReader) Operations(context.Context) ([]facts.Operation, error) {
	return f.operations, nil
}

func (f *fakeReader) Releases(context.Context) ([]facts.Release, error) {
	return f.releases, nil
}

func (f *fakeReader) VerifiedArtifactDigests(context.Context, []string) (map[string]bool, error) {
	return f.verified, nil
}

func (f *fakeReader) BackupPolicies(context.Context) ([]facts.BackupPolicy, error) {
	return f.policies, nil
}

func (f *fakeReader) MaintenancePolicies(context.Context) ([]facts.MaintenancePolicy, error) {
	return f.maintenance, nil
}

// memoryWriter stores objects the way the API server does: through a JSON round
// trip, so integers come back as float64. That keeps the tests honest about the
// controller's tolerance for decoded API values.
type memoryWriter struct {
	objects      map[string]*Object
	order        []string
	specWrites   int
	statusWrites int
	deletes      int
}

func newMemoryWriter() *memoryWriter {
	return &memoryWriter{objects: map[string]*Object{}}
}

func memoryKey(res Resource, name string) string { return res.Kind + "/" + name }

func cloneMapJSON(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

func cloneObject(in *Object) *Object {
	return &Object{
		Resource:    in.Resource,
		Name:        in.Name,
		Labels:      in.Labels,
		Annotations: in.Annotations,
		Spec:        cloneMapJSON(in.Spec),
		Status:      cloneMapJSON(in.Status),
	}
}

func (m *memoryWriter) Get(_ context.Context, res Resource, name string) (*Object, error) {
	obj, ok := m.objects[memoryKey(res, name)]
	if !ok {
		return nil, nil
	}
	return cloneObject(obj), nil
}

func (m *memoryWriter) ApplySpec(_ context.Context, obj *Object) error {
	key := memoryKey(obj.Resource, obj.Name)
	stored, ok := m.objects[key]
	if !ok {
		stored = &Object{Resource: obj.Resource, Name: obj.Name}
		m.objects[key] = stored
		m.order = append(m.order, key)
	}
	stored.Labels = obj.Labels
	stored.Annotations = obj.Annotations
	stored.Spec = cloneMapJSON(obj.Spec)
	m.specWrites++
	return nil
}

func (m *memoryWriter) ApplyStatus(_ context.Context, obj *Object) error {
	key := memoryKey(obj.Resource, obj.Name)
	stored, ok := m.objects[key]
	if !ok {
		stored = &Object{Resource: obj.Resource, Name: obj.Name}
		m.objects[key] = stored
		m.order = append(m.order, key)
	}
	stored.Status = cloneMapJSON(obj.Status)
	m.statusWrites++
	return nil
}

// ListManaged deliberately returns every stored object of the kind, not only the
// ones carrying this controller's label. The real writer filters by label, so
// over-returning here exercises the provenance guard inside the controller.
func (m *memoryWriter) ListManaged(_ context.Context, res Resource) ([]*Object, error) {
	var out []*Object
	for _, key := range m.order {
		obj, ok := m.objects[key]
		if !ok || obj.Resource != res {
			continue
		}
		out = append(out, cloneObject(obj))
	}
	return out, nil
}

func (m *memoryWriter) Delete(_ context.Context, res Resource, name string) error {
	key := memoryKey(res, name)
	if _, ok := m.objects[key]; !ok {
		return nil
	}
	delete(m.objects, key)
	for i, k := range m.order {
		if k == key {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	m.deletes++
	return nil
}

func newTestController(reader Reader, writer Writer) *Controller {
	fixed := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	return &Controller{
		Reader:         reader,
		Writer:         writer,
		ControllerName: "projection-controller",
		Now:            func() time.Time { return fixed },
		Logf:           func(string, ...any) {},
	}
}

func reportFor(t *testing.T, reports []ResourceReport, res Resource) ResourceReport {
	t.Helper()
	for _, r := range reports {
		if r.Resource == res {
			return r
		}
	}
	t.Fatalf("no report for %s in %v", res.Kind, reports)
	return ResourceReport{}
}

func TestRunOnceCreatesThenIsIdempotent(t *testing.T) {
	reader := &fakeReader{targets: []facts.RuntimeTarget{sampleTarget(t)}}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)
	ctx := context.Background()

	reports, err := controller.RunOnce(ctx)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if got := reportFor(t, reports, RuntimeTarget).Created; got != 1 {
		t.Fatalf("created = %d, want 1", got)
	}
	firstSpec, firstStatus := writer.specWrites, writer.statusWrites

	reports, err = controller.RunOnce(ctx)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if got := reportFor(t, reports, RuntimeTarget).Unchanged; got != 1 {
		t.Fatalf("unchanged = %d, want 1", got)
	}
	if writer.specWrites != firstSpec || writer.statusWrites != firstStatus {
		t.Fatalf("idle pass wrote again: spec %d->%d status %d->%d",
			firstSpec, writer.specWrites, firstStatus, writer.statusWrites)
	}
}

func TestDeletedProjectionIsRebuilt(t *testing.T) {
	reader := &fakeReader{targets: []facts.RuntimeTarget{sampleTarget(t)}}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)
	ctx := context.Background()

	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	key := memoryKey(RuntimeTarget, ObjectName("tenant-acme", uuidA))
	delete(writer.objects, key) // simulate `kubectl delete runtimetarget`

	reports, err := controller.RunOnce(ctx)
	if err != nil {
		t.Fatalf("rebuild pass: %v", err)
	}
	if got := reportFor(t, reports, RuntimeTarget).Created; got != 1 {
		t.Fatalf("rebuild created = %d, want 1", got)
	}
	rebuilt, ok := writer.objects[key]
	if !ok {
		t.Fatal("projection was not rebuilt")
	}
	digest, err := Digest(sampleSpec(t))
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	provenance := rebuilt.Spec["provenance"].(map[string]any)
	if provenance["digest"] != digest {
		t.Fatalf("rebuilt digest = %v, want %s", provenance["digest"], digest)
	}
	if _, ok := writer.objects[memoryKey(HnbOperation, "")]; ok {
		t.Fatal("rebuild must not touch any other kind")
	}
}

// sampleSpec re-derives the spec the controller writes for sampleTarget, so a
// rebuilt object can be compared to the fact without hardcoding the digest.
func sampleSpec(t *testing.T) map[string]any {
	t.Helper()
	return RenderRuntimeTargets([]facts.RuntimeTarget{sampleTarget(t)})[0].Spec
}

func TestPruneWhenFactDisappears(t *testing.T) {
	reader := &fakeReader{targets: []facts.RuntimeTarget{sampleTarget(t)}}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)
	ctx := context.Background()

	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("first pass: %v", err)
	}

	reader.targets = nil
	reports, err := controller.RunOnce(ctx)
	if err != nil {
		t.Fatalf("prune pass: %v", err)
	}
	if got := reportFor(t, reports, RuntimeTarget).Pruned; got != 1 {
		t.Fatalf("pruned = %d, want 1", got)
	}
	if len(writer.objects) != 0 {
		t.Fatalf("objects remain after pruning: %v", writer.order)
	}
}

func TestPruneSkipsObjectOwnedByAnotherController(t *testing.T) {
	writer := newMemoryWriter()
	name := ObjectName("tenant-acme", uuidA)
	writer.objects[memoryKey(HnbBackupPolicy, name)] = &Object{
		Resource: HnbBackupPolicy,
		Name:     name,
		Spec: map[string]any{
			"policyId": uuidA,
			"provenance": map[string]any{
				"controller": "someone-else",
				"factTable":  "backup_policies",
			},
		},
	}
	writer.order = append(writer.order, memoryKey(HnbBackupPolicy, name))

	controller := newTestController(&fakeReader{}, writer)
	reports, err := controller.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("pass: %v", err)
	}
	if got := reportFor(t, reports, HnbBackupPolicy).Pruned; got != 0 {
		t.Fatalf("pruned = %d, want 0 for a foreign-owned object", got)
	}
	if len(writer.objects) != 1 {
		t.Fatal("foreign-owned projection was deleted")
	}
}

func TestTamperedSpecIsRestoredAndReported(t *testing.T) {
	reader := &fakeReader{targets: []facts.RuntimeTarget{sampleTarget(t)}}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)
	ctx := context.Background()

	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	key := memoryKey(RuntimeTarget, ObjectName("tenant-acme", uuidA))
	writer.objects[key].Spec["displayName"] = "tampered"

	reports, err := controller.RunOnce(ctx)
	if err != nil {
		t.Fatalf("drift pass: %v", err)
	}
	report := reportFor(t, reports, RuntimeTarget)
	if len(report.Drifted) != 1 {
		t.Fatalf("drift was not reported: %v", report)
	}
	if got := writer.objects[key].Spec["displayName"]; got != "Prod East" {
		t.Fatalf("spec was not restored, displayName = %v", got)
	}
	drift, ok := writer.objects[key].Status["drift"].(map[string]any)
	if !ok || drift["detected"] != true {
		t.Fatalf("status.drift not set: %v", writer.objects[key].Status)
	}

	// Once restored, the drift condition is gone; the status must say so rather
	// than keeping a stale "detected: true" forever.
	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("recovery pass: %v", err)
	}
	if _, ok := writer.objects[key].Status["drift"]; ok {
		t.Fatalf("drift survived recovery: %v", writer.objects[key].Status["drift"])
	}
}

func TestFactThatCannotSatisfySchemaIsSkipped(t *testing.T) {
	reader := &fakeReader{
		policies: []facts.BackupPolicy{{
			ID: uuidA, ClusterID: "cluster-1", TenantID: "", Name: "nightly", Status: "enabled",
		}},
	}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)

	reports, err := controller.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("pass: %v", err)
	}
	report := reportFor(t, reports, HnbBackupPolicy)
	if len(report.Skipped) != 1 {
		t.Fatalf("expected the fact to be skipped, got %+v", report)
	}
	if report.Created != 0 {
		t.Fatalf("created = %d, want 0", report.Created)
	}
	if len(writer.objects) != 0 {
		t.Fatalf("an unrenderable fact still produced objects: %v", writer.order)
	}
}

func TestProjectionVersionAdvancesOnlyWhenSpecChanges(t *testing.T) {
	reader := &fakeReader{targets: []facts.RuntimeTarget{sampleTarget(t)}}
	writer := newMemoryWriter()
	controller := newTestController(reader, writer)
	ctx := context.Background()

	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	key := memoryKey(RuntimeTarget, ObjectName("tenant-acme", uuidA))
	versionOf := func() float64 {
		projection := writer.objects[key].Status["projection"].(map[string]any)
		return projection["version"].(float64)
	}
	if got := versionOf(); got != 1 {
		t.Fatalf("initial version = %v, want 1", got)
	}

	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("idle pass: %v", err)
	}
	if got := versionOf(); got != 1 {
		t.Fatalf("idle pass bumped version to %v", got)
	}

	changed := sampleTarget(t)
	changed.DisplayName = "Prod East (renamed)"
	reader.targets = []facts.RuntimeTarget{changed}
	if _, err := controller.RunOnce(ctx); err != nil {
		t.Fatalf("change pass: %v", err)
	}
	if got := versionOf(); got != 2 {
		t.Fatalf("version after a real change = %v, want 2", got)
	}
}
