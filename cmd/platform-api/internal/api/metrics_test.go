package api

import (
	"net/http"
	"strings"
	"testing"

	conformance "github.com/F31/hnb/cmd/platform-api/internal/conformance"
)

func TestMetricsEndpointIsPublicAndPublishesConformanceState(t *testing.T) {
	srv, _ := newTestServer()
	conformance.Publish(conformance.Report{States: []conformance.ProviderState{
		{ProviderID: "provider-a", State: conformance.StateRenewalDue},
		{ProviderID: "provider-b", State: conformance.StateCurrent},
	}})
	rec := doRequest(t, srv, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"hnb_conformance_state", `provider_id="provider-a"`, `state="renewal_due"`,
		"hnb_conformance_last_sweep_timestamp_seconds",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q", want)
		}
	}
}

func TestMetricsRouteIsPublicInTable(t *testing.T) {
	route := matchRoute(platformRoutes, http.MethodGet, "/metrics")
	if route == nil || !route.Public {
		t.Fatalf("/metrics must be a public route in the authorization table: %+v", route)
	}
}
