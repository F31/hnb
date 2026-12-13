package facts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/lib/pq"
)

// Store reads facts. It holds no cache: a reconcile pass always reads the
// current state, so a deleted or edited fact is picked up on the next pass
// without any invalidation logic.
type Store struct {
	db *sql.DB
}

// NewStore wraps an already-open database handle. The caller owns the handle
// and its lifetime.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// RuntimeTargets returns every runtime target row. The projection is not
// filtered by tenant: isolation is a read-side (RBAC/Portal) concern, and a
// controller that silently skipped rows would report success while leaving
// facts unprojected.
func (s *Store) RuntimeTargets(ctx context.Context) ([]RuntimeTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, tenant_id, name, COALESCE(display_name, ''), COALESCE(description, ''),
		       target_type, connection_type, COALESCE(connection_endpoint, ''),
		       COALESCE(agent_version, ''), status, COALESCE(labels, '{}'::jsonb),
		       observed_at, stale_threshold_seconds, is_active,
		       COALESCE(distribution, ''), COALESCE(edge_type, ''), COALESCE(edge_config, '{}'::jsonb),
		       COALESCE(workspace_id::text, ''), COALESCE(project_id, ''), COALESCE(environment_id, ''),
		       credential_ref,
		       COALESCE(lifecycle_state, ''), COALESCE(health_state, ''),
		       COALESCE(connectivity_state, ''), COALESCE(freshness_state, ''),
		       last_known_state_at, COALESCE(observation_source, ''),
		       observation_generation, observation_revision,
		       COALESCE(projection_version, 0)
		FROM runtime_targets
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query runtime_targets: %w", err)
	}
	defer rows.Close()

	var out []RuntimeTarget
	for rows.Next() {
		var (
			t          RuntimeTarget
			labels     []byte
			edgeConfig []byte
			credRef    []byte
			observedAt sql.NullTime
			lastState  sql.NullTime
			gen        sql.NullInt64
			rev        sql.NullInt64
		)
		if err := rows.Scan(
			&t.ID, &t.TenantID, &t.Name, &t.DisplayName, &t.Description,
			&t.TargetType, &t.ConnectionType, &t.ConnectionEndpoint,
			&t.AgentVersion, &t.Status, &labels,
			&observedAt, &t.StaleThresholdSeconds, &t.IsActive,
			&t.Distribution, &t.EdgeType, &edgeConfig,
			&t.WorkspaceID, &t.ProjectID, &t.EnvironmentID,
			&credRef,
			&t.LifecycleState, &t.HealthState,
			&t.ConnectivityState, &t.FreshnessState,
			&lastState, &t.ObservationSource,
			&gen, &rev,
			&t.ProjectionVersion,
		); err != nil {
			return nil, fmt.Errorf("scan runtime_targets: %w", err)
		}
		t.Labels = decodeStringMap(labels)
		t.EdgeConfig = decodeAnyMap(edgeConfig)
		t.CredentialRef = decodeCredentialRef(credRef)
		t.ObservedAt = timePtr(observedAt)
		t.LastKnownStateAt = timePtr(lastState)
		t.ObservationGeneration = int64Ptr(gen)
		t.ObservationRevision = int64Ptr(rev)
		out = append(out, t)
	}
	return out, rows.Err()
}

