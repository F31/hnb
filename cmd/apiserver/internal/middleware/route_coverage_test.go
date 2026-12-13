package middleware

import (
	"os"
	"regexp"
	"testing"
)

// Every core route must appear in apiserverRoutes: an unmatched route is
// rejected with 403 before the handler runs, so a missing entry is a silent
// outage for that endpoint while the mux happily serves it. This gate reads the
// registration table from the sibling router package so adding a route without
// its authorization metadata fails here instead of in production.
var coreRegistration = regexp.MustCompile(`coreMux\.HandleFunc\("([A-Z]+) ([^"]+)"`)

func TestEveryCoreRouteHasAuthorizationMetadata(t *testing.T) {
	source, err := os.ReadFile("../router/router.go")
	if err != nil {
		t.Fatalf("read router table: %v", err)
	}
	matches := coreRegistration.FindAllStringSubmatch(string(source), -1)
	if len(matches) == 0 {
		t.Fatal("no core routes found; this gate is blind")
	}
	known := make(map[string]struct{}, len(apiserverRoutes))
	for _, route := range apiserverRoutes {
		known[route.Method+" "+route.Pattern] = struct{}{}
	}
	for _, match := range matches {
		key := match[1] + " " + match[2]
		if _, ok := known[key]; !ok {
			t.Errorf("%s is registered but has no authorization metadata; requests fail closed with 403", key)
		}
	}
}

func TestFleetTargetsRouteIsAuthorizedAsClusterList(t *testing.T) {
	for _, route := range apiserverRoutes {
		if route.Method != "GET" || route.Pattern != "/api/v1/fleet/targets" {
			continue
		}
		if route.ResourceKind != "cluster" || string(route.Action) != "list" {
			t.Fatalf("fleet targets metadata = %+v, want cluster list", route)
		}
		return
	}
	t.Fatal("GET /api/v1/fleet/targets is missing from apiserverRoutes")
}
