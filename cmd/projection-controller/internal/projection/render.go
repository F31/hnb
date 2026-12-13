package projection

import (
	"strconv"
	"time"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
)

// Render turns facts into projections. These functions are pure: they take fact
// rows and produce maps, with no database or cluster access, so the field
// mapping can be tested and schema-checked offline.

// RenderRuntimeTargets projects `runtime_targets`.
func RenderRuntimeTargets(items []facts.RuntimeTarget) []Projection {
	out := make([]Projection, 0, len(items))
	for _, t := range items {
		spec := map[string]any{
			"targetId":              t.ID,
			"tenantId":              t.TenantID,
			"targetType":            t.TargetType,
			"connectionType":        t.ConnectionType,
			"staleThresholdSeconds": int64(t.StaleThresholdSeconds),
		}
		put(spec, "name", t.Name)
		put(spec, "displayName", t.DisplayName)
		put(spec, "description", t.Description)
		put(spec, "targetKind", targetKind(t.TargetType))
		put(spec, "distribution", t.Distribution)
		put(spec, "edgeType", t.EdgeType)
		put(spec, "connectionEndpoint", t.ConnectionEndpoint)
		put(spec, "agentVersion", t.AgentVersion)
		put(spec, "projectId", t.ProjectID)
		put(spec, "workspaceId", t.WorkspaceID)
		put(spec, "environmentId", t.EnvironmentID)
		if len(t.EdgeConfig) > 0 {
			spec["edgeConfig"] = t.EdgeConfig
		}
		if len(t.Labels) > 0 {
			spec["labels"] = t.Labels
		}
		if t.CredentialRef != nil {
			ref := map[string]any{}
			put(ref, "provider", t.CredentialRef.Provider)
			put(ref, "scope", t.CredentialRef.Scope)
			put(ref, "name", t.CredentialRef.Name)
			put(ref, "version", t.CredentialRef.Version)
			if len(ref) > 0 {
				spec["credentialRef"] = ref
			}
		}

		observed := map[string]any{"isActive": t.IsActive}
		put(observed, "targetStatus", t.Status)
		put(observed, "lifecycleState", t.LifecycleState)
		put(observed, "healthState", t.HealthState)
		put(observed, "connectivityState", t.ConnectivityState)
		put(observed, "freshnessState", t.FreshnessState)
		put(observed, "observationSource", t.ObservationSource)
		if t.ObservationGeneration != nil {
			observed["observationGeneration"] = *t.ObservationGeneration
		}
		if t.ObservationRevision != nil {
			observed["observationRevision"] = *t.ObservationRevision
		}
		putTime(observed, "observedAt", t.ObservedAt)
		putTime(observed, "lastKnownStateAt", t.LastKnownStateAt)

		out = append(out, Projection{
			Resource: RuntimeTarget,
			Name:     ObjectName(t.TenantID, t.ID),
			FactID:   t.ID,
			TenantID: t.TenantID,
			Spec:     spec,
			Status:   map[string]any{"observed": observed},
		})
	}
	return out
}

// targetKind mirrors migration 051: only `kubernetes` and `edge_runtime` have a
// kind. Inventing one for the other target types would put a value in the
// projection that no migration derives.
func targetKind(targetType string) string {
	switch targetType {
	case "kubernetes":
		return "KubernetesTarget"
	case "edge_runtime":
		return "EdgeRuntimeTarget"
	default:
		return ""
	}
}

