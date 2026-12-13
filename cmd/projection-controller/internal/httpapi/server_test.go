package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/hnb/cmd/projection-controller/internal/gitops"
)

const (
	testChartDigest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	testRelDigest   = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
)

func testUnit() gitops.Unit {
	return gitops.Unit{
		ApplicationID:  "6f1cf2aa-1111-4c1d-9d5e-000000000001",
		TenantID:       "tenant-alpha",
		Name:           "warehouse",
		Namespace:      "tenant-alpha-warehouse",
		ReleaseVersion: "1.4.2",
		ReleaseDigest:  testRelDigest,
		ReleaseStatus:  "published",
		OperationID:    "6f1cf2aa-3333-4c1d-9d5e-000000000003",
		ApprovedBy:     "ops@example.com",
		Artifacts: []gitops.Artifact{{
			Name: "chart", Repository: "hnb/warehouse", RegistryURL: "https://registry.example.com",
			Digest: testChartDigest, ArtifactType: "helm_chart", Verified: true, Active: true, ChartName: "warehouse",
		}},
	}
}

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	ready := true
	return NewHandler(Options{
		ControllerName: "projection-controller",
		Ready:          func() bool { return ready },
		Snapshot: func() Snapshot {
			return Snapshot{
				Controller: "projection-controller",
				Ready:      true,
				Passes:     7,
				Projection: []KindReport{{
					Kind: "RuntimeTarget", FactTable: "runtime_targets",
					Facts: 3, Unchanged: 2, Updated: 1,
					Drift: []DriftEntry{{Name: "tenant-alpha-1", Reason: "spec was changed outside the projection controller"}},
				}},
				GitOps: GitOpsReport{
					Flavor: "argocd", Read: true, Units: 1,
					Counts: map[string]int{gitops.StateInSync: 1},
					Drift:  []gitops.Drift{{ApplicationID: "app-1", Name: "tenant-alpha-warehouse", State: gitops.StateInSync}},
				},
			}
		},
		Handoff: func(_ context.Context, applicationID string, flavor gitops.Flavor) (gitops.Bundle, error) {
			switch applicationID {
			case "app-refused":
				return gitops.Bundle{}, &gitops.Refusal{ApplicationID: applicationID, Reasons: []string{"approval is missing"}}
			case "app-missing":
				return gitops.Bundle{}, ErrNotFound
			case "app-1":
				return gitops.Render(testUnit(), flavor)
			default:
				return gitops.Bundle{}, ErrNotFound
			}
		},
	})
}

func TestDriftReportIsJSONAndComplete(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/drift", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content-type = %q", got)
	}

	var payload Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.SchemaVersion != SchemaVersion {
		t.Fatalf("schemaVersion = %q, want %q", payload.SchemaVersion, SchemaVersion)
	}
	if payload.Passes != 7 {
		t.Fatalf("passes = %d", payload.Passes)
	}
	if len(payload.Projection) != 1 || payload.Projection[0].Drift[0].Reason == "" {
		t.Fatalf("projection drift is not reported: %+v", payload.Projection)
	}
	if !payload.GitOps.Read || payload.GitOps.Counts[gitops.StateInSync] != 1 {
		t.Fatalf("gitops section is not reported: %+v", payload.GitOps)
	}
	if payload.ServedAt.IsZero() {
		t.Fatal("servedAt is missing; a drift report without a timestamp cannot be trusted")
	}
}

func TestHandoffReturnsDigestPinnedYAML(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/handoff/app-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/yaml") {
		t.Fatalf("content-type = %q", got)
	}
	digest := rec.Header().Get("X-Hnb-Bundle-Digest")
	if !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("bundle digest header = %q", digest)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "kind: Application") {
		t.Fatalf("default flavor did not render an Argo CD Application:\n%s", body)
	}
	if !strings.Contains(body, testChartDigest) {
		t.Fatal("rendered bundle does not pin the chart digest")
	}
	if !strings.Contains(body, digest) {
		t.Fatal("rendered record does not carry the digest advertised in the header")
	}
}

func TestHandoffFluxFlavorIsSelectable(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/handoff/app-1?flavor=flux", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "kind: OCIRepository") || !strings.Contains(body, "kind: HelmRelease") {
		t.Fatalf("flux flavor is incomplete:\n%s", body)
	}
}

func TestHandoffRefusalIsUnprocessable(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/handoff/app-refused", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var payload struct {
		Refused bool     `json:"refused"`
		Reasons []string `json:"reasons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !payload.Refused || len(payload.Reasons) == 0 {
		t.Fatalf("refusal is not explained: %s", rec.Body.String())
	}
}

func TestHandoffUnknownApplicationIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/handoff/app-missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestHandoffRejectsUnknownFlavor(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/handoff/app-1?flavor=jenkins", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestReadOnlyEndpointsRejectWrites(t *testing.T) {
	for _, path := range []string{"/api/v1/drift", "/api/v1/handoff/app-1"} {
		rec := httptest.NewRecorder()
		testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s accepted POST with %d", path, rec.Code)
		}
	}
}

func TestReadyzReflectsControllerState(t *testing.T) {
	handler := NewHandler(Options{Ready: func() bool { return false }})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 before the first pass", rec.Code)
	}
}
