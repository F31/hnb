// Package scaffold renders a minimal provider skeleton that already speaks the
// shared Provider runtime contract (v2). It never executes a provider: it only
// renders source files and refuses to return any rendered Go file that does not
// parse or is not gofmt-clean. A generated contract test harness is included so
// a new provider can prove it satisfies the SDK auth/envelope/fencing/error
// contract before it is wired into the platform.
package scaffold

import (
	"bytes"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

// SDKModule is the Go module a generated provider imports for the shared
// runtime contract, execution envelope, health/metrics and role supervision.
const SDKModule = "github.com/F31/hnb/pkg/providerruntime"

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	moduleRe = regexp.MustCompile(`^[A-Za-z0-9._~/-]+$`)
)

// Config describes the provider to render.
type Config struct {
	ProviderName string
	ModulePath   string
	Roles        []string
}

// Validate is fail-closed: a config that would render ambiguous or unsafe
// source is rejected before any file is produced.
func (c Config) Validate() error {
	if !nameRe.MatchString(c.ProviderName) {
		return fmt.Errorf("provider name %q must match %s", c.ProviderName, nameRe)
	}
	if strings.TrimSpace(c.ModulePath) == "" || !moduleRe.MatchString(c.ModulePath) {
		return fmt.Errorf("module path %q is not a valid Go module path", c.ModulePath)
	}
	if !strings.Contains(c.ModulePath, "/") && !strings.Contains(c.ModulePath, ".") {
		return fmt.Errorf("module path %q must be qualified (contain '/' or '.')", c.ModulePath)
	}
	if len(c.Roles) == 0 || len(c.Roles) > 8 {
		return fmt.Errorf("expected 1..8 provider roles, got %d", len(c.Roles))
	}
	seen := map[string]bool{}
	for _, role := range c.Roles {
		if !nameRe.MatchString(role) {
			return fmt.Errorf("role %q must match %s", role, nameRe)
		}
		if seen[role] {
			return fmt.Errorf("duplicate role %q", role)
		}
		seen[role] = true
	}
	return nil
}

type renderConfig struct {
	Config
	Port int
}

// Generate renders the provider skeleton. The returned map is keyed by
// repository-relative path. Every .go value is already gofmt-clean and parses
// as a Go source file; a parse failure aborts the whole generation.
func Generate(cfg Config) (map[string][]byte, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	rc := renderConfig{Config: cfg, Port: 8080}
	files := map[string]struct {
		tmpl string
		goSrc bool
	}{
		"go.mod":           {tmpl: goModTmpl},
		"main.go":          {tmpl: mainTmpl, goSrc: true},
		"handler.go":       {tmpl: handlerTmpl, goSrc: true},
		"provider_test.go": {tmpl: harnessTmpl, goSrc: true},
		"README.md":        {tmpl: readmeTmpl},
	}
	out := make(map[string][]byte, len(files))
	for path, spec := range files {
		t, err := template.New(path).Parse(spec.tmpl)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", path, err)
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, rc); err != nil {
			return nil, fmt.Errorf("render %s: %w", path, err)
		}
		content := buf.Bytes()
		if spec.goSrc {
			formatted, err := format.Source(content)
			if err != nil {
				return nil, fmt.Errorf("rendered %s is not valid Go: %w", path, err)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), path, formatted, parser.AllErrors); err != nil {
				return nil, fmt.Errorf("rendered %s does not parse: %w", path, err)
			}
			content = formatted
		}
		out[path] = content
	}
	return out, nil
}

// Paths returns the sorted file paths in a generated skeleton. It is useful
// for the CLI to print a deterministic manifest and for gates to assert the
// generated surface without duplicating the template key set.
func Paths() []string {
	all := []string{"go.mod", "main.go", "handler.go", "provider_test.go", "README.md"}
	sort.Strings(all)
	return all
}

const goModTmpl = `module {{.ModulePath}}

go 1.24.0

require github.com/F31/hnb/pkg/providerruntime v0.0.0
`

const mainTmpl = `package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/F31/hnb/pkg/providerruntime"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	roles := []providerruntime.Role{
{{range .Roles}}		providerruntime.RoleFunc{RoleName: "{{$.ProviderName}}-{{.}}", RunFunc: func(ctx context.Context) error {
			// TODO: implement the {{.}} role. The placeholder stays alive until
			// shutdown so supervision can be exercised before logic lands.
			<-ctx.Done()
			return nil
		}},
{{end}}		providerruntime.RoleFunc{RoleName: "{{.ProviderName}}-http", RunFunc: runHTTP},
	}

	if err := providerruntime.RunRoles(ctx, roles...); err != nil {
		log.Fatalf("provider role failed: %v", err)
	}
}

func runHTTP(ctx context.Context) error {
	return providerruntime.RunHTTPServer(ctx, "{{.ProviderName}}", ":{{.Port}}", newHandler())
}
`

const handlerTmpl = `package main

import (
	"net/http"

	"github.com/F31/hnb/pkg/providerruntime"
)

// newHandler wires the shared health/readiness/metrics routes. An execute
// route is added here by the provider author; error encoding MUST go through
// providerruntime.WriteExecuteFailure so errorCode/retryable stay in contract.
func newHandler() http.Handler {
	mux := providerruntime.HealthMux(nil)
	return mux
}

func writeOK(w http.ResponseWriter, base providerruntime.ExecuteResponse, outputs map[string]string) {
	base.SchemaVersion = providerruntime.ContractVersion
	base.Status = "succeeded"
	base.Outputs = outputs
	providerruntime.WriteJSON(w, http.StatusOK, base)
}

func writeFail(w http.ResponseWriter, base providerruntime.ExecuteResponse, status int, message, code string) {
	providerruntime.WriteExecuteFailure(w, status, base, message, code)
}
`

