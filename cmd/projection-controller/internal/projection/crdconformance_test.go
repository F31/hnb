package projection

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/yaml"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

// crdTemplateDir is the chart template directory that holds the five CRDs. The
// test runs from cmd/projection-controller/internal/projection, four levels
// below the repository root.
func crdTemplateDir() string {
	return filepath.Join("..", "..", "..", "..", "deploy", "charts", "hnb", "templates")
}

// loadCRDTemplate strips Helm guard lines from a CRD template and returns the
// kind it defines plus the same OpenAPI validator the API server would use at
// admission time.
func loadCRDTemplate(t *testing.T, path string) (string, validation.SchemaValidator) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var stripped strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "{{") {
			continue
		}
		stripped.WriteString(line)
		stripped.WriteString("\n")
	}

	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal([]byte(stripped.String()), &crd); err != nil {
		t.Fatalf("decode %s: %v", filepath.Base(path), err)
	}
	var schema *apiextensionsv1.JSONSchemaProps
	for i := range crd.Spec.Versions {
		if crd.Spec.Versions[i].Name == Version {
			schema = crd.Spec.Versions[i].Schema.OpenAPIV3Schema
		}
	}
	if schema == nil {
		t.Fatalf("%s does not serve %s", filepath.Base(path), Version)
	}
	internal := &apiextensions.JSONSchemaProps{}
	if err := apiextensionsv1.Convert_v1_JSONSchemaProps_To_apiextensions_JSONSchemaProps(schema, internal, nil); err != nil {
		t.Fatalf("convert schema of %s: %v", filepath.Base(path), err)
	}
	validator, _, err := validation.NewSchemaValidator(internal)
	if err != nil {
		t.Fatalf("build validator for %s: %v", filepath.Base(path), err)
	}
	return crd.Spec.Names.Kind, validator
}

// sampleFacts covers all five kinds with values that satisfy every CHECK
// constraint, so the objects below are what a real pass would write.
func sampleFacts(t *testing.T) *fakeReader {
	t.Helper()
	observed := *timeAt(t, "2026-12-11T10:00:00Z")
	return &fakeReader{
		targets: []facts.RuntimeTarget{sampleTarget(t)},
		operations: []facts.Operation{{
			ID: uuidA, TenantID: "tenant-acme", OperationType: "deploy", Status: "succeeded",
			InitiatedBy: "user:alice", ApprovedBy: "user:bob", IdempotencyKey: "idem-1",
			TotalSteps: 2, CompletedSteps: 2, CreatedAt: observed, UpdatedAt: observed,
			Policy: &facts.PolicyRef{
				Key: "tenant-guardrails", Version: 4, Decision: "allow", StaleOutcome: "require_approval",
			},
		}},
		releases: []facts.Release{{
			ID: uuidA, ProductID: uuidC, TenantID: "tenant-acme", Version: "1.2.3",
			ManifestDigest: "sha256:" + strings.Repeat("a", 64), Status: "published",
			CreatedBy: "user:alice",
			Artifacts: []facts.ReleaseArtifact{
				{Digest: "sha256:" + strings.Repeat("b", 64), Purpose: "runtime", Position: 0},
			},
		}},
		verified: map[string]bool{"sha256:" + strings.Repeat("b", 64): true},
		policies: []facts.BackupPolicy{{
			ID: uuidA, ClusterID: uuidA, TenantID: "tenant-acme", Name: "nightly",
			Status: "enabled", BackupMethod: "pg_basebackup",
			LastKnownTask: &facts.BackupTask{
				ID: uuidB, Status: "success", Progress: 100, ExecType: "scheduled",
			},
		}},
		maintenance: []facts.MaintenancePolicy{{
			ClusterID: uuidA, TenantID: "tenant-acme",
			MaxUnavailable: 1, DrainTimeoutSeconds: 600, RequirePdbAck: true,
		}},
	}
}

func renderedObjects(t *testing.T) map[string]map[string]any {
	t.Helper()
	writer := newMemoryWriter()
	controller := newTestController(sampleFacts(t), writer)
	if _, err := controller.RunOnce(context.Background()); err != nil {
		t.Fatalf("pass: %v", err)
	}

	out := make(map[string]map[string]any, len(writer.objects))
	for _, key := range writer.order {
		obj := writer.objects[key]
		out[obj.Resource.Kind] = map[string]any{
			"apiVersion": Group + "/" + Version,
			"kind":       obj.Resource.Kind,
			"metadata":   map[string]any{"name": obj.Name, "namespace": "hnb-system"},
			"spec":       obj.Spec,
			"status":     obj.Status,
		}
	}
	return out
}

