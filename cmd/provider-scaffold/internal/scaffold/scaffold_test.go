package scaffold

import (
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestGenerateRendersParsableGofmtCleanFiles(t *testing.T) {
	files, err := Generate(Config{ProviderName: "acme", ModulePath: "example.com/acme/provider", Roles: []string{"gateway", "storage"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(Paths()) {
		t.Fatalf("generated %d files, want %d", len(files), len(Paths()))
	}
	for _, path := range Paths() {
		body, ok := files[path]
		if !ok || len(body) == 0 {
			t.Fatalf("missing or empty %s", path)
		}
		if !strings.HasSuffix(path, ".go") {
			continue
		}
		if _, err := parser.ParseFile(token.NewFileSet(), path, body, parser.AllErrors); err != nil {
			t.Fatalf("%s does not parse: %v", path, err)
		}
		formatted, err := format.Source(body)
		if err != nil {
			t.Fatalf("%s is not gofmt-clean: %v", path, err)
		}
		if string(formatted) != string(body) {
			t.Fatalf("%s is not gofmt-normalized", path)
		}
	}
}

func TestGeneratedHarnessIsFailClosed(t *testing.T) {
	files, err := Generate(Config{ProviderName: "acme", ModulePath: "example.com/acme/provider", Roles: []string{"gateway"}})
	if err != nil {
		t.Fatal(err)
	}
	harness := string(files["provider_test.go"])
	for _, needle := range []string{
		"TestGeneratedProviderContract",
		"writeFail",
		"SchemaVersion",
		"FencingGeneration",
		"IdempotencyKey",
		"wantRetryable",
		"Status != \"failed\"",
	} {
		if !strings.Contains(harness, needle) {
			t.Fatalf("harness missing %q", needle)
		}
	}
	// The harness must use the SDK writer, never hand-roll the envelope.
	if strings.Contains(harness, "Retryable:") && !strings.Contains(harness, "writeFail") {
		t.Fatal("harness hand-rolls retryable instead of using the SDK writer")
	}

	handler := string(files["handler.go"])
	if !strings.Contains(handler, "providerruntime.WriteExecuteFailure") {
		t.Fatal("handler does not route failures through the SDK")
	}
	if strings.Contains(handler, "HealthMux(nil)") == false {
		t.Fatal("handler does not wire shared health routes")
	}
}

func TestGeneratedHarnessRunsSharedCompatibilitySuite(t *testing.T) {
	files, err := Generate(Config{ProviderName: "acme", ModulePath: "example.com/acme/provider", Roles: []string{"gateway"}})
	if err != nil {
		t.Fatal(err)
	}
	harness := string(files["provider_test.go"])
	for _, needle := range []string{
		"TestGeneratedProviderSDKCompatibility",
		"providerruntime.RunCompatibilitySuite",
		"providerruntime.CheckSuccessEnvelope",
		"providerruntime.CheckFailureEnvelope",
		"providerruntime.CheckHealthRoutes",
		"report.Passed()",
	} {
		if !strings.Contains(harness, needle) {
			t.Fatalf("generated harness missing shared conformance needle %q", needle)
		}
	}
	if !strings.Contains(harness, "not a live conformance registration") {
		t.Fatal("generated harness does not disclose the in-process boundary")
	}
}

func TestGeneratedMainUsesSDKSupervision(t *testing.T) {
	files, err := Generate(Config{ProviderName: "acme", ModulePath: "example.com/acme/provider", Roles: []string{"network", "gateway", "storage"}})
	if err != nil {
		t.Fatal(err)
	}
	main := string(files["main.go"])
	for _, needle := range []string{"RunRoles", "RoleFunc", "RunHTTPServer", "network", "gateway", "storage", "acme-http"} {
		if !strings.Contains(main, needle) {
			t.Fatalf("main.go missing %q", needle)
		}
	}
	mod := string(files["go.mod"])
	if !strings.Contains(mod, SDKModule) {
		t.Fatalf("go.mod does not require SDK module: %s", mod)
	}
}

func TestGenerateRejectsInvalidConfig(t *testing.T) {
	cases := []Config{
		{ProviderName: "BadName", ModulePath: "example.com/x", Roles: []string{"gateway"}},
		{ProviderName: "acme", ModulePath: "", Roles: []string{"gateway"}},
		{ProviderName: "acme", ModulePath: "notqualified", Roles: []string{"gateway"}},
		{ProviderName: "acme", ModulePath: "example.com/x", Roles: nil},
		{ProviderName: "acme", ModulePath: "example.com/x", Roles: []string{"gateway", "gateway"}},
		{ProviderName: "acme", ModulePath: "example.com/x", Roles: []string{"Bad Role"}},
	}
	for _, cfg := range cases {
		if _, err := Generate(cfg); err == nil {
			t.Fatalf("config %+v was accepted", cfg)
		}
	}
}

func TestGenerateRejectsInjectionInModulePath(t *testing.T) {
	cfg := Config{ProviderName: "acme", ModulePath: "example.com/x\nrequire evil", Roles: []string{"gateway"}}
	if _, err := Generate(cfg); err == nil {
		t.Fatal("newline injection in module path was accepted")
	}
}
