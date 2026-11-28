package handler

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

var kubernetesVersionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$`)

type nodeUpgradeInput struct {
	NodeID         string
	Name           string
	Role           string
	Status         string
	Zone           string
	KubeletVersion string
	WorkloadHost   bool
}

type nodeUpgradeStep struct {
	Order          int    `json:"order"`
	NodeID         string `json:"nodeId"`
	Name           string `json:"name"`
	Role           string `json:"role"`
	Zone           string `json:"zone,omitempty"`
	CurrentVersion string `json:"currentVersion"`
	TargetVersion  string `json:"targetVersion"`
	Action         string `json:"action"`
}

type nodeUpgradeCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type nodeUpgradePlan struct {
	TargetVersion  string             `json:"targetVersion"`
	Status         string             `json:"status"`
	MaxUnavailable int                `json:"maxUnavailable"`
	Steps          []nodeUpgradeStep  `json:"steps"`
	Checks         []nodeUpgradeCheck `json:"checks"`
	Warnings       []string           `json:"warnings"`
}

func (h *ResourceClusterHandler) GetNodeUpgradePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	if !h.isKubernetesTarget(r.Context(), w, id) {
		return
	}
	targetVersion := strings.TrimSpace(r.URL.Query().Get("targetVersion"))
	if !kubernetesVersionPattern.MatchString(targetVersion) {
		response.BadRequest(w, "targetVersion must be a Kubernetes version")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT n.id::text, n.name, n.role, n.node_status,
		       COALESCE(n.labels->>'topology.kubernetes.io/zone', ''), n.kubelet_version,
		       COALESCE(n.labels->>'hnb.io/workload-host', 'false') = 'true'
		FROM runtime_target_nodes n
		WHERE n.target_id=$1 AND n.deleted_at IS NULL
		ORDER BY n.name`, id)
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	defer rows.Close()
	nodes := make([]nodeUpgradeInput, 0)
	for rows.Next() {
		var node nodeUpgradeInput
		if err := rows.Scan(&node.NodeID, &node.Name, &node.Role, &node.Status, &node.Zone, &node.KubeletVersion, &node.WorkloadHost); err != nil {
			response.InternalError(w, err.Error())
			return
		}
		nodes = append(nodes, node)
	}
	plan := buildNodeUpgradePlan(nodes, targetVersion)
	response.Success(w, plan)
}

func buildNodeUpgradePlan(nodes []nodeUpgradeInput, targetVersion string) nodeUpgradePlan {
	plan := nodeUpgradePlan{TargetVersion: targetVersion, Status: "ready", MaxUnavailable: 1,
		Steps: []nodeUpgradeStep{}, Checks: []nodeUpgradeCheck{}, Warnings: []string{}}
	if len(nodes) == 0 {
		plan.Status = "blocked"
		plan.Checks = append(plan.Checks, nodeUpgradeCheck{ID: "nodes-present", Status: "blocked", Message: "No nodes are available for a rolling upgrade."})
		return plan
	}
	ready := true
	needsUpgrade := false
	for _, node := range nodes {
		if node.Status != "Ready" {
			ready = false
		}
		if node.KubeletVersion != targetVersion {
			needsUpgrade = true
		}
	}
	plan.Checks = append(plan.Checks, nodeUpgradeCheck{ID: "nodes-ready", Status: "pass", Message: "All target nodes are Ready."})
	if !ready {
		plan.Status = "blocked"
		plan.Checks[0] = nodeUpgradeCheck{ID: "nodes-ready", Status: "blocked", Message: "Every node must be Ready before a rolling upgrade."}
	}
	plan.Checks = append(plan.Checks,
		nodeUpgradeCheck{ID: "single-node-at-a-time", Status: "pass", Message: "maxUnavailable=1 keeps the cluster serving during the plan."},
		nodeUpgradeCheck{ID: "control-plane-serial", Status: "pass", Message: "Control-plane nodes are upgraded one at a time."},
	)
	if !needsUpgrade {
		plan.Status = "in-sync"
		return plan
	}
	ordered := append([]nodeUpgradeInput(nil), nodes...)
	rank := func(node nodeUpgradeInput) int {
		if node.Role != "control_plane" {
			return 0
		}
		if node.WorkloadHost {
			return 1
		}
		return 2
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if rank(ordered[i]) != rank(ordered[j]) {
			return rank(ordered[i]) < rank(ordered[j])
		}
		if ordered[i].Zone != ordered[j].Zone {
			return ordered[i].Zone < ordered[j].Zone
		}
		return ordered[i].Name < ordered[j].Name
	})
	order := 1
	for _, node := range ordered {
		if node.KubeletVersion == targetVersion {
			continue
		}
		role := node.Role
		if role == "control_plane" {
			role = "control-plane"
		}
		plan.Steps = append(plan.Steps, nodeUpgradeStep{
			Order: order, NodeID: node.NodeID, Name: node.Name, Role: role, Zone: node.Zone,
			CurrentVersion: node.KubeletVersion, TargetVersion: targetVersion,
			Action: "cordon, drain, upgrade kubeadm/kubelet, uncordon",
		})
		order++
		if node.Role == "control_plane" && node.WorkloadHost {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is a fused control-plane workload host; drain evicts tenant workloads before its upgrade.", node.Name))
		}
	}
	plan.Warnings = append(plan.Warnings, "Verify PodDisruptionBudgets and workload quorum before executing the plan; this endpoint is read-only.")
	return plan
}
