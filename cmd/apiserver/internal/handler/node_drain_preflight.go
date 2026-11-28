package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/tunnel"
)

type NodeDrainPreflightHandler struct {
	db    *sql.DB
	proxy func(string, *tunnel.RequestPayload) (*tunnel.ResponsePayload, error)
}

func NewNodeDrainPreflightHandler(db *sql.DB, ts *tunnel.TunnelServer) *NodeDrainPreflightHandler {
	return &NodeDrainPreflightHandler{
		db: db,
		proxy: func(clusterID string, req *tunnel.RequestPayload) (*tunnel.ResponsePayload, error) {
			return ts.ProxyRequest(clusterID, req)
		},
	}
}

type kubePod struct {
	Metadata struct {
		Name            string            `json:"name"`
		Namespace       string            `json:"namespace"`
		Labels          map[string]string `json:"labels"`
		OwnerReferences []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"ownerReferences"`
	} `json:"metadata"`
	Spec struct {
		Volumes []struct {
			Name     string `json:"name"`
			EmptyDir *any   `json:"emptyDir,omitempty"`
			HostPath *any   `json:"hostPath,omitempty"`
		} `json:"volumes"`
	} `json:"spec"`
}

type kubePDB struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Spec struct {
		Selector *struct {
			MatchLabels      map[string]string `json:"matchLabels"`
			MatchExpressions []struct {
				Key      string   `json:"key"`
				Operator string   `json:"operator"`
				Values   []string `json:"values"`
			} `json:"matchExpressions"`
		} `json:"selector"`
	} `json:"spec"`
	Status struct {
		CurrentHealthy     int `json:"currentHealthy"`
		DesiredHealthy     int `json:"desiredHealthy"`
		DisruptionsAllowed int `json:"disruptionsAllowed"`
	} `json:"status"`
}

type drainBlocker struct {
	Namespace string `json:"namespace"`
	Pod       string `json:"pod"`
	Reason    string `json:"reason"`
}

type drainPreflightPlan struct {
	Node      string         `json:"node"`
	Status    string         `json:"status"`
	Pods      int            `json:"pods"`
	Evictable int            `json:"evictable"`
	Blockers  []drainBlocker `json:"blockers"`
	Warnings  []string       `json:"warnings"`
}

func (h *NodeDrainPreflightHandler) DrainPreflight(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	var nodeName string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT name FROM runtime_target_nodes
		WHERE target_id=$1 AND deleted_at IS NULL AND (id::text=$2 OR name=$2)`,
		clusterID, r.PathValue("nodeId")).Scan(&nodeName)
	if errors.Is(err, sql.ErrNoRows) {
		response.NotFound(w, "node not found")
		return
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return
	}
	pods, err := h.listKube(r.Context(), clusterID, "api/v1/pods", "fieldSelector=spec.nodeName="+url.QueryEscape(nodeName), &kubePod{})
	if err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, err.Error())
		return
	}
	podList, ok := pods.([]kubePod)
	if !ok {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "invalid pod response")
		return
	}
	pdbs, err := h.listKube(r.Context(), clusterID, "apis/policy/v1/poddisruptionbudgets", "", &kubePDB{})
	if err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, err.Error())
		return
	}
	pdbList, ok := pdbs.([]kubePDB)
	if !ok {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "invalid PodDisruptionBudget response")
		return
	}
	response.Success(w, buildDrainPreflight(nodeName, podList, pdbList))
}

func (h *NodeDrainPreflightHandler) listKube(ctx context.Context, clusterID, path, rawQuery string, item any) (any, error) {
	resp, err := h.proxy(clusterID, &tunnel.RequestPayload{
		RequestID: "drain-preflight", Method: http.MethodGet, Path: path, RawQuery: rawQuery,
	})
	if err != nil {
		return nil, fmt.Errorf("cluster agent proxy unavailable")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kube API returned HTTP %d", resp.StatusCode)
	}
	switch item.(type) {
	case *kubePod:
		var list struct {
			Items []kubePod `json:"items"`
		}
		if err := json.Unmarshal(resp.Body, &list); err != nil {
			return nil, fmt.Errorf("invalid pod response")
		}
		return list.Items, nil
	case *kubePDB:
		var list struct {
			Items []kubePDB `json:"items"`
		}
		if err := json.Unmarshal(resp.Body, &list); err != nil {
			return nil, fmt.Errorf("invalid PodDisruptionBudget response")
		}
		return list.Items, nil
	default:
		return nil, fmt.Errorf("unsupported kube response type")
	}
}

func buildDrainPreflight(nodeName string, pods []kubePod, pdbs []kubePDB) drainPreflightPlan {
	plan := drainPreflightPlan{Node: nodeName, Status: "ready", Pods: len(pods), Blockers: []drainBlocker{}, Warnings: []string{}}
	for _, pod := range pods {
		daemon := false
		for _, owner := range pod.Metadata.OwnerReferences {
			if owner.Kind == "DaemonSet" {
				daemon = true
			}
		}
		if daemon {
			continue
		}
		if len(pod.Metadata.OwnerReferences) == 0 {
			plan.Blockers = append(plan.Blockers, drainBlocker{Namespace: pod.Metadata.Namespace, Pod: pod.Metadata.Name, Reason: "pod has no controller"})
			continue
		}
		localStorage := false
		for _, volume := range pod.Spec.Volumes {
			if volume.EmptyDir != nil {
				localStorage = true
			}
			if volume.HostPath != nil {
				localStorage = true
			}
		}
		if localStorage {
			plan.Blockers = append(plan.Blockers, drainBlocker{Namespace: pod.Metadata.Namespace, Pod: pod.Metadata.Name, Reason: "pod uses emptyDir or hostPath storage"})
			continue
		}
		for _, pdb := range pdbs {
			if pdb.Metadata.Namespace != pod.Metadata.Namespace || !pdbMatchesPod(pdb, pod) {
				continue
			}
			if pdb.Status.DisruptionsAllowed == 0 {
				plan.Blockers = append(plan.Blockers, drainBlocker{Namespace: pod.Metadata.Namespace, Pod: pod.Metadata.Name, Reason: "PodDisruptionBudget " + pdb.Metadata.Name + " allows no disruption"})
			} else if pdb.Status.DisruptionsAllowed == 1 {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("PDB %s/%s allows only one disruption.", pdb.Metadata.Namespace, pdb.Metadata.Name))
			}
		}
		plan.Evictable++
	}
	if len(plan.Blockers) > 0 {
		plan.Status = "blocked"
	}
	plan.Warnings = append(plan.Warnings, "This is a read-only preflight; run the drain operation only after reviewing blockers.")
	return plan
}

func pdbMatchesPod(pdb kubePDB, pod kubePod) bool {
	selector := pdb.Spec.Selector
	if selector == nil {
		return true
	}
	for key, value := range selector.MatchLabels {
		if pod.Metadata.Labels[key] != value {
			return false
		}
	}
	for _, expression := range selector.MatchExpressions {
		value, exists := pod.Metadata.Labels[expression.Key]
		switch expression.Operator {
		case "In":
			if !exists || !containsString(expression.Values, value) {
				return false
			}
		case "NotIn":
			if exists && containsString(expression.Values, value) {
				return false
			}
		case "Exists":
			if !exists {
				return false
			}
		case "DoesNotExist":
			if exists {
				return false
			}
		}
	}
	return true
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
