package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type topologyPreflightCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type topologyPreflightCounts struct {
	ControlPlane  int `json:"controlPlane"`
	Workers       int `json:"workers"`
	WorkloadHosts int `json:"workloadHosts"`
	Fused         int `json:"fused"`
	Zones         int `json:"zones"`
}

type topologyPreflightResult struct {
	Topology   string                   `json:"topology"`
	MinWorkers int                      `json:"minWorkers"`
	Status     string                   `json:"status"`
	Counts     topologyPreflightCounts  `json:"counts"`
	Checks     []topologyPreflightCheck `json:"checks"`
}

type observedTopology struct {
	Counts        topologyPreflightCounts
	OSImages      map[string]bool
	Architectures map[string]bool
}

func (h *ResourceClusterHandler) TopologyPreflight(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	topology, minWorkers, ok := parseTopologyRequest(w, r)
	if !ok {
		return
	}
	observed, err := h.loadObservedTopology(r.Context(), id)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	checks := evaluateTopologyChecks(topology, minWorkers, observed)
	writeJSONRaw(w, topologyPreflightResult{Topology: topology, MinWorkers: minWorkers, Status: topologyStatus(checks), Counts: observed.Counts, Checks: checks})
}

func (h *ResourceClusterHandler) isKubernetesTarget(ctx context.Context, w http.ResponseWriter, id string) bool {
	var targetType string
	if err := h.db.QueryRowContext(ctx, `SELECT target_type FROM runtime_targets WHERE id=$1`, id).Scan(&targetType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.NotFound(w, "cluster not found")
		} else {
			response.InternalError(w, err.Error())
		}
		return false
	}
	if targetType != "kubernetes" {
		response.BadRequest(w, "topology preflight requires a Kubernetes target")
		return false
	}
	return true
}

func parseTopologyRequest(w http.ResponseWriter, r *http.Request) (string, int, bool) {
	topology := strings.TrimSpace(r.URL.Query().Get("topology"))
	if topology == "" {
		topology = "separated"
	}
	if topology != "separated" && topology != "fused3" && topology != "ha3n" {
		response.BadRequest(w, "topology must be separated, fused3 or ha3n")
		return "", 0, false
	}
	minWorkers := atoiDefault(r.URL.Query().Get("minWorkers"), 2)
	if minWorkers < 2 || minWorkers > 64 {
		response.BadRequest(w, "minWorkers must be between 2 and 64")
		return "", 0, false
	}
	return topology, minWorkers, true
}

