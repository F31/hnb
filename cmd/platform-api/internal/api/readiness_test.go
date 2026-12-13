package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestProductionReadinessEndpointIsPublicAndFailClosed(t *testing.T) {
	srv, _ := newTestServer()
	rec := doRequest(t, srv, http.MethodGet, "/v1/production-readiness", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		SchemaVersion        string   `json:"schemaVersion"`
		ProductionAuthorized bool     `json:"productionAuthorized"`
		ReasonCodes          []string `json:"reasonCodes"`
		Gates                []struct {
			ID        string   `json:"id"`
			Certified bool     `json:"certified"`
			Reasons   []string `json:"reasonCodes"`
		} `json:"gates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.SchemaVersion != "hnb.production-readiness/v1" {
		t.Fatalf("schemaVersion = %q", body.SchemaVersion)
	}
	if body.ProductionAuthorized {
		t.Fatal("current gate state must not authorize production")
	}
	if len(body.ReasonCodes) == 0 {
		t.Fatal("unauthorized verdict must carry stable reason codes")
	}
	if len(body.Gates) != 12 {
		t.Fatalf("gates = %d, want 12", len(body.Gates))
	}
	for _, g := range body.Gates {
		if g.Certified {
			t.Fatalf("gate %s must not be certified on the current tree", g.ID)
		}
	}
}

func TestProductionReadinessRouteIsPublicInTable(t *testing.T) {
	route := matchRoute(platformRoutes, http.MethodGet, "/v1/production-readiness")
	if route == nil || !route.Public {
		t.Fatalf("/v1/production-readiness must be a public read-only route: %+v", route)
	}
}
