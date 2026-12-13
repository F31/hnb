// Package httpapi serves the read-only endpoints of the projection controller:
// the drift report (R0 6.5) and the GitOps handoff bundle (R0 6.4).
//
// Both endpoints are GET-only and neither can change state. The drift report is a
// snapshot of the last reconcile pass; the handoff endpoint renders a bundle from
// current facts and refuses anything the contract cannot describe.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/projection-controller/internal/gitops"
)

// SchemaVersion of the drift report payload.
const SchemaVersion = "v1"

// ErrNotFound is returned by the handoff provider for an unknown application.
// It is a sentinel so the handler can answer 404 without inspecting strings.
var ErrNotFound = errors.New("application not found")

// DriftEntry is one object the controller had to correct.
type DriftEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// KindReport is the projection part of the report: counts per kind plus the
// objects that were found drifted.
type KindReport struct {
	Kind      string       `json:"kind"`
	FactTable string       `json:"factTable"`
	Facts     int          `json:"facts"`
	Created   int          `json:"created"`
	Updated   int          `json:"updated"`
	Unchanged int          `json:"unchanged"`
	Pruned    int          `json:"pruned"`
	Drift     []DriftEntry `json:"drift"`
	Skipped   []string     `json:"skipped,omitempty"`
}

// GitOpsReport is the delivery part of the report. `Read=false` means the
// cluster was not consulted, which is a different statement from "no drift".
type GitOpsReport struct {
	Flavor string         `json:"flavor"`
	Read   bool           `json:"read"`
	Reason string         `json:"reason,omitempty"`
	Units  int            `json:"units"`
	Counts map[string]int `json:"countsByState"`
	Drift  []gitops.Drift `json:"drift"`
}

// Snapshot is one consistent view of the controller: the last pass result plus
// what it knows about delivery drift.
type Snapshot struct {
	SchemaVersion      string       `json:"schemaVersion"`
	Controller         string       `json:"controller"`
	Ready              bool         `json:"ready"`
	Passes             int64        `json:"passes"`
	LastPassStartedAt  *time.Time   `json:"lastPassStartedAt,omitempty"`
	LastPassFinishedAt *time.Time   `json:"lastPassFinishedAt,omitempty"`
	LastError          string       `json:"lastError,omitempty"`
	Projection         []KindReport `json:"projection"`
	GitOps             GitOpsReport `json:"gitops"`
	ServedAt           time.Time    `json:"servedAt"`
}

// HandoffFunc renders one unit. It is injected so the HTTP layer never touches
// the database or the cluster itself, and so the endpoint can be tested without
// either.
type HandoffFunc func(ctx context.Context, applicationID string, flavor gitops.Flavor) (gitops.Bundle, error)

// Options wires the handler to the controller state.
type Options struct {
	ControllerName string
	Ready          func() bool
	Snapshot       func() Snapshot
	Handoff        HandoffFunc
}

// NewHandler builds the mux. Method and path patterns are Go 1.22+ patterns so a
// wrong method answers 405 instead of falling through to a 404.
func NewHandler(opts Options) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if opts.Ready != nil && !opts.Ready() {
			http.Error(w, "no successful reconcile pass yet", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /api/v1/drift", func(w http.ResponseWriter, _ *http.Request) {
		if opts.Snapshot == nil {
			http.Error(w, "drift report is not configured", http.StatusServiceUnavailable)
			return
		}
		snapshot := opts.Snapshot()
		snapshot.SchemaVersion = SchemaVersion
		snapshot.ServedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, snapshot)
	})

	mux.HandleFunc("GET /api/v1/handoff/{applicationId}", func(w http.ResponseWriter, r *http.Request) {
		if opts.Handoff == nil {
			http.Error(w, "handoff endpoint is not configured", http.StatusServiceUnavailable)
			return
		}
		flavor, err := gitops.ParseFlavor(r.URL.Query().Get("flavor"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		applicationID := strings.TrimSpace(r.PathValue("applicationId"))
		if applicationID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "applicationId is required"})
			return
		}

		bundle, err := opts.Handoff(r.Context(), applicationID, flavor)
		if err != nil {
			var refusal *gitops.Refusal
			switch {
			case errors.Is(err, ErrNotFound):
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "application not found", "applicationId": applicationID})
			case errors.As(err, &refusal):
				// 422: the request is well-formed, the facts behind it are not
				// handoff material. The reasons are the point of the response.
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"refused":       true,
					"applicationId": refusal.ApplicationID,
					"contract":      gitops.Contract,
					"reasons":       refusal.Reasons,
				})
			default:
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			}
			return
		}

		body, err := bundle.YAML()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("X-Hnb-Bundle-Digest", bundle.Digest)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})

	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
