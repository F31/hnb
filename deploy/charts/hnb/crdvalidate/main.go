// Command crdvalidate validates the platform.hnb.io projection CRDs offline.
//
// It runs the same apiextensions checks the API server runs when a CRD object is
// submitted: structural schema rules and CEL compilation for every
// x-kubernetes-validations rule. A CRD that only fails at install time is a
// production defect, and `helm lint` does not catch it, so this runs as its own
// gate.
//
// Usage:
//
//	cd deploy/charts/hnb/crdvalidate && GOWORK=off go run . ../templates
//
// The directory is excluded from the packaged chart (.helmignore) and is not
// part of any module in go.work.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/validation"
	"sigs.k8s.io/yaml"
)

// helmActionLines drops `{{- if ... }}` / `{{- end }}` wrappers so the YAML body
// can be decoded without rendering the chart.
var helmActionLines = regexp.MustCompile(`(?m)^\{\{-?.*\}\}\s*$`)

func main() {
	dir := "../templates"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	paths, err := filepath.Glob(filepath.Join(dir, "crd-*.yaml"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "glob %s: %v\n", dir, err)
		os.Exit(1)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		fmt.Fprintf(os.Stderr, "no crd-*.yaml under %s: the projection CRDs are missing\n", dir)
		os.Exit(1)
	}
	// A `crds/` directory is the classic trap here: `helm template` ignores it
	// without --include-crds, and the hnbctl render path does not pass that flag,
	// so CRDs placed there would ship but never install.
	if _, statErr := os.Stat(filepath.Join(dir, "..", "crds")); statErr == nil {
		fmt.Fprintln(os.Stderr, "chart has a crds/ directory; the hnbctl render path would never apply it")
		os.Exit(1)
	}

	failures := 0
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "read %s: %v\n", path, readErr)
			failures++
			continue
		}
		var crd apiextensionsv1.CustomResourceDefinition
		if decodeErr := yaml.UnmarshalStrict([]byte(helmActionLines.ReplaceAllString(string(raw), "")), &crd); decodeErr != nil {
			fmt.Printf("FAIL %s: decode: %v\n", filepath.Base(path), decodeErr)
			failures++
			continue
		}
		var internal apiextensions.CustomResourceDefinition
		if convErr := apiextensionsv1.Convert_v1_CustomResourceDefinition_To_apiextensions_CustomResourceDefinition(&crd, &internal, nil); convErr != nil {
			fmt.Printf("FAIL %s: convert: %v\n", filepath.Base(path), convErr)
			failures++
			continue
		}
		// The registry, not the submitting client, fills storedVersions before
		// validation runs. Mirror that so status is not reported as invalid.
		internal.Status.StoredVersions = nil
		for _, version := range internal.Spec.Versions {
			if version.Storage {
				internal.Status.StoredVersions = append(internal.Status.StoredVersions, version.Name)
			}
		}
		errs := validation.ValidateCustomResourceDefinition(context.Background(), &internal)
		if len(errs) > 0 {
			fmt.Printf("FAIL %s: %d error(s)\n", filepath.Base(path), len(errs))
			for _, fieldErr := range errs {
				fmt.Printf("   - %s\n", strings.TrimSpace(fieldErr.Error()))
			}
			failures++
			continue
		}
		fmt.Printf("OK   %s (%s/%s scope=%s versions=%d)\n",
			filepath.Base(path), crd.Spec.Names.Plural, crd.Spec.Group, crd.Spec.Scope, len(crd.Spec.Versions))
	}
	if failures > 0 {
		fmt.Printf("\n%d of %d CRD file(s) failed\n", failures, len(paths))
		os.Exit(1)
	}
	fmt.Printf("\nall %d CRD file(s) passed apiextensions validation\n", len(paths))
}