func (h *ResourceClusterHandler) loadObservedTopology(ctx context.Context, id string) (observedTopology, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT n.role, COALESCE(n.os, ''), COALESCE(n.arch, ''), COALESCE(n.labels, '{}'::jsonb)
		FROM runtime_target_nodes n
		WHERE n.target_id=$1 AND n.deleted_at IS NULL`, id)
	if err != nil {
		return observedTopology{}, err
	}
	defer rows.Close()
	observed := observedTopology{OSImages: map[string]bool{}, Architectures: map[string]bool{}}
	zones := map[string]bool{}
	for rows.Next() {
		var role, osName, arch string
		var rawLabels []byte
		if err := rows.Scan(&role, &osName, &arch, &rawLabels); err != nil {
			return observedTopology{}, err
		}
		labels := map[string]string{}
		if len(rawLabels) > 0 {
			_ = json.Unmarshal(rawLabels, &labels)
		}
		if role == "control_plane" {
			observed.Counts.ControlPlane++
		}
		if role == "worker" {
			observed.Counts.Workers++
		}
		if labels["hnb.io/workload-host"] == "true" {
			observed.Counts.WorkloadHosts++
		}
		if role == "control_plane" && labels["hnb.io/workload-host"] == "true" {
			observed.Counts.Fused++
		}
		if zone := labels["topology.kubernetes.io/zone"]; zone != "" {
			zones[zone] = true
		}
		if osName != "" {
			observed.OSImages[osName] = true
		}
		if arch != "" {
			observed.Architectures[arch] = true
		}
	}
	if err := rows.Err(); err != nil {
		return observedTopology{}, err
	}
	observed.Counts.Zones = len(zones)
	return observed, nil
}

func evaluateTopologyChecks(topology string, minWorkers int, observed observedTopology) []topologyPreflightCheck {
	counts := observed.Counts
	checks := make([]topologyPreflightCheck, 0, 8)
	add := func(id, status, format string, args ...any) {
		checks = append(checks, topologyPreflightCheck{ID: id, Status: status, Message: fmt.Sprintf(format, args...)})
	}
	if counts.ControlPlane >= 3 {
		add("control-plane-count", "pass", "control-plane nodes: %d", counts.ControlPlane)
	} else {
		add("control-plane-count", "blocked", "control-plane nodes: %d (requires >=3)", counts.ControlPlane)
	}
	switch topology {
	case "fused3":
		if counts.Fused >= 3 && counts.Fused == counts.ControlPlane && counts.WorkloadHosts == counts.Fused {
			add("fused-hosts", "pass", "fused workload hosts: %d", counts.Fused)
		} else {
			add("fused-hosts", "blocked", "fused workload hosts: %d (requires >=3 and every control-plane node labeled hnb.io/workload-host=true; workloadHosts=%d)", counts.Fused, counts.WorkloadHosts)
		}
		if counts.Workers > 0 {
			add("mixed-workers", "warning", "dedicated worker nodes also present: %d", counts.Workers)
		}
	case "ha3n":
		additional := counts.Workers
		if fromLabels := counts.WorkloadHosts - counts.ControlPlane; fromLabels > additional {
			additional = fromLabels
		}
		if additional >= minWorkers {
			add("additional-workload-hosts", "pass", "additional workload hosts: %d (minimum %d)", additional, minWorkers)
		} else {
			add("additional-workload-hosts", "blocked", "additional workload hosts: %d < %d", additional, minWorkers)
		}
	default:
		if counts.Workers >= 3 {
			add("worker-count", "pass", "worker nodes: %d", counts.Workers)
		} else {
			add("worker-count", "blocked", "worker nodes: %d (requires >=3)", counts.Workers)
		}
	}
	if counts.Zones >= 3 {
		add("failure-domains", "pass", "failure domains: %d", counts.Zones)
	} else {
		add("failure-domains", "blocked", "failure domains: %d (requires >=3)", counts.Zones)
	}
	if len(observed.OSImages) == 1 {
		for value := range observed.OSImages {
			if strings.HasPrefix(value, "Ubuntu 24.04") {
				add("node-os", "pass", "node OS: %s", value)
			} else {
				add("node-os", "blocked", "node OS: %s (requires Ubuntu 24.04)", value)
			}
		}
	} else {
		values := sortedSet(observed.OSImages)
		add("node-os", "blocked", "node OS images are mixed or unavailable: %s", strings.Join(values, ", "))
	}
	if len(observed.Architectures) == 1 {
		for value := range observed.Architectures {
			if value == "amd64" {
				add("node-arch", "pass", "node architecture: %s", value)
			} else {
				add("node-arch", "blocked", "node architecture: %s (requires amd64)", value)
			}
		}
	} else {
		values := sortedSet(observed.Architectures)
		add("node-arch", "blocked", "node architectures are mixed or unavailable: %s", strings.Join(values, ", "))
	}
	add("control-plane-taint", "unknown", "canonical installation preflight must verify control-plane taints and quorum")
	return checks
}

func topologyStatus(checks []topologyPreflightCheck) string {
	status := "pass"
	for _, check := range checks {
		if check.Status == "blocked" {
			return "blocked"
		}
		if check.Status == "warning" || check.Status == "unknown" {
			status = "warning"
		}
	}
	return status
}

func sortedSet(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