// TestRenderedObjectsSatisfyCRDSchema is the offline stand-in for apiserver
// admission: it validates exactly the maps the dynamic writer would send against
// the structural schema shipped in the chart.
func TestRenderedObjectsSatisfyCRDSchema(t *testing.T) {
	dir := crdTemplateDir()
	files, err := filepath.Glob(filepath.Join(dir, "crd-*.yaml"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) != 5 {
		t.Fatalf("expected 5 CRD templates in %s, found %d", dir, len(files))
	}
	sort.Strings(files)

	objects := renderedObjects(t)
	if len(objects) != len(Resources()) {
		t.Fatalf("rendered %d kinds, expected %d: %v", len(objects), len(Resources()), keysOf(objects))
	}

	covered := map[string]bool{}
	for _, path := range files {
		kind, validator := loadCRDTemplate(t, path)
		obj, ok := objects[kind]
		if !ok {
			t.Fatalf("%s defines %s, which the controller never renders", filepath.Base(path), kind)
		}
		if errs := validation.ValidateCustomResource(field.NewPath("root"), obj, validator); len(errs) > 0 {
			t.Fatalf("%s rejects %s: %v", filepath.Base(path), kind, errs.ToAggregate())
		}
		covered[kind] = true
	}
	for _, res := range Resources() {
		if !covered[res.Kind] {
			t.Fatalf("%s has no CRD template in %s", res.Kind, dir)
		}
	}
}

// TestSchemaValidationRejectsBadProjections is the negative control: if the
// validator accepted anything, the positive test above would prove nothing.
func TestSchemaValidationRejectsBadProjections(t *testing.T) {
	dir := crdTemplateDir()
	objects := renderedObjects(t)

	_, validator := loadCRDTemplate(t, filepath.Join(dir, "crd-runtime-target.yaml"))

	badEnum := deepCopyObject(t, objects[RuntimeTarget.Kind])
	badEnum["spec"].(map[string]any)["targetType"] = "vmware"
	if errs := validation.ValidateCustomResource(field.NewPath("root"), badEnum, validator); len(errs) == 0 {
		t.Fatal("an out-of-enum targetType was accepted")
	}

	missingRequired := deepCopyObject(t, objects[RuntimeTarget.Kind])
	delete(missingRequired["spec"].(map[string]any), "tenantId")
	if errs := validation.ValidateCustomResource(field.NewPath("root"), missingRequired, validator); len(errs) == 0 {
		t.Fatal("a spec without tenantId was accepted")
	}

	badDigest := deepCopyObject(t, objects[RuntimeTarget.Kind])
	badDigest["spec"].(map[string]any)["provenance"].(map[string]any)["digest"] = "sha256:short"
	if errs := validation.ValidateCustomResource(field.NewPath("root"), badDigest, validator); len(errs) == 0 {
		t.Fatal("a malformed provenance digest was accepted")
	}

	// The Operation policy block is a copied enum; a value outside it must be
	// rejected here, not discovered after the controller writes it.
	_, operationValidator := loadCRDTemplate(t, filepath.Join(dir, "crd-hnb-operation.yaml"))

	badDecision := deepCopyObject(t, objects[HnbOperation.Kind])
	badDecision["spec"].(map[string]any)["policy"].(map[string]any)["decision"] = "maybe"
	if errs := validation.ValidateCustomResource(field.NewPath("root"), badDecision, operationValidator); len(errs) == 0 {
		t.Fatal("an out-of-enum policy.decision was accepted")
	}

	badStale := deepCopyObject(t, objects[HnbOperation.Kind])
	badStale["spec"].(map[string]any)["policy"].(map[string]any)["staleOutcome"] = "pending"
	if errs := validation.ValidateCustomResource(field.NewPath("root"), badStale, operationValidator); len(errs) == 0 {
		t.Fatal("an out-of-enum policy.staleOutcome was accepted")
	}

	zeroVersion := deepCopyObject(t, objects[HnbOperation.Kind])
	zeroVersion["spec"].(map[string]any)["policy"].(map[string]any)["version"] = int64(0)
	if errs := validation.ValidateCustomResource(field.NewPath("root"), zeroVersion, operationValidator); len(errs) == 0 {
		t.Fatal("policy.version 0 was accepted")
	}
}

func deepCopyObject(t *testing.T, in map[string]any) map[string]any {
	t.Helper()
	out := cloneMapJSON(in)
	if out == nil {
		t.Fatal("clone failed")
	}
	return out
}

func keysOf(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
