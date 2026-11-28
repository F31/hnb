package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type nodeChangeRequest struct {
	Action      string   `json:"action"`
	NodeID      string   `json:"nodeId"`
	Nodes       []string `json:"nodes,omitempty"`
	Replacement string   `json:"replacement,omitempty"`
}

type nodeChangeStep struct {
	Order       int    `json:"order"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

type nodeChangeCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type nodeChangePlan struct {
	Action   string            `json:"action"`
	Status   string            `json:"status"`
	Steps    []nodeChangeStep  `json:"steps"`
	Checks   []nodeChangeCheck `json:"checks"`
	Warnings []string          `json:"warnings"`
}

func (h *ResourceClusterHandler) GetNodeChangePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	var input nodeChangeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&input); err != nil {
		response.BadRequest(w, "invalid node change request")
		return
	}
	nodes, err := h.listNodeUpgradeInputs(r.Context(), id)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	plan, err := buildNodeChangePlan(input, nodes)
	if err != nil {
		response.BadRequest(w, err.Error())
		return
	}
	response.Success(w, plan)
}

func (h *ResourceClusterHandler) listNodeUpgradeInputs(ctx context.Context, clusterID string) ([]nodeUpgradeInput, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT n.id::text, n.name, n.role, n.node_status,
		       COALESCE(n.labels->>'topology.kubernetes.io/zone', ''), n.kubelet_version,
		       COALESCE(n.labels->>'hnb.io/workload-host', 'false') = 'true'
		FROM runtime_target_nodes n
		WHERE n.target_id=$1 AND n.deleted_at IS NULL
		ORDER BY n.name`, clusterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nodes := make([]nodeUpgradeInput, 0)
	for rows.Next() {
		var node nodeUpgradeInput
		if err := rows.Scan(&node.NodeID, &node.Name, &node.Role, &node.Status, &node.Zone, &node.KubeletVersion, &node.WorkloadHost); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, rows.Err()
}

func buildNodeChangePlan(input nodeChangeRequest, existing []nodeUpgradeInput) (nodeChangePlan, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	plan := nodeChangePlan{Action: action, Status: "ready", Steps: []nodeChangeStep{}, Checks: []nodeChangeCheck{}, Warnings: []string{}}
	names := map[string]nodeUpgradeInput{}
	for _, node := range existing {
		names[node.Name] = node
	}
	var node *nodeUpgradeInput
	for i := range existing {
		if existing[i].NodeID == input.NodeID || existing[i].Name == input.NodeID {
			node = &existing[i]
			break
		}
	}
	switch action {
	case "add":
		if len(input.Nodes) == 0 {
			return nodeChangePlan{}, fmt.Errorf("add requires at least one node name")
		}
		seen := map[string]bool{}
		for _, raw := range input.Nodes {
			name := strings.TrimSpace(raw)
			if name == "" || !prometheusNodeName.MatchString(name) || strings.Contains(name, "..") {
				return nodeChangePlan{}, fmt.Errorf("invalid node name %q", raw)
			}
			if _, exists := names[name]; exists || seen[name] {
				return nodeChangePlan{}, fmt.Errorf("node %q already exists or is duplicated", name)
			}
			seen[name] = true
		}
		plan.Steps = []nodeChangeStep{
			{Order: 1, Action: "register-ssh", Description: "Register the SSH SecretReference without exposing private key material."},
			{Order: 2, Action: "join", Description: "Join the requested workers with labels, zone, workload-host and taints."},
			{Order: 3, Action: "verify", Description: "Wait for Node Ready and verify the target cluster inventory."},
		}
		plan.Checks = append(plan.Checks, nodeChangeCheck{ID: "names-available", Status: "pass", Message: "All requested node names are new and valid."})
		return plan, nil
	case "remove", "replace":
		if node == nil {
			return nodeChangePlan{}, fmt.Errorf("node not found")
		}
		if node.Role == "control_plane" {
			controlPlanes := 0
			for _, candidate := range existing {
				if candidate.Role == "control_plane" {
					controlPlanes++
				}
			}
			if controlPlanes <= 1 {
				plan.Status = "blocked"
				plan.Checks = append(plan.Checks, nodeChangeCheck{ID: "control-plane-quorum", Status: "blocked", Message: "The last control-plane node cannot be removed."})
			}
		}
		if action == "replace" {
			replacement := strings.TrimSpace(input.Replacement)
			if replacement == "" || !prometheusNodeName.MatchString(replacement) || strings.Contains(replacement, "..") {
				return nodeChangePlan{}, fmt.Errorf("replace requires a valid replacement node name")
			}
			if _, exists := names[replacement]; exists {
				return nodeChangePlan{}, fmt.Errorf("replacement node %q already exists", replacement)
			}
			plan.Steps = []nodeChangeStep{
				{Order: 1, Action: "add-replacement", Description: fmt.Sprintf("Join replacement %s with the same role, zone and workload policy.", replacement)},
				{Order: 2, Action: "drain-old", Description: fmt.Sprintf("Cordon and drain %s; PDB rejection blocks the plan.", node.Name)},
				{Order: 3, Action: "remove-old", Description: fmt.Sprintf("Remove %s after a completed drain and UID match.", node.Name)},
				{Order: 4, Action: "verify", Description: "Verify capacity, zone placement, and workload readiness."},
			}
		} else {
			plan.Steps = []nodeChangeStep{
				{Order: 1, Action: "cordon", Description: fmt.Sprintf("Cordon %s.", node.Name)},
				{Order: 2, Action: "drain", Description: fmt.Sprintf("Drain %s; PDB and local-storage rejection blocks the plan.", node.Name)},
				{Order: 3, Action: "remove", Description: fmt.Sprintf("Remove %s after a completed drain and UID match.", node.Name)},
				{Order: 4, Action: "verify", Description: "Verify remaining nodes are Ready and workloads have rescheduled."},
			}
		}
		if node.Status != "Ready" {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is %s; confirm that eviction is safe before removal.", node.Name, node.Status))
		}
		plan.Warnings = append(plan.Warnings, "This is a dry-run. Execute the existing ManageNode intent only after reviewing PDBs and data dependencies.")
		return plan, nil
	default:
		return nodeChangePlan{}, fmt.Errorf("action must be add, remove, or replace")
	}
}