// Operations returns every operation with its steps and intent anchor.
func (s *Store) Operations(ctx context.Context) ([]Operation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id::text, o.tenant_id, COALESCE(o.project_id, ''), COALESCE(o.environment_id, ''),
		       COALESCE(o.namespace_id, ''), COALESCE(o.plan_id::text, ''),
		       o.operation_type, o.status, COALESCE(o.status_reason, ''),
		       o.initiated_by, COALESCE(o.approved_by, ''), COALESCE(o.correlation_id, ''),
		       o.idempotency_key, COALESCE(o.plan_digest, ''),
		       o.total_steps, o.completed_steps, o.failed_steps, o.version,
		       COALESCE(o.tags, '{}'::jsonb), COALESCE(o.target_cluster_ids, '{}'),
		       o.created_at, o.started_at, o.completed_at, o.updated_at,
		       COALESCE(o.runtime_intent_id::text, ''),
		       COALESCE(o.policy_key, ''), COALESCE(o.policy_version, 0), COALESCE(o.policy_decision, ''),
		       COALESCE(o.stale_policy_outcome, ''),
		       COALESCE(ri.id::text, ''), COALESCE(ri.semantic_digest, ''),
		       COALESCE(ri.intent_kind, ''), COALESCE(ri.commitment_action, ''),
		       COALESCE(ri.accepted_status, ''), COALESCE(ri.correlation_id::text, '')
		FROM operations o
		LEFT JOIN runtime_intents ri
		       ON ri.id = o.runtime_intent_id AND ri.tenant_id = o.tenant_id
		ORDER BY o.id`)
	if err != nil {
		return nil, fmt.Errorf("query operations: %w", err)
	}
	defer rows.Close()

	var (
		out  []Operation
		tags []byte
	)
	for rows.Next() {
		var (
			o         Operation
			started   sql.NullTime
			completed sql.NullTime
			clusters  pq.StringArray
			riID      string
			riDigest  string
			riKind    string
			riAction  string
			riStatus  string
			riCorr    string
			polKey    string
			polVer    int64
			polDec    string
			polStale  string
		)
		if err := rows.Scan(
			&o.ID, &o.TenantID, &o.ProjectID, &o.EnvironmentID,
			&o.NamespaceID, &o.PlanID,
			&o.OperationType, &o.Status, &o.StatusReason,
			&o.InitiatedBy, &o.ApprovedBy, &o.CorrelationID,
			&o.IdempotencyKey, &o.PlanDigest,
			&o.TotalSteps, &o.CompletedSteps, &o.FailedSteps, &o.Version,
			&tags, &clusters,
			&o.CreatedAt, &started, &completed, &o.UpdatedAt,
			&o.RuntimeIntentID,
			&polKey, &polVer, &polDec, &polStale,
			&riID, &riDigest, &riKind, &riAction, &riStatus, &riCorr,
		); err != nil {
			return nil, fmt.Errorf("scan operations: %w", err)
		}
		if polKey != "" && polVer > 0 && polDec != "" {
			o.Policy = &PolicyRef{Key: polKey, Version: polVer, Decision: polDec, StaleOutcome: polStale}
		}
		o.Tags = decodeStringMap(tags)
		o.TargetClusterIDs = clusters
		o.StartedAt = timePtr(started)
		o.CompletedAt = timePtr(completed)
		if riID != "" {
			o.Intent = &Intent{
				ID:             riID,
				SemanticDigest: riDigest,
				Kind:           riKind,
				Action:         riAction,
				AcceptedStatus: riStatus,
				CorrelationID:  riCorr,
			}
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	steps, err := s.stepsByOperation(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Steps = steps[out[i].ID]
	}
	return out, nil
}

func (s *Store) stepsByOperation(ctx context.Context) (map[string][]Step, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT operation_id::text, id::text, step_name, step_type, COALESCE(provider_id, ''),
		       status, COALESCE(depends_on, '{}'), retry_count, max_retries,
		       COALESCE(error_message, '')
		FROM operation_steps
		ORDER BY operation_id, plan_step_id NULLS LAST, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("query operation_steps: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]Step)
	for rows.Next() {
		var (
			opID string
			st   Step
			deps pq.StringArray
		)
		if err := rows.Scan(&opID, &st.ID, &st.Name, &st.StepType, &st.ProviderID,
			&st.Status, &deps, &st.RetryCount, &st.MaxRetries, &st.ErrorMessage); err != nil {
			return nil, fmt.Errorf("scan operation_steps: %w", err)
		}
		st.DependsOn = deps
		out[opID] = append(out[opID], st)
	}
	return out, rows.Err()
}

// Releases returns every release with its digest-pinned artifacts. The tenant is
// resolved through the publisher because `releases` carries no tenant column.
func (s *Store) Releases(ctx context.Context) ([]Release, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id::text, r.product_id::text, COALESCE(pub.tenant_id, ''),
		       r.version, r.manifest_digest, r.status, r.created_by,
		       r.published_at, COALESCE(r.release_notes, '')
		FROM releases r
		JOIN products p ON p.id = r.product_id
		JOIN publishers pub ON pub.id = p.publisher_id
		ORDER BY r.id`)
	if err != nil {
		return nil, fmt.Errorf("query releases: %w", err)
	}
	defer rows.Close()

	var out []Release
	for rows.Next() {
		var (
			r     Release
			pubAt sql.NullTime
		)
		if err := rows.Scan(&r.ID, &r.ProductID, &r.TenantID, &r.Version,
			&r.ManifestDigest, &r.Status, &r.CreatedBy, &pubAt, &r.ReleaseNotes); err != nil {
			return nil, fmt.Errorf("scan releases: %w", err)
		}
		r.PublishedAt = timePtr(pubAt)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	arts, err := s.artifactsByRelease(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Artifacts = arts[out[i].ID]
	}
	return out, nil
}