// RenderOperations projects `operations` (plus steps and the intent anchor).
func RenderOperations(items []facts.Operation) []Projection {
	out := make([]Projection, 0, len(items))
	for _, o := range items {
		spec := map[string]any{
			"operationId":    o.ID,
			"tenantId":       o.TenantID,
			"operationType":  o.OperationType,
			"idempotencyKey": o.IdempotencyKey,
		}
		put(spec, "projectId", o.ProjectID)
		put(spec, "environmentId", o.EnvironmentID)
		put(spec, "namespaceId", o.NamespaceID)
		put(spec, "planId", o.PlanID)
		put(spec, "planDigest", o.PlanDigest)
		put(spec, "correlationId", o.CorrelationID)
		put(spec, "initiatedBy", o.InitiatedBy)
		// approvedBy is projected even when empty would be invisible: the CRD
		// documents that an empty value means "never approved", so the field is
		// always written rather than omitted.
		spec["approvedBy"] = o.ApprovedBy
		if len(o.TargetClusterIDs) > 0 {
			ids := make([]any, 0, len(o.TargetClusterIDs))
			for _, id := range o.TargetClusterIDs {
				ids = append(ids, id)
			}
			spec["targetClusterIds"] = ids
		}
		if len(o.Tags) > 0 {
			spec["tags"] = o.Tags
		}
		if o.Policy != nil {
			policy := map[string]any{
				"key":      o.Policy.Key,
				"version":  o.Policy.Version,
				"decision": o.Policy.Decision,
			}
			put(policy, "staleOutcome", o.Policy.StaleOutcome)
			spec["policy"] = policy
		}
		if o.Intent != nil {
			ref := map[string]any{}
			put(ref, "intentId", o.Intent.ID)
			put(ref, "semanticDigest", o.Intent.SemanticDigest)
			put(ref, "kind", o.Intent.Kind)
			put(ref, "action", o.Intent.Action)
			put(ref, "acceptedStatus", o.Intent.AcceptedStatus)
			put(ref, "correlationId", o.Intent.CorrelationID)
			if len(ref) > 0 {
				spec["intentRef"] = ref
			}
		}

		status := map[string]any{
			"operationStatus": o.Status,
			"progress": map[string]any{
				"total":     int64(o.TotalSteps),
				"completed": int64(o.CompletedSteps),
				"failed":    int64(o.FailedSteps),
				"summary":   progressSummary(o.CompletedSteps, o.TotalSteps),
			},
		}
		put(status, "statusReason", o.StatusReason)

		timestamps := map[string]any{}
		created := o.CreatedAt.UTC()
		timestamps["createdAt"] = created.Format(time.RFC3339)
		putTime(timestamps, "startedAt", o.StartedAt)
		putTime(timestamps, "completedAt", o.CompletedAt)
		updated := o.UpdatedAt.UTC()
		timestamps["lastStateChangedAt"] = updated.Format(time.RFC3339)
		status["timestamps"] = timestamps

		if len(o.Steps) > 0 {
			steps := make([]any, 0, len(o.Steps))
			for _, s := range o.Steps {
				step := map[string]any{"id": s.ID, "name": s.Name}
				put(step, "stepType", s.StepType)
				put(step, "providerId", s.ProviderID)
				put(step, "status", s.Status)
				if len(s.DependsOn) > 0 {
					deps := make([]any, 0, len(s.DependsOn))
					for _, d := range s.DependsOn {
						deps = append(deps, d)
					}
					step["dependsOn"] = deps
				}
				step["retryCount"] = int64(s.RetryCount)
				step["maxRetries"] = int64(s.MaxRetries)
				put(step, "errorMessage", s.ErrorMessage)
				steps = append(steps, step)
			}
			status["steps"] = steps
		}

		out = append(out, Projection{
			Resource: HnbOperation,
			Name:     ObjectName(o.TenantID, o.ID),
			FactID:   o.ID,
			TenantID: o.TenantID,
			Spec:     spec,
			Status:   status,
		})
	}
	return out
}

func progressSummary(completed, total int32) string {
	return strconv.FormatInt(int64(completed), 10) + "/" + strconv.FormatInt(int64(total), 10)
}

