package router

import (
	"os"
	"regexp"
	"testing"
)

// coreRoutePattern matches the code-registered route table. The table is
// registered on a plain http.ServeMux, which panics on a duplicate pattern, so
// a duplicate here is a boot failure rather than a lint nit. Scanning the source
// keeps the check independent of database and handler construction.
var coreRoutePattern = regexp.MustCompile(`coreMux\.HandleFunc\("([A-Z]+ [^"]+)"`)

func coreRouteRegistrations(t *testing.T) []string {
	t.Helper()
	source, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatalf("read router.go: %v", err)
	}
	matches := coreRoutePattern.FindAllStringSubmatch(string(source), -1)
	if len(matches) == 0 {
		t.Fatal("no core routes found; the registration pattern changed and this gate is now blind")
	}
	patterns := make([]string, 0, len(matches))
	for _, match := range matches {
		patterns = append(patterns, match[1])
	}
	return patterns
}

func TestCoreRouteTableHasNoDuplicatePatterns(t *testing.T) {
	seen := map[string]int{}
	for _, pattern := range coreRouteRegistrations(t) {
		seen[pattern]++
	}
	for pattern, count := range seen {
		if count > 1 {
			t.Errorf("%q is registered %d times; http.ServeMux panics on duplicate patterns", pattern, count)
		}
	}
}

func TestFleetRoutesAreRegisteredOnce(t *testing.T) {
	counts := map[string]int{}
	for _, pattern := range coreRouteRegistrations(t) {
		counts[pattern]++
	}
	for _, pattern := range []string{"GET /api/v1/fleet/summary", "GET /api/v1/fleet/targets"} {
		if counts[pattern] != 1 {
			t.Errorf("%q registered %d times, want exactly 1", pattern, counts[pattern])
		}
	}
}