func (s *Store) artifactsByRelease(ctx context.Context) (map[string][]ReleaseArtifact, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT release_id::text, digest, purpose, position
		FROM release_artifacts
		ORDER BY release_id, position, digest`)
	if err != nil {
		return nil, fmt.Errorf("query release_artifacts: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]ReleaseArtifact)
	for rows.Next() {
		var (
			releaseID string
			a         ReleaseArtifact
		)
		if err := rows.Scan(&releaseID, &a.Digest, &a.Purpose, &a.Position); err != nil {
			return nil, fmt.Errorf("scan release_artifacts: %w", err)
		}
		out[releaseID] = append(out[releaseID], a)
	}
	return out, rows.Err()
}

// Applications returns every deployment instance with its release, approval
// anchor and pinned artifacts. It is the input of the GitOps handoff contract
// (docs/deployment/gitops-handoff.md), not of any projection kind: `applications`
// is not projected into a CRD, because the deployment instance is owned by the
// tenant, not by the platform read model.
func (s *Store) Applications(ctx context.Context) ([]Application, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id::text, a.tenant_id, a.product_id::text, a.release_id::text,
		       a.name, COALESCE(a.namespace, ''), a.status,
		       COALESCE(a.runtime_intent_id::text, ''), COALESCE(a.operation_id::text, ''),
		       r.version, r.manifest_digest, r.status,
		       COALESCE(o.operation_type, ''), COALESCE(o.status, ''),
		       COALESCE(o.approved_by, ''), COALESCE(o.plan_digest, '')
		FROM applications a
		JOIN releases r ON r.id = a.release_id
		LEFT JOIN operations o ON o.id = a.operation_id
		ORDER BY a.id`)
	if err != nil {
		return nil, fmt.Errorf("query applications: %w", err)
	}
	defer rows.Close()

	var out []Application
	for rows.Next() {
		var a Application
		if err := rows.Scan(&a.ID, &a.TenantID, &a.ProductID, &a.ReleaseID,
			&a.Name, &a.Namespace, &a.Status, &a.RuntimeIntentID, &a.OperationID,
			&a.ReleaseVersion, &a.ReleaseDigest, &a.ReleaseStatus,
			&a.OperationType, &a.OperationStatus, &a.ApprovedBy, &a.PlanDigest); err != nil {
			return nil, fmt.Errorf("scan applications: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	arts, err := s.deployedArtifacts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Artifacts = arts[out[i].ReleaseID]
	}
	return out, nil
}

func (s *Store) deployedArtifacts(ctx context.Context) (map[string][]DeployedArtifact, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ra.release_id::text, ac.name, COALESCE(ac.repository, ''),
		       COALESCE(ac.registry_url, ''), COALESCE(ac.media_type, ''),
		       ra.digest, ra.purpose, ra.position, ac.artifact_type,
		       ac.verification_status, ac.lifecycle_state,
		       COALESCE(ac.metadata->'helm'->>'name', '')
		FROM release_artifacts ra
		JOIN artifacts ac ON ac.id = ra.artifact_id
		ORDER BY ra.release_id, ra.position, ra.digest`)
	if err != nil {
		return nil, fmt.Errorf("query deployed artifacts: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]DeployedArtifact)
	for rows.Next() {
		var (
			releaseID string
			a         DeployedArtifact
		)
		if err := rows.Scan(&releaseID, &a.Name, &a.Repository, &a.RegistryURL,
			&a.MediaType, &a.Digest, &a.Purpose, &a.Position, &a.ArtifactType,
			&a.VerificationStatus, &a.LifecycleState, &a.ChartName); err != nil {
			return nil, fmt.Errorf("scan deployed artifacts: %w", err)
		}
		out[releaseID] = append(out[releaseID], a)
	}
	return out, rows.Err()
}

// BackupPolicies returns every backup policy with the latest task observation.
func (s *Store) BackupPolicies(ctx context.Context) ([]BackupPolicy, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT bp.id::text, bp.cluster_id::text, COALESCE(rt.tenant_id, ''),
		       bp.name, bp.status, COALESCE(bp.backup_method, ''), bp.next_backup_at
		FROM backup_policies bp
		JOIN runtime_targets rt ON rt.id = bp.cluster_id
		ORDER BY bp.id`)
	if err != nil {
		return nil, fmt.Errorf("query backup_policies: %w", err)
	}
	defer rows.Close()

	var out []BackupPolicy
	for rows.Next() {
		var (
			p          BackupPolicy
			nextBackup sql.NullTime
		)
		if err := rows.Scan(&p.ID, &p.ClusterID, &p.TenantID, &p.Name,
			&p.Status, &p.BackupMethod, &nextBackup); err != nil {
			return nil, fmt.Errorf("scan backup_policies: %w", err)
		}
		p.NextBackupAt = timePtr(nextBackup)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	// `backup_tasks` links to a policy by (cluster_id, backup_policy name), not
	// by policy id, so the lookup keys on those two columns.
	tasks, err := s.latestBackupTasks(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].LastKnownTask = tasks[out[i].ClusterID+"\x00"+out[i].Name]
	}
	return out, nil
}