// RenderReleases projects `releases` plus their digest-pinned artifacts.
// `verified` is the set of digests that `artifacts` still holds as verified and
// active; a digest missing from it is counted, never silently assumed good.
func RenderReleases(items []facts.Release, verified map[string]bool) []Projection {
	out := make([]Projection, 0, len(items))
	for _, r := range items {
		spec := map[string]any{
			"releaseId":      r.ID,
			"productId":      r.ProductID,
			"version":        r.Version,
			"manifestDigest": r.ManifestDigest,
			"releaseStatus":  r.Status,
		}
		put(spec, "tenantId", r.TenantID)
		put(spec, "createdBy", r.CreatedBy)
		putTime(spec, "publishedAt", r.PublishedAt)
		put(spec, "releaseNotes", r.ReleaseNotes)
		if len(r.Artifacts) > 0 {
			arts := make([]any, 0, len(r.Artifacts))
			for _, a := range r.Artifacts {
				art := map[string]any{"digest": a.Digest}
				put(art, "purpose", a.Purpose)
				art["position"] = int64(a.Position)
				arts = append(arts, art)
			}
			spec["artifacts"] = arts
		}

		missing := 0
		for _, a := range r.Artifacts {
			if !verified[a.Digest] {
				missing++
			}
		}
		verification := map[string]any{
			"verified":      missing == 0,
			"verifiedCount": int64(len(r.Artifacts) - missing),
			"missingCount":  int64(missing),
		}
		if missing > 0 {
			verification["reason"] = "artifact digest not present as verified/active in artifacts"
		}

		out = append(out, Projection{
			Resource: HnbRelease,
			Name:     ObjectName(r.TenantID, r.ID),
			FactID:   r.ID,
			TenantID: r.TenantID,
			Spec:     spec,
			Status:   map[string]any{"artifactVerification": verification},
		})
	}
	return out
}

// RenderBackupPolicies projects `backup_policies` with the latest task.
func RenderBackupPolicies(items []facts.BackupPolicy) []Projection {
	out := make([]Projection, 0, len(items))
	for _, p := range items {
		spec := map[string]any{
			"policyId":     p.ID,
			"clusterId":    p.ClusterID,
			"tenantId":     p.TenantID,
			"name":         p.Name,
			"policyStatus": p.Status,
		}
		put(spec, "backupMethod", p.BackupMethod)
		putTime(spec, "nextBackupAt", p.NextBackupAt)

		status := map[string]any{}
		if t := p.LastKnownTask; t != nil {
			task := map[string]any{
				"taskId":   t.ID,
				"status":   t.Status,
				"progress": int64(t.Progress),
			}
			put(task, "execType", t.ExecType)
			put(task, "backupFileName", t.BackupFileName)
			putTime(task, "startTime", t.StartTime)
			putTime(task, "endTime", t.EndTime)
			status["lastTask"] = task
		}

		out = append(out, Projection{
			Resource: HnbBackupPolicy,
			Name:     ObjectName(p.TenantID, p.ID),
			FactID:   p.ID,
			TenantID: p.TenantID,
			Spec:     spec,
			Status:   status,
		})
	}
	return out
}

// RenderMaintenancePolicies projects `cluster_node_maintenance_policies`. The
// cluster id is the fact primary key, so it is also the fact id and the name
// suffix.
func RenderMaintenancePolicies(items []facts.MaintenancePolicy) []Projection {
	out := make([]Projection, 0, len(items))
	for _, m := range items {
		spec := map[string]any{
			"clusterId":           m.ClusterID,
			"tenantId":            m.TenantID,
			"maxUnavailable":      int64(m.MaxUnavailable),
			"drainTimeoutSeconds": int64(m.DrainTimeoutSeconds),
			"requirePdbAck":       m.RequirePdbAck,
		}
		out = append(out, Projection{
			Resource: HnbMaintenancePolicy,
			Name:     ObjectName(m.TenantID, m.ClusterID),
			FactID:   m.ClusterID,
			TenantID: m.TenantID,
			Spec:     spec,
			Status:   map[string]any{},
		})
	}
	return out
}

func put(dst map[string]any, key, value string) {
	if value == "" {
		return
	}
	dst[key] = value
}

func putTime(dst map[string]any, key string, t *time.Time) {
	if t == nil {
		return
	}
	dst[key] = t.UTC().Format(time.RFC3339)
}
