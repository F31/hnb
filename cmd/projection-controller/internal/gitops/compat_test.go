package gitops

import (
	"os"
	"path/filepath"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/yaml"
)

// The schemas below are vendored upstream artifacts; see
// testdata/upstream/PROVENANCE.md for their origin, versions and hashes. They let
// the compatibility test run offline against exactly what the delivery controller
// enforces, instead of against a hand-written approximation of it.
const (
	argoApplicationSchema   = "argoproj.io_application.v1alpha1.schema.yaml"
	fluxHelmReleaseSchema   = "helm.toolkit.fluxcd.io_helmrelease.v2.schema.yaml"
	fluxOCIRepositorySchema = "source.toolkit.fluxcd.io_ocirepository.v1.schema.yaml"
)

func loadUpstreamSchema(t *testing.T, name string) validation.SchemaValidator {
	t.Helper()
	path := filepath.Join("testdata", "upstream", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var schema apiextensionsv1.JSONSchemaProps
	if err := yaml.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	internal := &apiextensions.JSONSchemaProps{}
	if err := apiextensionsv1.Convert_v1_JSONSchemaProps_To_apiextensions_JSONSchemaProps(&schema, internal, nil); err != nil {
		t.Fatalf("convert %s: %v", name, err)
	}
	validator, _, err := validation.NewSchemaValidator(internal)
	if err != nil {
		t.Fatalf("build validator for %s: %v", name, err)
	}
	return validator
}

func schemaFor(t *testing.T, obj Object) validation.SchemaValidator {
	t.Helper()
	switch obj.APIVersion + "|" + obj.Kind {
	case "argoproj.io/v1alpha1|Application":
		return loadUpstreamSchema(t, argoApplicationSchema)
	case "helm.toolkit.fluxcd.io/v2|HelmRelease":
		return loadUpstreamSchema(t, fluxHelmReleaseSchema)
	case "source.toolkit.fluxcd.io/v1|OCIRepository":
		return loadUpstreamSchema(t, fluxOCIRepositorySchema)
	default:
		t.Fatalf("no vendored schema for %s %s; if the bundle grew a new kind, vendor its schema and update PROVENANCE.md", obj.APIVersion, obj.Kind)
		return nil
	}
}

// TestBundlesSatisfyUpstreamSchemas is the compatibility test of R0 6.5: every
// object the handoff emits must be accepted by the structural schema of the
// controller it is meant for.
func TestBundlesSatisfyUpstreamSchemas(t *testing.T) {
	for _, flavor := range []Flavor{ArgoCD, Flux} {
		bundle, err := Render(fixtureUnit(), flavor)
		if err != nil {
			t.Fatalf("%s: render: %v", flavor, err)
		}
		if len(bundle.Objects) == 0 {
			t.Fatalf("%s: bundle has no objects", flavor)
		}
		for _, obj := range bundle.Objects {
			validator := schemaFor(t, obj)
			if errs := validation.ValidateCustomResource(field.NewPath("root"), obj.Body, validator); len(errs) > 0 {
				t.Fatalf("%s: %s %s is rejected by its upstream schema: %v", flavor, obj.Kind, obj.Name, errs.ToAggregate())
			}
		}
	}
}

// TestUpstreamSchemaRejectsBrokenBundles keeps the compatibility test honest: a
// validator that accepts everything would pass the test above for the wrong
// reason.
func TestUpstreamSchemaRejectsBrokenBundles(t *testing.T) {
	argoBundle, err := Render(fixtureUnit(), ArgoCD)
	if err != nil {
		t.Fatalf("render argo: %v", err)
	}
	missingDestination := cloneBody(argoBundle.Objects[0].Body)
	delete(missingDestination["spec"].(map[string]any), "destination")
	if errs := validation.ValidateCustomResource(field.NewPath("root"), missingDestination, schemaFor(t, argoBundle.Objects[0])); len(errs) == 0 {
		t.Fatal("an Application without spec.destination was accepted; the vendored schema is not being enforced")
	}

	fluxBundle, err := Render(fixtureUnit(), Flux)
	if err != nil {
		t.Fatalf("render flux: %v", err)
	}
	wrongType := cloneBody(fluxBundle.Objects[0].Body)
	wrongType["spec"].(map[string]any)["interval"] = 300
	if errs := validation.ValidateCustomResource(field.NewPath("root"), wrongType, schemaFor(t, fluxBundle.Objects[0])); len(errs) == 0 {
		t.Fatal("an OCIRepository with a non-string interval was accepted")
	}

	release := cloneBody(fluxBundle.Objects[1].Body)
	delete(release["spec"].(map[string]any), "chartRef")
	if errs := validation.ValidateCustomResource(field.NewPath("root"), release, schemaFor(t, fluxBundle.Objects[1])); len(errs) == 0 {
		t.Log("note: this HelmRelease schema does not require chartRef structurally (the requirement is enforced by the controller at runtime)")
	}
}

func cloneBody(body map[string]any) map[string]any {
	out := make(map[string]any, len(body))
	for k, v := range body {
		if nested, ok := v.(map[string]any); ok {
			out[k] = cloneBody(nested)
			continue
		}
		out[k] = v
	}
	return out
}