func (s *Store) latestBackupTasks(ctx context.Context) (map[string]*BackupTask, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (cluster_id, backup_policy)
		       cluster_id::text, backup_policy, id::text, status, progress, exec_type,
		       COALESCE(backup_file_name, ''), start_time, end_time
		FROM backup_tasks
		ORDER BY cluster_id, backup_policy, created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("query backup_tasks: %w", err)
	}
	defer rows.Close()

	out := make(map[string]*BackupTask)
	for rows.Next() {
		var (
			clusterID string
			policy    string
			t         BackupTask
			start     sql.NullTime
			end       sql.NullTime
		)
		if err := rows.Scan(&clusterID, &policy, &t.ID, &t.Status, &t.Progress,
			&t.ExecType, &t.BackupFileName, &start, &end); err != nil {
			return nil, fmt.Errorf("scan backup_tasks: %w", err)
		}
		t.StartTime = timePtr(start)
		t.EndTime = timePtr(end)
		task := t
		out[clusterID+"\x00"+policy] = &task
	}
	return out, rows.Err()
}

// VerifiedArtifactDigests reports which of the given digests still exist as
// verified, active rows in `artifacts`. The release projection uses it for
// `status.artifactVerification`: a digest the catalog no longer holds is counted
// as missing instead of being assumed good.
func (s *Store) VerifiedArtifactDigests(ctx context.Context, digests []string) (map[string]bool, error) {
	out := make(map[string]bool, len(digests))
	if len(digests) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT digest
		FROM artifacts
		WHERE digest = ANY($1)
		  AND verification_status = 'verified'
		  AND lifecycle_state = 'active'`, pq.Array(digests))
	if err != nil {
		return nil, fmt.Errorf("query artifacts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var digest string
		if err := rows.Scan(&digest); err != nil {
			return nil, fmt.Errorf("scan artifacts: %w", err)
		}
		out[digest] = true
	}
	return out, rows.Err()
}

// MaintenancePolicies returns every node maintenance policy.
func (s *Store) MaintenancePolicies(ctx context.Context) ([]MaintenancePolicy, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.cluster_id::text, COALESCE(rt.tenant_id, ''),
		       m.max_unavailable, m.drain_timeout_seconds, m.require_pdb_ack
		FROM cluster_node_maintenance_policies m
		JOIN runtime_targets rt ON rt.id = m.cluster_id
		ORDER BY m.cluster_id`)
	if err != nil {
		return nil, fmt.Errorf("query cluster_node_maintenance_policies: %w", err)
	}
	defer rows.Close()

	var out []MaintenancePolicy
	for rows.Next() {
		var m MaintenancePolicy
		if err := rows.Scan(&m.ClusterID, &m.TenantID, &m.MaxUnavailable,
			&m.DrainTimeoutSeconds, &m.RequirePdbAck); err != nil {
			return nil, fmt.Errorf("scan cluster_node_maintenance_policies: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func decodeStringMap(raw []byte) map[string]string {
	anyMap := decodeAnyMap(raw)
	if len(anyMap) == 0 {
		return nil
	}
	out := make(map[string]string, len(anyMap))
	for k, v := range anyMap {
		switch typed := v.(type) {
		case nil:
			// A null label has no string projection; dropping it keeps the object
			// schema (additionalProperties: string) honest.
		case string:
			out[k] = typed
		case bool:
			out[k] = strconv.FormatBool(typed)
		case float64:
			out[k] = strconv.FormatFloat(typed, 'f', -1, 64)
		default:
			out[k] = fmt.Sprint(typed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func decodeAnyMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func decodeCredentialRef(raw []byte) *CredentialRef {
	if len(raw) == 0 {
		return nil
	}
	var shape struct {
		Provider string `json:"provider"`
		Scope    string `json:"scope"`
		Name     string `json:"name"`
		Version  string `json:"version"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return nil
	}
	ref := &CredentialRef{
		Provider: shape.Provider,
		Scope:    shape.Scope,
		Name:     shape.Name,
		Version:  shape.Version,
	}
	if ref.Name == "" && ref.Provider == "" {
		return nil
	}
	return ref
}

func timePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}

func int64Ptr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}
