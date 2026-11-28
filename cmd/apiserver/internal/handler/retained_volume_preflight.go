package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

type retainedVolumeResource struct {
	Name             string `json:"name"`
	Namespace        string `json:"namespace,omitempty"`
	UID              string `json:"uid"`
	ResourceVersion  string `json:"resourceVersion"`
	ReclaimPolicy    string `json:"reclaimPolicy,omitempty"`
	Phase            string `json:"phase,omitempty"`
	DeletionObserved bool   `json:"deletionObserved,omitempty"`
}

type retainedVolumePreflightInput struct {
	VolumeID                string                 `json:"volumeId"`
	WorkflowProviderRef     string                 `json:"workflowProviderRef"`
	PersistentVolume        retainedVolumeResource `json:"persistentVolume"`
	PersistentVolumeClaim   retainedVolumeResource `json:"persistentVolumeClaim"`
	PodDependencies         []string               `json:"podDependencies"`
	StatefulSetDependencies []string               `json:"statefulSetDependencies"`
}

type retainedVolumeCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type retainedVolumeStep struct {
	Order       int    `json:"order"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

type retainedVolumePreflight struct {
	Status                string                `json:"status"`
	VolumeID              string                `json:"volumeId"`
	ManualReleaseRequired bool                  `json:"manualReleaseRequired"`
	DataRetained          bool                  `json:"dataRetained"`
	Checks                []retainedVolumeCheck `json:"checks"`
	Steps                 []retainedVolumeStep  `json:"steps"`
}

func (h *ResourceClusterHandler) RetainedVolumePreflight(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, id, "") {
		return
	}
	var input retainedVolumePreflightInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&input); err != nil {
		response.BadRequest(w, "invalid retained-volume evidence")
		return
	}
	response.Success(w, buildRetainedVolumePreflight(input))
}

func buildRetainedVolumePreflight(input retainedVolumePreflightInput) retainedVolumePreflight {
	plan := retainedVolumePreflight{VolumeID: input.VolumeID, ManualReleaseRequired: true, DataRetained: true,
		Status: "ready", Checks: []retainedVolumeCheck{}, Steps: []retainedVolumeStep{}}
	add := func(id string, passed bool, message string) {
		status := "pass"
		if !passed {
			status = "blocked"
			plan.Status = "blocked"
		}
		plan.Checks = append(plan.Checks, retainedVolumeCheck{ID: id, Status: status, Message: message})
	}
	add("identity", boundedRetainedString(input.VolumeID, 128) && boundedRetainedString(input.WorkflowProviderRef, 256), "Volume and workflow provider identities are present.")
	add("pv-retain", input.PersistentVolume.ReclaimPolicy == "Retain", "PersistentVolume uses the Retain reclaim policy.")
	add("pv-released", input.PersistentVolume.Phase == "Released", "PersistentVolume is Released and no longer bound to a PVC.")
	add("pvc-deleted", input.PersistentVolumeClaim.DeletionObserved && boundedRetainedString(input.PersistentVolumeClaim.UID, 128), "The previous PersistentVolumeClaim deletion was observed.")
	add("no-pod-dependencies", len(input.PodDependencies) == 0, "No Pod dependencies remain.")
	add("no-statefulset-dependencies", len(input.StatefulSetDependencies) == 0, "No StatefulSet dependencies remain.")
	if plan.Status == "ready" {
		plan.Steps = []retainedVolumeStep{
			{Order: 1, Action: "verify-identity", Description: "Confirm PersistentVolume UID, resourceVersion, volumeId and workflow provider reference."},
			{Order: 2, Action: "manual-release", Description: "Remove the stale claimRef only through the typed manual-release path."},
			{Order: 3, Action: "verify-available", Description: "Verify the PersistentVolume becomes Available without deleting or reformatting data."},
			{Order: 4, Action: "record-evidence", Description: "Record dataRetained=true and the preflight evidence digest."},
		}
	}
	return plan
}

func boundedRetainedString(value string, limit int) bool {
	value = strings.TrimSpace(value)
	return value != "" && len(value) <= limit && !strings.ContainsAny(value, "\x00\r\n")
}