const harnessTmpl = `package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/F31/hnb/pkg/providerruntime"
)

// TestGeneratedProviderContract is the generated conformance harness. It runs
// with plain go test and checks that this provider uses the shared envelope,
// echoes the fencing/idempotency anchors, and encodes failures fail-closed.
func TestGeneratedProviderContract(t *testing.T) {
	base := providerruntime.ExecuteResponse{
		ExecutionAttemptID: "attempt-1",
		IdempotencyKey:     "idem-1",
		FencingGeneration:  "7",
		ProviderVersion:    "test",
	}

	ok := httptest.NewRecorder()
	writeOK(ok, base, map[string]string{"result": "ok"})
	if ok.Code != http.StatusOK {
		t.Fatalf("success status = %d", ok.Code)
	}
	var success providerruntime.ExecuteResponse
	if err := json.Unmarshal(ok.Body.Bytes(), &success); err != nil {
		t.Fatalf("decode success envelope: %v", err)
	}
	if success.SchemaVersion != providerruntime.ContractVersion || success.Status != "succeeded" {
		t.Fatalf("success envelope not in contract: %+v", success)
	}
	if success.IdempotencyKey != base.IdempotencyKey || success.FencingGeneration != base.FencingGeneration ||
		success.ExecutionAttemptID != base.ExecutionAttemptID {
		t.Fatalf("success envelope lost execution anchors: %+v", success)
	}

	badRequest := httptest.NewRecorder()
	writeFail(badRequest, base, http.StatusBadRequest, "invalid", "INVALID_INPUT")
	assertFailureEnvelope(t, badRequest, http.StatusBadRequest, false)

	serverError := httptest.NewRecorder()
	writeFail(serverError, base, http.StatusBadGateway, "upstream", "PROVIDER_ERROR")
	assertFailureEnvelope(t, serverError, http.StatusBadGateway, true)

	health := httptest.NewRecorder()
	newHandler().ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", health.Code)
	}
}

func assertFailureEnvelope(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantRetryable bool) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("failure status = %d, want %d", rec.Code, wantStatus)
	}
	var env providerruntime.ExecuteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode failure envelope: %v", err)
	}
	if env.Status != "failed" || env.SchemaVersion != providerruntime.ContractVersion {
		t.Fatalf("failure envelope not fail-closed: %+v", env)
	}
	if env.ErrorCode == "" || env.Retryable == nil || *env.Retryable != wantRetryable {
		t.Fatalf("failure envelope error/retryable invalid: %+v", env)
	}
}

// TestGeneratedProviderSDKCompatibility runs this provider through the shared
// v2 compatibility suite that every SDK-built provider is measured against.
// It is an in-process contract check, not a live conformance registration.
func TestGeneratedProviderSDKCompatibility(t *testing.T) {
	a := providerruntime.Anchors{
		ExecutionAttemptID: "attempt-1",
		IdempotencyKey:     "idem-1",
		FencingGeneration:  "7",
		ProviderVersion:    "test",
	}
	base := providerruntime.ExecuteResponse{
		ExecutionAttemptID: a.ExecutionAttemptID,
		IdempotencyKey:     a.IdempotencyKey,
		FencingGeneration:  a.FencingGeneration,
		ProviderVersion:    a.ProviderVersion,
	}

	ok := httptest.NewRecorder()
	writeOK(ok, base, map[string]string{"result": "ok"})
	clientErr := httptest.NewRecorder()
	writeFail(clientErr, base, http.StatusBadRequest, "invalid", "INVALID_INPUT")
	serverErr := httptest.NewRecorder()
	writeFail(serverErr, base, http.StatusBadGateway, "upstream", "PROVIDER_ERROR")

	report := providerruntime.RunCompatibilitySuite("{{.ProviderName}}",
		providerruntime.CheckSuccessEnvelope(ok.Body.Bytes(), a),
		providerruntime.CheckFailureEnvelope(clientErr.Body.Bytes(), http.StatusBadRequest, a),
		providerruntime.CheckFailureEnvelope(serverErr.Body.Bytes(), http.StatusBadGateway, a),
		providerruntime.CheckHealthRoutes(newHandler()),
	)
	if !report.Passed() {
		t.Fatalf("SDK compatibility suite failed: %v", report.FailedCases())
	}
}
`

const readmeTmpl = `# {{.ProviderName}} provider

Generated by hnb provider-scaffold against the shared Provider runtime
contract ({{"{{"}} see providerruntime.ContractVersion {{"}}"}}).

## Layout

- main.go — supervision of the {{len .Roles}} configured role(s) plus the HTTP role
- handler.go — shared health/readiness/metrics routes and envelope writers
- provider_test.go — conformance harness (runs with ` + "`go test ./...`" + `)

## Next steps

1. Implement each role body in main.go (placeholders block until shutdown).
2. Add an execute route in handler.go. Encode every failure through
   providerruntime.WriteExecuteFailure; never hand-roll errorCode/retryable.
3. Authenticate execution endpoints with
   providerruntime.LoadServiceAuthenticatorFromEnv and the exact provider audience.
4. Run ` + "`go test ./...`" + ` — the generated harness must stay green.

The scaffold does not grant production conformance. A real conformance run and
the HARD-005 evidence are still required.
`
