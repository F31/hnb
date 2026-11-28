package main

import (
	"fmt"
	"strings"

	"github.com/F31/hnb/pkg/appstore"
)

type applicationPlanStep struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

type applicationPlanCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type applicationPlan struct {
	Action         string                 `json:"action"`
	Status         string                 `json:"status"`
	ReleaseID      string                 `json:"releaseId,omitempty"`
	ApplicationID  string                 `json:"applicationId,omitempty"`
	CurrentRelease string                 `json:"currentRelease,omitempty"`
	Steps          []applicationPlanStep  `json:"steps"`
	Checks         []applicationPlanCheck `json:"checks"`
	Warnings       []string               `json:"warnings"`
}

func buildApplicationPlan(action string, release *appstore.Release, application *appstore.Application, artifacts []appstore.Artifact) (applicationPlan, error) {
	plan := applicationPlan{Action: action, Status: "ready", Steps: []applicationPlanStep{}, Checks: []applicationPlanCheck{}, Warnings: []string{}}
	addCheck := func(id, status, message string) {
		plan.Checks = append(plan.Checks, applicationPlanCheck{ID: id, Status: status, Message: message})
	}
	switch action {
	case "install", "upgrade":
		if release == nil {
			return applicationPlan{}, fmt.Errorf("release is required for %s", action)
		}
		plan.ReleaseID = release.ID
		if release.Status != appstore.RelPublished {
			plan.Status = "blocked"
			addCheck("release-published", "blocked", "Only published releases can be planned.")
		} else {
			addCheck("release-published", "pass", "Release is published.")
		}
		artifactProblem := ""
		for _, artifact := range artifacts {
			if artifact.VerificationStatus != appstore.ArtifactVerified || artifact.LifecycleState != appstore.ArtifactActive {
				artifactProblem = fmt.Sprintf("Artifact %q is not verified and active.", artifact.Name)
				break
			}
			if _, err := appstore.DescribeArtifact(artifact); err != nil {
				artifactProblem = err.Error()
				break
			}
		}
		if artifactProblem != "" {
			plan.Status = "blocked"
			addCheck("artifacts-ready", "blocked", artifactProblem)
		} else if len(artifacts) == 0 {
			addCheck("artifacts-ready", "pass", "No OCI artifacts are attached; the release manifest is the deployment input.")
			plan.Warnings = append(plan.Warnings, "No OCI artifacts are attached to this release.")
		} else {
			addCheck("artifacts-ready", "pass", "All attached OCI artifacts are verified, active, and pullable.")
		}
		if action == "upgrade" {
			if application == nil {
				return applicationPlan{}, fmt.Errorf("application is required for upgrade")
			}
			plan.ApplicationID = application.ID
			plan.CurrentRelease = application.ReleaseID
			if application.Status == appstore.AppUninstalling {
				plan.Status = "blocked"
				addCheck("application-state", "blocked", "Application is already uninstalling.")
			} else {
				addCheck("application-state", "pass", "Application is available for upgrade.")
			}
			if application.ReleaseID == release.ID {
				plan.Status = "in-sync"
				addCheck("release-differs", "pass", "Application already runs the target release.")
				return plan, nil
			}
			plan.Steps = []applicationPlanStep{
				{ID: "record-current", Description: "Record the current release ID, artifact digests, and rendered values."},
				{ID: "preflight", Description: "Validate target release artifacts, schema compatibility, and target capacity."},
				{ID: "apply", Description: "Apply the target release through the management path."},
				{ID: "verify", Description: "Verify workloads become Ready and retain the prior release reference for rollback."},
			}
			return plan, nil
		}
		plan.Steps = []applicationPlanStep{
			{ID: "entitlement", Description: "Check tenant entitlement and release channel policy."},
			{ID: "pull", Description: "Pull verified image/package/Helm OCI artifacts by digest."},
			{ID: "render", Description: "Render the release manifest with tenant configuration."},
			{ID: "apply", Description: "Create the application workloads through the management path."},
			{ID: "verify", Description: "Wait for Ready status and record the deployed release digest."},
		}
		return plan, nil
	case "uninstall":
		if application == nil {
			return applicationPlan{}, fmt.Errorf("application is required for uninstall")
		}
		plan.ApplicationID = application.ID
		plan.ReleaseID = application.ReleaseID
		if application.Status == appstore.AppUninstalling {
			plan.Status = "in-sync"
			addCheck("application-state", "pass", "Application is already uninstalling.")
			return plan, nil
		}
		addCheck("application-state", "pass", "Application exists and is owned by this tenant.")
		plan.Steps = []applicationPlanStep{
			{ID: "dependency-check", Description: "Check application groups, routes, and data dependencies."},
			{ID: "delete-workloads", Description: "Delete application workloads owned by this release."},
			{ID: "volume-policy", Description: "Apply the explicit retain/delete policy for persistent volumes."},
			{ID: "verify", Description: "Verify workloads are gone and retained resources are recorded."},
		}
		plan.Warnings = append(plan.Warnings, "Persistent volume retention must be explicitly acknowledged before execution.")
		return plan, nil
	default:
		return applicationPlan{}, fmt.Errorf("action must be install, upgrade, or uninstall")
	}
}

func normalizeApplicationAction(action string) string {
	return strings.ToLower(strings.TrimSpace(action))
}
