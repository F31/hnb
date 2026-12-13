// Package facts reads platform facts from PostgreSQL for the projection
// controller.
//
// Every query in this package is read-only. The controller never writes to a
// fact table: PostgreSQL is the system of record and the CustomResources are
// derived from it. Keeping the direction one-way is what makes a projection
// safe to delete — it can always be rebuilt from the facts, and a projection
// can never become the thing that authorizes an action.
package facts

import "time"

// CredentialRef mirrors the `runtime_targets.credential_ref` JSONB shape
// (provider/scope/name/version). Only the reference is projected; the secret
// material stays in the secret store.
type CredentialRef struct {
	Provider string
	Scope    string
	Name     string
	Version  string
}

// RuntimeTarget is one row of `runtime_targets` plus the observation columns
// added by later migrations (051 and friends).
type RuntimeTarget struct {
	ID                    string
	TenantID              string
	Name                  string
	DisplayName           string
	Description           string
	TargetType            string
	ConnectionType        string
	ConnectionEndpoint    string
	AgentVersion          string
	Status                string
	Labels                map[string]string
	ObservedAt            *time.Time
	StaleThresholdSeconds int32
	IsActive              bool

	Distribution          string
	EdgeType              string
	EdgeConfig            map[string]any
	WorkspaceID           string
	ProjectID             string
	EnvironmentID         string
	CredentialRef         *CredentialRef
	LifecycleState        string
	HealthState           string
	ConnectivityState     string
	FreshnessState        string
	LastKnownStateAt      *time.Time
	ObservationSource     string
	ObservationGeneration *int64
	ObservationRevision   *int64
	ProjectionVersion     int64
}

// Intent is the intent-commitment row joined onto an Operation. Migration 053
// adds commitment_action/accepted_status to `runtime_intents`; the table name is
// `runtime_intents` even though the concept is an intent commitment.
type Intent struct {
	ID             string
	SemanticDigest string
	Kind           string
	Action         string
	AcceptedStatus string
	CorrelationID  string
}

// Step is one row of `operation_steps`.
type Step struct {
	ID           string
	Name         string
	StepType     string
	ProviderID   string
	Status       string
	DependsOn    []string
	RetryCount   int32
	MaxRetries   int32
	ErrorMessage string
}

// PolicyRef is the policy decision an Operation was admitted under
// (migration 118). It is nil when the fact row carries no reference, which is
// the honest projection of both pre-migration rows and write paths that ran
// without an IAM policy snapshot.
type PolicyRef struct {
	Key          string
	Version      int64
	Decision     string
	StaleOutcome string
}

// Operation is one row of `operations` plus its steps and intent anchor.
type Operation struct {
	ID               string
	TenantID         string
	ProjectID        string
	EnvironmentID    string
	NamespaceID      string
	PlanID           string
	OperationType    string
	Status           string
	StatusReason     string
	InitiatedBy      string
	ApprovedBy       string
	CorrelationID    string
	IdempotencyKey   string
	PlanDigest       string
	TotalSteps       int32
	CompletedSteps   int32
	FailedSteps      int32
	Version          int64
	Tags             map[string]string
	TargetClusterIDs []string
	CreatedAt        time.Time
	StartedAt        *time.Time
	CompletedAt      *time.Time
	UpdatedAt        time.Time
	RuntimeIntentID  string
	Policy           *PolicyRef
	Intent           *Intent
	Steps            []Step
}

// ReleaseArtifact is one digest-pinned row of `release_artifacts`.
type ReleaseArtifact struct {
	Digest   string
	Purpose  string
	Position int32
}

// Release is one row of `releases` with its publisher tenant resolved through
// `products` -> `publishers`, plus its artifact references.
type Release struct {
	ID             string
	ProductID      string
	TenantID       string
	Version        string
	ManifestDigest string
	Status         string
	CreatedBy      string
	PublishedAt    *time.Time
	ReleaseNotes   string
	Artifacts      []ReleaseArtifact
}

// DeployedArtifact is one `release_artifacts` row joined to the artifact
// descriptor. The GitOps handoff needs repository/type verification, which the
// projection's ReleaseArtifact (digest + purpose only) does not carry.
type DeployedArtifact struct {
	Name               string
	Repository         string
	RegistryURL        string
	MediaType          string
	Digest             string
	Purpose            string
	Position           int32
	ArtifactType       string
	VerificationStatus string
	LifecycleState     string
	// ChartName comes from `artifacts.metadata->'helm'->>'name'`. It is empty
	// for non-Helm artifacts, and the handoff falls back to the repository
	// segment when the publisher did not record it.
	ChartName string
}

// Application is one row of `applications`: a concrete deployment of a release
// into a tenant namespace. `applications.tenant_id` is the tenant that runs the
// release, not the publisher's tenant, and it is deliberately not joined to
// `publishers` for that reason.
//
// Approval is carried by `operation_id` -> `operations.approved_by` plus
// `runtime_intent_id`; a row with neither is a deployment that never went
// through an approved Operation, and the handoff refuses it.
type Application struct {
	ID              string
	TenantID        string
	ProductID       string
	ReleaseID       string
	Name            string
	Namespace       string
	Status          string
	RuntimeIntentID string
	OperationID     string
	ReleaseVersion  string
	ReleaseDigest   string
	ReleaseStatus   string
	OperationType   string
	OperationStatus string
	ApprovedBy      string
	PlanDigest      string
	Artifacts       []DeployedArtifact
}

// BackupTask is the most recent `backup_tasks` row for one policy.
type BackupTask struct {
	ID             string
	Status         string
	Progress       int32
	ExecType       string
	BackupFileName string
	StartTime      *time.Time
	EndTime        *time.Time
}

// BackupPolicy is one row of `backup_policies` with the tenant resolved through
// its owning runtime target. `backup_policies` has no tenant column of its own.
type BackupPolicy struct {
	ID            string
	ClusterID     string
	TenantID      string
	Name          string
	Status        string
	BackupMethod  string
	NextBackupAt  *time.Time
	LastKnownTask *BackupTask
}

// MaintenancePolicy is one row of `cluster_node_maintenance_policies`. The table
// has no tenant column: the tenant comes from the owning runtime target, and the
// cluster id doubles as the primary key.
type MaintenancePolicy struct {
	ClusterID           string
	TenantID            string
	MaxUnavailable      int32
	DrainTimeoutSeconds int32
	RequirePdbAck       bool
}
