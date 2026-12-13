package e2e

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot walks up until it finds the workspace file. Tests run from the package
// directory, so the depth is fixed but not worth hardcoding: a future move would
// silently point the scans at the wrong tree.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.work not found above %s", dir)
		}
		dir = parent
	}
}

// skipDirs are trees that cannot host a CRD consumer, or must be excluded so the
// scan does not read its own assertions.
var skipDirs = map[string]bool{
	".git":         true,
	".tools":       true,
	".workbuddy":   true,
	"node_modules": true,
	"vendor":       true,
	"web":          true,
	// The projection module is the one legitimate writer of these objects. Its
	// own guard lives below, scoped to what the writer is allowed to ask for.
	"projection-controller": true,
}

// TestNoComponentConsumesProjectionCRDs is the structural half of HARD-006 6.7.
//
// Applying a projection manifest is inert because nothing reads projections as
// input. That is a property of the repository, so it is checked against the
// repository: if a future controller starts watching platform.hnb.io, or a chart
// starts granting RBAC on it, this test fails and the author has to argue for the
// consumer explicitly instead of adding one quietly.
//
// The scan reads string literals, not raw text: a comment that names the group
// (the offline CRD validator does exactly that) is documentation, while a string is
// something a program can pass to an API call.
func TestNoComponentConsumesProjectionCRDs(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()

	// No Go source outside the projection module names the group. A component that
	// cannot name the group cannot list, watch or deserialize its objects.
	var offenders []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Tests may assert the group is absent; only production code counts.
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		found := false
		ast.Inspect(parsed, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if strings.Contains(lit.Value, projectionGroup) {
				found = true
				return false
			}
			return true
		})
		if found {
			rel, _ := filepath.Rel(root, path)
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk go sources: %v", err)
	}
	for _, rel := range offenders {
		t.Errorf("%s references %q; a CRD consumer would make an applied projection an input channel", rel, projectionGroup)
	}

	// 2. No other subchart grants RBAC on the projection group. RBAC is the only
	//    way a component gets the objects at all, so this is the same claim one
	//    layer down.
	subcharts, err := filepath.Glob(filepath.Join(root, "deploy", "charts", "hnb", "charts", "*", "templates", "*.yaml"))
	if err != nil {
		t.Fatalf("glob subcharts: %v", err)
	}
	for _, path := range subcharts {
		rel, _ := filepath.Rel(root, path)
		if strings.Contains(rel, "projection-controller") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if strings.Contains(string(body), projectionGroup) {
			t.Errorf("%s grants or names %q; only the projection writer may hold those objects", rel, projectionGroup)
		}
	}

	// 3. The parent chart may define the CRDs but must not grant RBAC on them.
	//    Only the crd-*.yaml templates are allowed to carry the group.
	parentTemplates, err := filepath.Glob(filepath.Join(root, "deploy", "charts", "hnb", "templates", "*.yaml"))
	if err != nil {
		t.Fatalf("glob parent templates: %v", err)
	}
	for _, path := range parentTemplates {
		base := filepath.Base(path)
		if strings.HasPrefix(base, "crd-") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", base, err)
		}
		if strings.Contains(string(body), projectionGroup) {
			t.Errorf("templates/%s references %q; only crd-*.yaml may define the projection API", base, projectionGroup)
		}
	}
}

// TestProjectionWriterHoldsNoSubscriptionVerbs pins the one grant the writer does
// have. Two things would turn the writer into a consumer, and both are verbs:
//
//   - `watch` subscribes to projection state, so an edit to a projection would
//     reach the controller as an input event;
//   - a plain `create` gives a direct POST path. Server-side apply already creates
//     on first apply through `patch`, and the code never calls Create, so `create`
//     buys nothing except a second way in.
//
// `update` is absent for the same reason: status is written through the subresource
// with `patch`, so a full-object update would be a wider verb than the code uses.
//
// The assertions skip comment lines: the file documents *why* these verbs are
// missing, and that prose must be free to name them.
func TestProjectionWriterHoldsNoSubscriptionVerbs(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "deploy", "charts", "hnb", "charts", "projection-controller", "templates", "rbac.yaml")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rbac.yaml: %v", err)
	}
	var rules []string
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		rules = append(rules, trimmed)
	}
	live := strings.Join(rules, "\n")
	for _, banned := range []string{`"watch"`, `"create"`, `"update"`} {
		if strings.Contains(live, banned) {
			t.Errorf("rbac.yaml grants %s on the projection group; the writer only calls get/list/patch/delete", banned)
		}
	}
	// Guard against the assertion silently passing on an empty rule set: the Role
	// must still grant the three verbs the code actually uses.
	for _, required := range []string{`"get"`, `"list"`, `"patch"`, `"delete"`} {
		if !strings.Contains(live, required) {
			t.Errorf("rbac.yaml no longer grants %s; the reconcile loop needs it", required)
		}
	}
}

// TestNoWorkloadKindIsGranted keeps the writer out of the execution plane entirely.
// The Role is namespaced and projection-only, so even a compromised controller
// cannot start a Pod, patch a Deployment or read a Secret. This is a separate test
// from the group scan because it fails for a different reason: the group scan
// catches "someone else reads projections", this catches "the writer can act".
func TestNoWorkloadKindIsGranted(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "deploy", "charts", "hnb", "charts", "projection-controller", "templates", "rbac.yaml")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rbac.yaml: %v", err)
	}
	for _, forbidden := range []string{"pods", "deployments", "secrets", "jobs", "statefulsets", "daemonsets", "services"} {
		if containsResource(string(body), forbidden) {
			t.Errorf("rbac.yaml grants %q; the projection writer must not reach the execution plane", forbidden)
		}
	}
}

// containsResource matches a resource inside a YAML list item, so a comment that
// mentions "pods" in prose does not trip the assertion.
func containsResource(body, resource string) bool {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.TrimSuffix(strings.TrimPrefix(trimmed, "- "), `"`) == resource {
			return true
		}
	}
	return false
}

const projectionGroup = "platform.hnb.io"
