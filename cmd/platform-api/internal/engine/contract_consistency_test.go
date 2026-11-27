package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func repositoryContractPath(t *testing.T, parts ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate contract test")
	}
	return filepath.Join(append([]string{filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))}, parts...)...)
}

func TestCompatibilityContractCoversImplementedActions(t *testing.T) {
	path := repositoryContractPath(t, "contracts", "schema", "runtime-target", "v1", "compatibility-matrix.schema.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Rows struct {
				Items struct {
					Properties struct {
						Actions struct {
							Required   []string                   `json:"required"`
							Properties map[string]json.RawMessage `json:"properties"`
						} `json:"actions"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"rows"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	actions := schema.Properties.Rows.Items.Properties.Actions
	required := map[string]bool{}
	for _, action := range actions.Required {
		required[action] = true
	}
	for _, action := range requiredCompatibilityActions {
		if !required[action] {
			t.Errorf("compatibility schema required actions missing %q", action)
		}
		if _, ok := actions.Properties[action]; !ok {
			t.Errorf("compatibility schema properties missing %q", action)
		}
	}
}

func TestRuntimeIntentSchemaCoversEveryValidKind(t *testing.T) {
	path := repositoryContractPath(t, "contracts", "schema", "platform", "v1", "runtime-intent.schema.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Kind struct {
				Enum []string `json:"enum"`
			} `json:"kind"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, kind := range schema.Properties.Kind.Enum {
		kinds[kind] = true
	}
	for kind := range intentKindValid {
		if !kinds[string(kind)] {
			t.Errorf("runtime-intent schema missing kind %q", kind)
		}
	}
}
