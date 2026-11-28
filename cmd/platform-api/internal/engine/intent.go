package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/F31/hnb/pkg/core"
	"github.com/google/uuid"
)

// IntentKind enum values matching the runtime-intent.schema.json.
type IntentKind string

const (
	IntentInstallRelease      IntentKind = "InstallRelease"
	IntentUninstallRelease    IntentKind = "UninstallRelease"
	IntentUpgradeRelease      IntentKind = "UpgradeRelease"
	IntentRollbackRelease     IntentKind = "RollbackRelease"
	IntentChangeConfiguration IntentKind = "ChangeConfiguration"

	// Cluster-management kinds (RT-001 / RT-006): typed runtime mutations for
	// KubernetesTarget / EdgeRuntimeTarget lifecycle. These do not reference a
	// Release; planning uses kind-specific steps instead.
	IntentCreateKubernetesTarget       IntentKind = "CreateKubernetesTarget"
	IntentImportRuntimeTarget          IntentKind = "ImportRuntimeTarget"
	IntentUpgradeRuntimeTarget         IntentKind = "UpgradeRuntimeTarget"
	IntentDeleteRuntimeTarget          IntentKind = "DeleteRuntimeTarget"
	IntentAddNodesRuntimeTarget        IntentKind = "AddNodesRuntimeTarget"
	IntentManageNode                   IntentKind = "ManageNode"
	IntentApplyNetworkPolicy           IntentKind = "ApplyNetworkPolicy"
	IntentApplyClusterwidePolicy       IntentKind = "ApplyClusterwidePolicy"
	IntentDeleteClusterwidePolicy      IntentKind = "DeleteClusterwidePolicy"
	IntentDeleteNetworkPolicy          IntentKind = "DeleteNetworkPolicy"
	IntentRollbackNetworkPolicy        IntentKind = "RollbackNetworkPolicy"
	IntentExpandPersistentVolumeClaim  IntentKind = "ExpandPersistentVolumeClaim"
	IntentCreateVolumeSnapshot         IntentKind = "CreateVolumeSnapshot"
	IntentRestoreVolumeSnapshot        IntentKind = "RestoreVolumeSnapshot"
	IntentClonePersistentVolumeClaim   IntentKind = "ClonePersistentVolumeClaim"
	IntentDeleteVolumeSnapshot         IntentKind = "DeleteVolumeSnapshot"
	IntentDeletePersistentVolumeClaim  IntentKind = "DeletePersistentVolumeClaim"
	IntentApplyStorageClass            IntentKind = "ApplyStorageClass"
	IntentCreatePersistentVolumeClaim  IntentKind = "CreatePersistentVolumeClaim"
	IntentCreatePersistentVolume       IntentKind = "CreatePersistentVolume"
	IntentDeletePersistentVolume       IntentKind = "DeletePersistentVolume"
	IntentDeleteStorageClass           IntentKind = "DeleteStorageClass"
	IntentApplyGateway                 IntentKind = "ApplyGateway"
	IntentDeleteGateway                IntentKind = "DeleteGateway"
	IntentRollbackGateway              IntentKind = "RollbackGateway"
	IntentApplyHTTPRoute               IntentKind = "ApplyHTTPRoute"
	IntentDeleteHTTPRoute              IntentKind = "DeleteHTTPRoute"
	IntentRollbackHTTPRoute            IntentKind = "RollbackHTTPRoute"
	IntentImportStorageClassBinding    IntentKind = "ImportStorageClassBinding"
	IntentReconcileStorageClassBinding IntentKind = "ReconcileStorageClassBinding"
	IntentInstallStorageDriver         IntentKind = "InstallStorageDriver"
	IntentUpgradeStorageDriver         IntentKind = "UpgradeStorageDriver"
	IntentUninstallStorageDriver       IntentKind = "UninstallStorageDriver"
	IntentReleaseRetainedVolume        IntentKind = "ReleaseRetainedVolume"
	IntentSanitizeRetainedVolume       IntentKind = "SanitizeRetainedVolume"
)

var intentKindValid = map[IntentKind]bool{
	IntentInstallRelease:               true,
	IntentUninstallRelease:             true,
	IntentUpgradeRelease:               true,
	IntentRollbackRelease:              true,
	IntentChangeConfiguration:          true,
	IntentCreateKubernetesTarget:       true,
	IntentImportRuntimeTarget:          true,
	IntentUpgradeRuntimeTarget:         true,
	IntentDeleteRuntimeTarget:          true,
	IntentAddNodesRuntimeTarget:        true,
	IntentManageNode:                   true,
	IntentApplyNetworkPolicy:           true,
	IntentApplyClusterwidePolicy:       true,
	IntentDeleteClusterwidePolicy:      true,
	IntentDeleteNetworkPolicy:          true,
	IntentRollbackNetworkPolicy:        true,
	IntentExpandPersistentVolumeClaim:  true,
	IntentCreateVolumeSnapshot:         true,
	IntentRestoreVolumeSnapshot:        true,
	IntentClonePersistentVolumeClaim:   true,
	IntentDeleteVolumeSnapshot:         true,
	IntentDeletePersistentVolumeClaim:  true,
	IntentApplyStorageClass:            true,
	IntentCreatePersistentVolumeClaim:  true,
	IntentCreatePersistentVolume:       true,
	IntentDeletePersistentVolume:       true,
	IntentDeleteStorageClass:           true,
	IntentApplyGateway:                 true,
	IntentDeleteGateway:                true,
	IntentRollbackGateway:              true,
	IntentApplyHTTPRoute:               true,
	IntentDeleteHTTPRoute:              true,
	IntentRollbackHTTPRoute:            true,
	IntentImportStorageClassBinding:    true,
	IntentReconcileStorageClassBinding: true,
	IntentInstallStorageDriver:         true,
	IntentUpgradeStorageDriver:         true,
	IntentUninstallStorageDriver:       true,
	IntentReleaseRetainedVolume:        true,
	IntentSanitizeRetainedVolume:       true,
}

// requiresReleaseID reports whether the intent kind is a Release-scoped
// operation that must carry a releaseId. Cluster-management kinds are
// target-scoped and must not require one.
func requiresReleaseID(kind IntentKind) bool {
	switch kind {
	case IntentCreateKubernetesTarget, IntentImportRuntimeTarget,
		IntentUpgradeRuntimeTarget, IntentDeleteRuntimeTarget,
		IntentAddNodesRuntimeTarget, IntentManageNode,
		IntentApplyNetworkPolicy, IntentApplyClusterwidePolicy, IntentDeleteClusterwidePolicy,
		IntentDeleteNetworkPolicy, IntentRollbackNetworkPolicy,
		IntentApplyStorageClass, IntentDeleteStorageClass, IntentCreatePersistentVolumeClaim,
		IntentCreatePersistentVolume, IntentDeletePersistentVolume,
		IntentApplyGateway, IntentDeleteGateway, IntentRollbackGateway,
		IntentApplyHTTPRoute, IntentDeleteHTTPRoute, IntentRollbackHTTPRoute,
		IntentExpandPersistentVolumeClaim, IntentCreateVolumeSnapshot, IntentRestoreVolumeSnapshot, IntentClonePersistentVolumeClaim,
		IntentDeleteVolumeSnapshot, IntentDeletePersistentVolumeClaim,
		IntentImportStorageClassBinding, IntentReconcileStorageClassBinding:
		return false
	case IntentInstallStorageDriver, IntentUpgradeStorageDriver, IntentUninstallStorageDriver:
		return false
	case IntentReleaseRetainedVolume, IntentSanitizeRetainedVolume:
		return false
	default:
		return true
	}
}

var apiVersion = regexp.MustCompile(`^hnb\.io/v1$`)

var forbiddenIntentParamKeys = map[string]bool{
	"steps":             true,
	"command":           true,
	"commands":          true,
	"providerid":        true,
	"providercommand":   true,
	"providercommands":  true,
	"credential":        true,
	"credentials":       true,
	"targetcredential":  true,
	"targetcredentials": true,
	"artifactbytes":     true,
	"fencing":           true,
	"fencingtoken":      true,
	"policyresult":      true,
	"policyresults":     true,
	"approvalresult":    true,
	"approvalresults":   true,
}

// scalarParameterValue reports whether a caller-supplied parameter value is a
// scalar (string/number/bool/null). Nested objects and arrays are rejected so
// execution semantics cannot be smuggled under an allowed parameter name.
func scalarParameterValue(value any) bool {
	switch value.(type) {
	case nil, bool, string, float64, float32,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		json.Number:
		return true
	default:
		return false
	}
}

// validateScalarParameters rejects nested parameter values for every intent.
// The only exception is AddNodesRuntimeTarget's `nodes` list, whose full shape
// is pinned by validateNodeAdditions.
func validateScalarParameters(kind IntentKind, parameters map[string]any) error {
	for key, value := range parameters {
		if scalarParameterValue(value) {
			continue
		}
		if kind == IntentAddNodesRuntimeTarget && key == "nodes" {
			continue
		}
		if kind == IntentApplyClusterwidePolicy && key == "policy" {
			continue
		}
		if kind == IntentManageNode && key == "replacement" {
			continue
		}
		if (kind == IntentApplyNetworkPolicy) && (key == "policyTypes" || key == "podSelector" || key == "ingress" || key == "egress") {
			continue
		}
		if (kind == IntentApplyGateway || kind == IntentApplyHTTPRoute) && (key == "listeners" || key == "parentRefs" || key == "hostnames" || key == "rules") {
			continue
		}
		return &ValidationError{Field: "spec.parameters." + key, Reason: "only scalar parameter values are allowed"}
	}
	return nil
}

// RuntimeIntent is the parsed client request matching the runtime-intent schema.
type RuntimeIntent struct {
	APIVersion string         `json:"apiVersion"`
	Kind       IntentKind     `json:"kind"`
	Metadata   IntentMetadata `json:"metadata"`
	Spec       IntentSpec     `json:"spec"`
	rawBody    []byte
}

type IntentMetadata struct {
	IdempotencyKey string `json:"idempotencyKey"`
	CorrelationID  string `json:"correlationId"`
}

type IntentSpec struct {
	ReleaseID                   string                     `json:"releaseId"`
	TargetRef                   string                     `json:"targetRef"`
	ScopeRef                    string                     `json:"scopeRef"`
	TargetID                    string                     `json:"targetId,omitempty"`
	TargetKind                  string                     `json:"targetKind,omitempty"`
	ExpectedVersion             int64                      `json:"expectedVersion,omitempty"`
	BindingID                   string                     `json:"bindingId,omitempty"`
	BindingVersion              int64                      `json:"bindingVersion,omitempty"`
	OfferingID                  string                     `json:"offeringId,omitempty"`
	OfferingVersion             int64                      `json:"offeringVersion,omitempty"`
	StorageClassName            string                     `json:"storageClassName,omitempty"`
	StorageClassUID             string                     `json:"storageClassUid,omitempty"`
	StorageClassResourceVersion string                     `json:"storageClassResourceVersion,omitempty"`
	StorageProvisioner          string                     `json:"storageProvisioner,omitempty"`
	StorageReclaimPolicy        string                     `json:"storageReclaimPolicy,omitempty"`
	StorageVolumeBindingMode    string                     `json:"storageVolumeBindingMode,omitempty"`
	StorageAllowVolumeExpansion bool                       `json:"storageAllowVolumeExpansion,omitempty"`
	StorageClassParameters      map[string]string          `json:"storageClassParameters,omitempty"`
	ResourceLabels              map[string]string          `json:"resourceLabels,omitempty"`
	ResourceAnnotations         map[string]string          `json:"resourceAnnotations,omitempty"`
	InstallationID              string                     `json:"installationId,omitempty"`
	PackageID                   string                     `json:"packageId,omitempty"`
	PackageVersion              string                     `json:"packageVersion,omitempty"`
	CurrentVersion              string                     `json:"currentVersion,omitempty"`
	DesiredVersion              string                     `json:"desiredVersion,omitempty"`
	DisplayName                 string                     `json:"displayName,omitempty"`
	KubernetesVersion           string                     `json:"kubernetesVersion,omitempty"`
	CloudCoreEndpoint           string                     `json:"cloudCoreEndpoint,omitempty"`
	CredentialSecretRef         *SecretReferenceEntry      `json:"credentialSecretRef,omitempty"`
	SSHSecretRef                *SecretReferenceEntry      `json:"sshSecretRef,omitempty"`
	NodeGroupMappings           map[string]string          `json:"nodeGroupMappings,omitempty"`
	RiskConfirmation            *RiskConfirmation          `json:"riskConfirmation,omitempty"`
	Parameters                  map[string]any             `json:"parameters,omitempty"`
	SecretReferences            []SecretReferenceEntry     `json:"secretReferences,omitempty"`
	VolumeID                    string                     `json:"volumeId,omitempty"`
	WorkflowProviderRef         string                     `json:"workflowProviderRef,omitempty"`
	PersistentVolume            RetainedVolumeResource     `json:"persistentVolume,omitempty"`
	PersistentVolumeClaim       RetainedVolumeResource     `json:"persistentVolumeClaim,omitempty"`
	PodDependencies             []RetainedVolumeDependency `json:"podDependencies,omitempty"`
	StatefulSetDependencies     []RetainedVolumeDependency `json:"statefulSetDependencies,omitempty"`
}

type RetainedVolumeResource struct {
	Namespace, Name, UID, ResourceVersion, Phase, ReclaimPolicy string
	DeletionObserved                                            bool `json:"deletionObserved,omitempty"`
}

func (r *RetainedVolumeResource) UnmarshalJSON(data []byte) error {
	type resource RetainedVolumeResource
	var value struct {
		Namespace        string `json:"namespace"`
		Name             string `json:"name"`
		UID              string `json:"uid"`
		ResourceVersion  string `json:"resourceVersion"`
		Phase            string `json:"phase"`
		ReclaimPolicy    string `json:"reclaimPolicy"`
		DeletionObserved bool   `json:"deletionObserved"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*r = RetainedVolumeResource{Namespace: value.Namespace, Name: value.Name, UID: value.UID, ResourceVersion: value.ResourceVersion, Phase: value.Phase, ReclaimPolicy: value.ReclaimPolicy, DeletionObserved: value.DeletionObserved}
	return nil
}

func (r RetainedVolumeResource) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Namespace        string `json:"namespace,omitempty"`
		Name             string `json:"name"`
		UID              string `json:"uid"`
		ResourceVersion  string `json:"resourceVersion"`
		Phase            string `json:"phase,omitempty"`
		ReclaimPolicy    string `json:"reclaimPolicy,omitempty"`
		DeletionObserved bool   `json:"deletionObserved,omitempty"`
	}{r.Namespace, r.Name, r.UID, r.ResourceVersion, r.Phase, r.ReclaimPolicy, r.DeletionObserved})
}

type RetainedVolumeDependency struct {
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	UID             string `json:"uid"`
	ResourceVersion string `json:"resourceVersion"`
}

type RiskConfirmation struct {
	Acknowledged bool   `json:"acknowledged"`
	Confirmation string `json:"confirmation"`
	Reason       string `json:"reason,omitempty"`
}

type SecretReferenceEntry struct {
	Provider string `json:"provider"`
	Scope    string `json:"scope"`
	Name     string `json:"name"`
	Version  string `json:"version,omitempty"`
}

func IsClusterIntentKind(kind IntentKind) bool {
	return kind == IntentCreateKubernetesTarget || kind == IntentImportRuntimeTarget ||
		kind == IntentUpgradeRuntimeTarget || kind == IntentDeleteRuntimeTarget ||
		kind == IntentAddNodesRuntimeTarget || kind == IntentManageNode ||
		kind == IntentApplyNetworkPolicy || kind == IntentApplyClusterwidePolicy || kind == IntentDeleteClusterwidePolicy ||
		kind == IntentDeleteNetworkPolicy || kind == IntentRollbackNetworkPolicy ||
		kind == IntentCreatePersistentVolumeClaim || kind == IntentCreatePersistentVolume ||
		IsStorageClassIntentKind(kind) || IsGatewayIntentKind(kind) || IsPVCExpansionIntentKind(kind) || IsVolumeSnapshotIntentKind(kind) || IsStorageDeleteIntentKind(kind)
}

func IsStorageClassIntentKind(kind IntentKind) bool {
	return kind == IntentApplyStorageClass || kind == IntentDeleteStorageClass
}

func IsPVCExpansionIntentKind(kind IntentKind) bool {
	return kind == IntentExpandPersistentVolumeClaim
}

func IsVolumeSnapshotIntentKind(kind IntentKind) bool {
	return kind == IntentCreateVolumeSnapshot || kind == IntentRestoreVolumeSnapshot || kind == IntentClonePersistentVolumeClaim || kind == IntentDeleteVolumeSnapshot
}

func IsStorageDeleteIntentKind(kind IntentKind) bool {
	return kind == IntentDeleteVolumeSnapshot || kind == IntentDeletePersistentVolumeClaim || kind == IntentDeletePersistentVolume
}

func IsGatewayIntentKind(kind IntentKind) bool {
	return kind == IntentApplyGateway || kind == IntentDeleteGateway || kind == IntentRollbackGateway ||
		kind == IntentApplyHTTPRoute || kind == IntentDeleteHTTPRoute || kind == IntentRollbackHTTPRoute
}

func IsStorageIntentKind(kind IntentKind) bool {
	return kind == IntentImportStorageClassBinding || kind == IntentReconcileStorageClassBinding || IsStorageDriverIntentKind(kind) || IsRetainedVolumeIntentKind(kind)
}

func IsRetainedVolumeIntentKind(kind IntentKind) bool {
	return kind == IntentReleaseRetainedVolume || kind == IntentSanitizeRetainedVolume
}

func IsStorageDriverIntentKind(kind IntentKind) bool {
	return kind == IntentInstallStorageDriver || kind == IntentUpgradeStorageDriver || kind == IntentUninstallStorageDriver
}

// ParseRuntimeIntent decodes JSON into a RuntimeIntent and validates the
// structural contract. Returns intent validation errors only — no planning.
func ParseRuntimeIntent(body []byte) (*RuntimeIntent, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse body: %w", err)
	}

	intent := &RuntimeIntent{rawBody: body}

	// apiVersion required.
	if av, ok := raw["apiVersion"]; ok {
		if err := json.Unmarshal(av, &intent.APIVersion); err != nil {
			return nil, fmt.Errorf("apiVersion: %w", err)
		}
	} else {
		return nil, &ValidationError{Field: "apiVersion", Reason: "required"}
	}
	if !apiVersion.MatchString(intent.APIVersion) {
		return nil, &ValidationError{Field: "apiVersion", Reason: "must be hnb.io/v1"}
	}

	// kind required and must be in enum.
	if k, ok := raw["kind"]; ok {
		if err := json.Unmarshal(k, &intent.Kind); err != nil {
			return nil, fmt.Errorf("kind: %w", err)
		}
	} else {
		return nil, &ValidationError{Field: "kind", Reason: "required"}
	}
	if !intentKindValid[intent.Kind] {
		return nil, &ValidationError{Field: "kind", Reason: fmt.Sprintf("unsupported kind %q", intent.Kind)}
	}

	// metadata required.
	if md, ok := raw["metadata"]; ok {
		if err := json.Unmarshal(md, &intent.Metadata); err != nil {
			return nil, fmt.Errorf("metadata: %w", err)
		}
	} else {
		return nil, &ValidationError{Field: "metadata", Reason: "required"}
	}
	if strings.TrimSpace(intent.Metadata.IdempotencyKey) == "" {
		return nil, &ValidationError{Field: "metadata.idempotencyKey", Reason: "required, non-empty"}
	}
	if len(intent.Metadata.IdempotencyKey) > 128 {
		return nil, &ValidationError{Field: "metadata.idempotencyKey", Reason: "max 128 characters"}
	}
	if intent.Metadata.CorrelationID != "" {
		if _, err := uuid.Parse(intent.Metadata.CorrelationID); err != nil {
			return nil, &ValidationError{Field: "metadata.correlationId", Reason: "must be a valid UUID"}
		}
	}

	// spec required.
	if sp, ok := raw["spec"]; ok {
		var specRaw map[string]json.RawMessage
		if err := json.Unmarshal(sp, &specRaw); err != nil {
			return nil, fmt.Errorf("spec: %w", err)
		}
		specFields := map[string]bool{
			"releaseId": true, "targetRef": true, "scopeRef": true,
			"targetId": true, "targetKind": true, "expectedVersion": true, "desiredVersion": true,
			"bindingId": true, "bindingVersion": true, "offeringId": true, "offeringVersion": true,
			"storageClassName": true, "storageClassUid": true, "storageClassResourceVersion": true,
			"storageProvisioner": true, "storageReclaimPolicy": true, "storageVolumeBindingMode": true,
			"storageAllowVolumeExpansion": true, "storageClassParameters": true,
			"resourceLabels": true, "resourceAnnotations": true,
			"installationId": true, "packageId": true, "packageVersion": true, "currentVersion": true,
			"displayName": true, "kubernetesVersion": true, "cloudCoreEndpoint": true,
			"credentialSecretRef": true, "nodeGroupMappings": true,
			"riskConfirmation": true,
			"parameters":       true, "secretReferences": true, "sshSecretRef": true,
		}
		for k := range specRaw {
			if !specFields[k] {
				return nil, &ValidationError{Field: "spec", Reason: fmt.Sprintf("unknown field %q is not permitted", k)}
			}
		}
		if err := json.Unmarshal(sp, &intent.Spec); err != nil {
			return nil, fmt.Errorf("spec: %w", err)
		}
	} else {
		return nil, &ValidationError{Field: "spec", Reason: "required"}
	}
	if requiresReleaseID(intent.Kind) && strings.TrimSpace(intent.Spec.ReleaseID) == "" {
		return nil, &ValidationError{Field: "spec.releaseId", Reason: "required for release-scoped intents"}
	}
	if requiresReleaseID(intent.Kind) {
		if strings.TrimSpace(intent.Spec.TargetRef) == "" {
			return nil, &ValidationError{Field: "spec.targetRef", Reason: "required"}
		}
		if strings.TrimSpace(intent.Spec.ScopeRef) == "" {
			return nil, &ValidationError{Field: "spec.scopeRef", Reason: "required"}
		}
	} else if IsStorageDriverIntentKind(intent.Kind) {
		if err := validateStorageDriverIntentSpec(intent); err != nil {
			return nil, err
		}
	} else if IsRetainedVolumeIntentKind(intent.Kind) {
		if err := validateRetainedVolumeIntentSpec(intent); err != nil {
			return nil, err
		}
	} else if IsStorageIntentKind(intent.Kind) {
		if err := validateStorageIntentSpec(intent); err != nil {
			return nil, err
		}
	} else if err := validateClusterIntentSpec(intent); err != nil {
		return nil, err
	}
	if len(intent.Spec.ReleaseID) > 256 || len(intent.Spec.TargetRef) > 256 || len(intent.Spec.ScopeRef) > 256 {
		return nil, &ValidationError{Field: "spec", Reason: "fields exceed max length 256"}
	}
	if intent.Spec.RiskConfirmation != nil {
		if !intent.Spec.RiskConfirmation.Acknowledged || len(intent.Spec.RiskConfirmation.Confirmation) < 16 || len(intent.Spec.RiskConfirmation.Confirmation) > 2048 || len(intent.Spec.RiskConfirmation.Reason) > 512 {
			return nil, &ValidationError{Field: "spec.riskConfirmation", Reason: "invalid confirmation"}
		}
	}

	// parameters forbidden key check.
	for key := range intent.Spec.Parameters {
		lower := strings.ToLower(key)
		if forbiddenIntentParamKeys[lower] {
			return nil, &ValidationError{Field: "spec.parameters", Reason: fmt.Sprintf("forbidden key %q is not allowed", key)}
		}
	}
	if len(intent.Spec.Parameters) > 64 {
		return nil, &ValidationError{Field: "spec.parameters", Reason: "max 64 properties"}
	}
	if err := validateScalarParameters(intent.Kind, intent.Spec.Parameters); err != nil {
		return nil, err
	}

	// secretReferences validated.
	if len(intent.Spec.SecretReferences) > 32 {
		return nil, &ValidationError{Field: "spec.secretReferences", Reason: "max 32 items"}
	}

	return intent, nil
}

// ValidateNoExtraFields checks that the raw JSON contains only the four known
// top-level keys to catch unknown-field injection attacks.
func (i *RuntimeIntent) ValidateNoExtraFields(rawBody []byte) error {
	if len(rawBody) == 0 {
		return nil
	}
	var keys []string
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	t, err := dec.Token()
	if err != nil {
		return fmt.Errorf("parse top-level object: %w", err)
	}
	if delim, ok := t.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("expected object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return fmt.Errorf("decode key: %w", err)
		}
		keys = append(keys, key.(string))
		if dec.More() {
			var v any
			if err := dec.Decode(&v); err != nil {
				break
			}
		} else {
			break
		}
	}
	expected := map[string]bool{"apiVersion": true, "kind": true, "metadata": true, "spec": true}
	for _, k := range keys {
		if !expected[k] {
			return fmt.Errorf("unknown field %q is not permitted", k)
		}
	}
	return nil
}

// ComputeIntentDigest returns a sha256 digest over the canonical intent fields
// used for audit linkage (SEM-001).
func (i *RuntimeIntent) ComputeIntentDigest() string {
	document := core.IntentSemanticDocument{
		APIVersion: i.APIVersion, Kind: string(i.Kind), ReleaseID: i.Spec.ReleaseID,
		TargetRef: i.Spec.TargetRef, ScopeRef: i.Spec.ScopeRef, TargetID: i.Spec.TargetID,
		TargetKind: i.Spec.TargetKind, ExpectedVersion: i.Spec.ExpectedVersion,
		BindingID: i.Spec.BindingID, BindingVersion: i.Spec.BindingVersion,
		OfferingID: i.Spec.OfferingID, OfferingVersion: i.Spec.OfferingVersion,
		StorageClassName: i.Spec.StorageClassName, StorageClassUID: i.Spec.StorageClassUID,
		StorageClassVersion: i.Spec.StorageClassResourceVersion,
		ResourceLabels:      i.Spec.ResourceLabels, ResourceAnnotations: i.Spec.ResourceAnnotations,
		InstallationID: i.Spec.InstallationID, PackageID: i.Spec.PackageID,
		PackageVersion: i.Spec.PackageVersion, CurrentVersion: i.Spec.CurrentVersion,
		DesiredVersion: i.Spec.DesiredVersion, DisplayName: i.Spec.DisplayName,
		KubernetesVersion: i.Spec.KubernetesVersion, CloudCoreEndpoint: i.Spec.CloudCoreEndpoint,
		NodeGroupMappings: i.Spec.NodeGroupMappings, Parameters: i.Spec.Parameters,
	}
	if IsRetainedVolumeIntentKind(i.Kind) {
		document.VolumeID, document.WorkflowProviderRef = i.Spec.VolumeID, i.Spec.WorkflowProviderRef
		document.PersistentVolume, document.PersistentVolumeClaim = i.Spec.PersistentVolume, i.Spec.PersistentVolumeClaim
		document.PodDependencies, document.StatefulSetDependencies = i.Spec.PodDependencies, i.Spec.StatefulSetDependencies
	}
	if i.Spec.CredentialSecretRef != nil {
		ref := canonicalSecretReference(*i.Spec.CredentialSecretRef)
		document.CredentialSecretRef = &ref
	}
	for _, ref := range i.Spec.SecretReferences {
		document.SecretReferences = append(document.SecretReferences, canonicalSecretReference(ref))
	}
	return core.IntentSemanticDigest(document)
}

func canonicalSecretReference(ref SecretReferenceEntry) core.IntentSecretReference {
	return core.IntentSecretReference{Provider: ref.Provider, Scope: ref.Scope, Name: ref.Name, Version: ref.Version}
}

func sortedParams(params map[string]any) []map[string]any {
	if params == nil {
		return nil
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(params))
	for _, k := range keys {
		out = append(out, map[string]any{"k": k, "v": params[k]})
	}
	return out
}

// ValidationError represents a structural / contract validation failure.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Reason)
}

// IsValidation checks whether err is a ValidationError.
func IsValidation(err error) bool {
	_, ok := err.(*ValidationError)
	return ok
}

// IntentValidator enforces business rules beyond the JSON schema for RuntimeIntents.
type IntentValidator struct{}

func NewIntentValidator() *IntentValidator {
	return &IntentValidator{}
}

// Validate runs all structural and business-rule checks on the intent.
func (v *IntentValidator) Validate(intent *RuntimeIntent) error {
	if intent.Kind == "" {
		return &ValidationError{Field: "kind", Reason: "required"}
	}
	if requiresReleaseID(intent.Kind) && strings.TrimSpace(intent.Spec.ReleaseID) == "" {
		return &ValidationError{Field: "spec.releaseId", Reason: "required for release-scoped intents"}
	}
	if requiresReleaseID(intent.Kind) {
		if strings.TrimSpace(intent.Spec.TargetRef) == "" {
			return &ValidationError{Field: "spec.targetRef", Reason: "required"}
		}
		if strings.TrimSpace(intent.Spec.ScopeRef) == "" {
			return &ValidationError{Field: "spec.scopeRef", Reason: "required"}
		}
	} else if IsStorageDriverIntentKind(intent.Kind) {
		if err := validateStorageDriverIntentSpec(intent); err != nil {
			return err
		}
	} else if IsRetainedVolumeIntentKind(intent.Kind) {
		if err := validateRetainedVolumeIntentSpec(intent); err != nil {
			return err
		}
	} else if IsStorageIntentKind(intent.Kind) {
		if err := validateStorageIntentSpec(intent); err != nil {
			return err
		}
	} else if err := validateClusterIntentSpec(intent); err != nil {
		return err
	}
	if len(intent.Spec.ReleaseID) > 256 || len(intent.Spec.TargetRef) > 256 || len(intent.Spec.ScopeRef) > 256 {
		return &ValidationError{Field: "spec", Reason: "field exceeds max length 256"}
	}
	for key := range intent.Spec.Parameters {
		if forbiddenIntentParamKeys[strings.ToLower(key)] {
			return &ValidationError{Field: "spec.parameters", Reason: fmt.Sprintf("forbidden key %q is not allowed", key)}
		}
	}
	if len(intent.Spec.Parameters) > 64 {
		return &ValidationError{Field: "spec.parameters", Reason: "max 64 properties"}
	}
	if err := validateScalarParameters(intent.Kind, intent.Spec.Parameters); err != nil {
		return err
	}
	if len(intent.Spec.SecretReferences) > 32 {
		return &ValidationError{Field: "spec.secretReferences", Reason: "max 32 items"}
	}
	for i, ref := range intent.Spec.SecretReferences {
		if strings.TrimSpace(ref.Name) == "" {
			return &ValidationError{Field: fmt.Sprintf("spec.secretReferences[%d].name", i), Reason: "required"}
		}
	}
	return nil
}

func validateRetainedVolumeIntentSpec(intent *RuntimeIntent) error {
	if _, err := uuid.Parse(intent.Spec.TargetID); err != nil || intent.Spec.TargetKind != "KubernetesTarget" || intent.Spec.ExpectedVersion < 1 {
		return &ValidationError{Field: "spec.targetId", Reason: "a fenced KubernetesTarget is required"}
	}
	if !boundedRetainedIdentity(intent.Spec.VolumeID, 128) || !boundedRetainedIdentity(intent.Spec.WorkflowProviderRef, 256) {
		return &ValidationError{Field: "spec.volumeId", Reason: "volume and provider identities are required"}
	}
	if !validRetainedResource(intent.Spec.PersistentVolume, false) || intent.Spec.PersistentVolume.ReclaimPolicy != "Retain" || intent.Spec.PersistentVolume.Phase != "Released" {
		return &ValidationError{Field: "spec.persistentVolume", Reason: "a Released PV with Retain reclaim policy is required"}
	}
	if !validRetainedResource(intent.Spec.PersistentVolumeClaim, true) || !intent.Spec.PersistentVolumeClaim.DeletionObserved {
		return &ValidationError{Field: "spec.persistentVolumeClaim", Reason: "deleted PVC evidence is required"}
	}
	if len(intent.Spec.PodDependencies) != 0 || len(intent.Spec.StatefulSetDependencies) != 0 {
		return &ValidationError{Field: "spec", Reason: "active Pod or StatefulSet dependencies prohibit retained-volume release"}
	}
	if len(intent.Spec.Parameters) != 0 || len(intent.Spec.SecretReferences) != 0 || intent.Spec.CredentialSecretRef != nil {
		return &ValidationError{Field: "spec", Reason: "retained-volume intents accept only typed observation evidence"}
	}
	intent.Spec.TargetRef = intent.Spec.TargetID
	intent.Spec.ScopeRef = "retainedVolume:" + intent.Spec.VolumeID
	return nil
}

func validRetainedResource(value RetainedVolumeResource, namespaceRequired bool) bool {
	return boundedRetainedIdentity(value.Name, 253) && boundedRetainedIdentity(value.UID, 128) && boundedRetainedIdentity(value.ResourceVersion, 128) && (!namespaceRequired || boundedRetainedIdentity(value.Namespace, 253))
}

func boundedRetainedIdentity(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= limit && !strings.ContainsAny(value, "\x00\r\n")
}

func validateStorageDriverIntentSpec(intent *RuntimeIntent) error {
	for field, value := range map[string]string{"spec.targetId": intent.Spec.TargetID, "spec.installationId": intent.Spec.InstallationID} {
		if _, err := uuid.Parse(value); err != nil {
			return &ValidationError{Field: field, Reason: "must be a valid UUID"}
		}
	}
	if intent.Spec.TargetKind != "KubernetesTarget" || intent.Spec.ExpectedVersion < 1 {
		return &ValidationError{Field: "spec", Reason: "KubernetesTarget and target version are required"}
	}
	for field, value := range map[string]string{"spec.packageId": intent.Spec.PackageID, "spec.packageVersion": intent.Spec.PackageVersion} {
		if strings.TrimSpace(value) == "" || len(value) > 256 || strings.ContainsAny(value, "\x00\r\n") {
			return &ValidationError{Field: field, Reason: "must be a bounded non-empty identity"}
		}
	}
	if strings.TrimSpace(intent.Spec.KubernetesVersion) == "" {
		return &ValidationError{Field: "spec.kubernetesVersion", Reason: "required"}
	}
	if intent.Kind == IntentUpgradeStorageDriver && strings.TrimSpace(intent.Spec.CurrentVersion) == "" {
		return &ValidationError{Field: "spec.currentVersion", Reason: "required for upgrade"}
	}
	if intent.Kind != IntentUpgradeStorageDriver && intent.Spec.CurrentVersion != "" {
		return &ValidationError{Field: "spec.currentVersion", Reason: "only valid for upgrade"}
	}
	if len(intent.Spec.Parameters) > 32 {
		return &ValidationError{Field: "spec.parameters", Reason: "max 32 properties"}
	}
	for key, value := range intent.Spec.Parameters {
		switch typed := value.(type) {
		case nil, bool, float64:
		case string:
			if len(typed) > 4096 || strings.ContainsAny(typed, "\x00\r\n") {
				return &ValidationError{Field: "spec.parameters." + key, Reason: "string value is invalid"}
			}
		default:
			return &ValidationError{Field: "spec.parameters." + key, Reason: "only scalar sanitized values are allowed"}
		}
	}
	intent.Spec.TargetRef = intent.Spec.TargetID
	intent.Spec.ScopeRef = "storageDriverInstallation:" + intent.Spec.InstallationID
	return nil
}

func validateStorageIntentSpec(intent *RuntimeIntent) error {
	for field, value := range map[string]string{
		"spec.targetId": intent.Spec.TargetID, "spec.bindingId": intent.Spec.BindingID,
		"spec.offeringId": intent.Spec.OfferingID,
	} {
		if _, err := uuid.Parse(value); err != nil {
			return &ValidationError{Field: field, Reason: "must be a valid UUID"}
		}
	}
	if intent.Spec.TargetKind != "KubernetesTarget" {
		return &ValidationError{Field: "spec.targetKind", Reason: "must be KubernetesTarget"}
	}
	if intent.Spec.ExpectedVersion < 1 || intent.Spec.OfferingVersion < 1 {
		return &ValidationError{Field: "spec", Reason: "target and offering versions must be at least 1"}
	}
	if intent.Kind == IntentReconcileStorageClassBinding && intent.Spec.BindingVersion < 1 {
		return &ValidationError{Field: "spec.bindingVersion", Reason: "must be at least 1"}
	}
	for field, value := range map[string]string{
		"spec.storageClassName":            intent.Spec.StorageClassName,
		"spec.storageClassUid":             intent.Spec.StorageClassUID,
		"spec.storageClassResourceVersion": intent.Spec.StorageClassResourceVersion,
	} {
		if strings.TrimSpace(value) == "" || len(value) > 253 || strings.ContainsAny(value, "\x00\r\n") {
			return &ValidationError{Field: field, Reason: "must be a bounded non-empty identity"}
		}
	}
	if len(intent.Spec.Parameters) != 0 || len(intent.Spec.SecretReferences) != 0 || intent.Spec.CredentialSecretRef != nil {
		return &ValidationError{Field: "spec", Reason: "storage binding intents accept only typed identity fields and no secret values"}
	}
	intent.Spec.TargetRef = intent.Spec.TargetID
	intent.Spec.ScopeRef = "storageClassBinding:" + intent.Spec.BindingID
	return nil
}

func validateClusterIntentSpec(intent *RuntimeIntent) error {
	if intent.Spec.TargetKind != "KubernetesTarget" && intent.Spec.TargetKind != "EdgeRuntimeTarget" {
		return &ValidationError{Field: "spec.targetKind", Reason: "must be KubernetesTarget or EdgeRuntimeTarget"}
	}
	switch intent.Kind {
	case IntentCreateKubernetesTarget:
		// Edge create reaches the compatibility matrix so the stable
		// TARGET_ACTION_UNSUPPORTED reason remains authoritative.
		if intent.Spec.TargetKind == "KubernetesTarget" {
			if strings.TrimSpace(intent.Spec.DisplayName) == "" {
				return &ValidationError{Field: "spec.displayName", Reason: "required"}
			}
			if intent.Spec.CredentialSecretRef == nil {
				return &ValidationError{Field: "spec.credentialSecretRef", Reason: "required"}
			}
		}
	case IntentImportRuntimeTarget:
		if strings.TrimSpace(intent.Spec.DisplayName) == "" {
			return &ValidationError{Field: "spec.displayName", Reason: "required"}
		}
		if intent.Spec.CredentialSecretRef == nil {
			return &ValidationError{Field: "spec.credentialSecretRef", Reason: "required"}
		}
		if intent.Spec.TargetKind == "EdgeRuntimeTarget" {
			normalized, err := normalizeCloudCoreEndpoint(intent.Spec.CloudCoreEndpoint)
			if err != nil {
				return &ValidationError{Field: "spec.cloudCoreEndpoint", Reason: err.Error()}
			}
			intent.Spec.CloudCoreEndpoint = normalized
		}
	case IntentUpgradeRuntimeTarget, IntentDeleteRuntimeTarget, IntentAddNodesRuntimeTarget, IntentManageNode, IntentApplyNetworkPolicy, IntentApplyClusterwidePolicy, IntentDeleteClusterwidePolicy, IntentDeleteNetworkPolicy, IntentRollbackNetworkPolicy,
		IntentApplyStorageClass, IntentDeleteStorageClass, IntentCreatePersistentVolumeClaim,
		IntentCreatePersistentVolume, IntentDeletePersistentVolume,
		IntentApplyGateway, IntentDeleteGateway, IntentRollbackGateway, IntentApplyHTTPRoute, IntentDeleteHTTPRoute, IntentRollbackHTTPRoute,
		IntentExpandPersistentVolumeClaim, IntentCreateVolumeSnapshot, IntentRestoreVolumeSnapshot, IntentClonePersistentVolumeClaim, IntentDeleteVolumeSnapshot, IntentDeletePersistentVolumeClaim:
		if _, err := uuid.Parse(intent.Spec.TargetID); err != nil {
			return &ValidationError{Field: "spec.targetId", Reason: "must be a valid UUID"}
		}
		if intent.Spec.ExpectedVersion < 1 {
			return &ValidationError{Field: "spec.expectedVersion", Reason: "must be at least 1"}
		}
		intent.Spec.TargetRef = intent.Spec.TargetID
		if intent.Kind == IntentUpgradeRuntimeTarget && strings.TrimSpace(intent.Spec.DesiredVersion) == "" {
			return &ValidationError{Field: "spec.desiredVersion", Reason: "required"}
		}
		if intent.Kind == IntentAddNodesRuntimeTarget {
			if intent.Spec.SSHSecretRef == nil {
				return &ValidationError{Field: "spec.sshSecretRef", Reason: "required for node add"}
			}
			if err := validateNodeAdditions(intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if intent.Kind == IntentManageNode {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "node management requires KubernetesTarget"}
			}
			if err := validateNodeManagement(intent.Spec.Parameters); err != nil {
				return err
			}
			if action, _ := intent.Spec.Parameters["action"].(string); (action == "remove" || action == "replace") && intent.Spec.SSHSecretRef == nil {
				return &ValidationError{Field: "spec.sshSecretRef", Reason: "required for node remove or replace"}
			}
		}
		if intent.Kind == IntentApplyNetworkPolicy || intent.Kind == IntentDeleteNetworkPolicy || intent.Kind == IntentRollbackNetworkPolicy {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "network policy requires KubernetesTarget"}
			}
			if err := validateNetworkPolicyManagement(intent.Kind, intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if intent.Kind == IntentApplyClusterwidePolicy || intent.Kind == IntentDeleteClusterwidePolicy {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "clusterwide policy requires KubernetesTarget"}
			}
			if err := validateClusterwidePolicy(intent.Kind, intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if IsGatewayIntentKind(intent.Kind) {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "gateway resources require KubernetesTarget"}
			}
			if err := validateGatewayManagement(intent.Kind, intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if IsStorageClassIntentKind(intent.Kind) {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "StorageClass lifecycle requires KubernetesTarget"}
			}
			if err := validateStorageClassManagement(intent); err != nil {
				return err
			}
		}
		if intent.Kind == IntentCreatePersistentVolumeClaim {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "PVC creation requires KubernetesTarget"}
			}
			if err := validatePVCCreation(intent); err != nil {
				return err
			}
		}
		if intent.Kind == IntentCreatePersistentVolume {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "PV creation requires KubernetesTarget"}
			}
			if err := validatePVCreation(intent); err != nil {
				return err
			}
		}
		if IsPVCExpansionIntentKind(intent.Kind) {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "PVC expansion requires KubernetesTarget"}
			}
			if err := validatePVCExpansion(intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if IsVolumeSnapshotIntentKind(intent.Kind) && intent.Kind != IntentDeleteVolumeSnapshot {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "volume snapshot operations require KubernetesTarget"}
			}
			if err := validateVolumeSnapshotIntent(intent.Kind, intent.Spec.Parameters); err != nil {
				return err
			}
		}
		if IsStorageDeleteIntentKind(intent.Kind) {
			if intent.Spec.TargetKind != "KubernetesTarget" {
				return &ValidationError{Field: "spec.targetKind", Reason: "storage deletion requires KubernetesTarget"}
			}
			if err := validateStorageDelete(intent.Kind, intent.Spec.Parameters); err != nil {
				return err
			}
		}
	}
	if intent.Spec.CredentialSecretRef != nil && strings.TrimSpace(intent.Spec.CredentialSecretRef.Name) == "" {
		return &ValidationError{Field: "spec.credentialSecretRef.name", Reason: "required"}
	}
	return nil
}

func validateStorageClassManagement(intent *RuntimeIntent) error {
	name := strings.TrimSpace(intent.Spec.StorageClassName)
	if name == "" || len(name) > 253 || strings.ContainsAny(name, "\x00\r\n\t ") {
		return &ValidationError{Field: "spec.storageClassName", Reason: "must be a bounded DNS-1123 name"}
	}
	if intent.Kind == IntentDeleteStorageClass {
		if intent.Spec.StorageProvisioner != "" || intent.Spec.StorageReclaimPolicy != "" || intent.Spec.StorageVolumeBindingMode != "" || intent.Spec.StorageAllowVolumeExpansion || len(intent.Spec.StorageClassParameters) > 0 {
			return &ValidationError{Field: "spec", Reason: "delete accepts only StorageClass name and UID"}
		}
	}
	if intent.Kind == IntentApplyStorageClass {
		provisioner := strings.TrimSpace(intent.Spec.StorageProvisioner)
		if provisioner == "" || len(provisioner) > 256 || strings.ContainsAny(provisioner, "\x00\r\n") {
			return &ValidationError{Field: "spec.storageProvisioner", Reason: "required and must be bounded"}
		}
		if intent.Spec.StorageReclaimPolicy != "" && intent.Spec.StorageReclaimPolicy != "Delete" && intent.Spec.StorageReclaimPolicy != "Retain" {
			return &ValidationError{Field: "spec.storageReclaimPolicy", Reason: "must be Delete or Retain"}
		}
		if intent.Spec.StorageVolumeBindingMode != "" && intent.Spec.StorageVolumeBindingMode != "Immediate" && intent.Spec.StorageVolumeBindingMode != "WaitForFirstConsumer" {
			return &ValidationError{Field: "spec.storageVolumeBindingMode", Reason: "must be Immediate or WaitForFirstConsumer"}
		}
		if len(intent.Spec.StorageClassParameters) > 64 {
			return &ValidationError{Field: "spec.storageClassParameters", Reason: "max 64 entries"}
		}
		for key, value := range intent.Spec.StorageClassParameters {
			if strings.TrimSpace(key) == "" || len(key) > 128 || len(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") {
				return &ValidationError{Field: "spec.storageClassParameters." + key, Reason: "must be bounded"}
			}
		}
	}
	return nil
}

func validatePVCCreation(intent *RuntimeIntent) error {
	namespace, _ := intent.Spec.Parameters["namespace"].(string)
	name, _ := intent.Spec.Parameters["name"].(string)
	accessMode, _ := intent.Spec.Parameters["accessMode"].(string)
	requestedSize, _ := intent.Spec.Parameters["requestedSize"].(string)
	if namespace == "" || len(namespace) > 63 || name == "" || len(name) > 253 || requestedSize == "" || len(requestedSize) > 64 {
		return &ValidationError{Field: "spec.parameters", Reason: "namespace, name, accessMode, and requestedSize are required"}
	}
	switch accessMode {
	case "ReadWriteOnce", "ReadOnlyMany", "ReadWriteMany", "ReadWriteOncePod":
	default:
		return &ValidationError{Field: "spec.parameters.accessMode", Reason: "unsupported access mode"}
	}
	if len(intent.Spec.Parameters) != 4 {
		return &ValidationError{Field: "spec.parameters", Reason: "only namespace, name, accessMode, and requestedSize are accepted"}
	}
	if intent.Spec.StorageClassName == "" || len(intent.Spec.StorageClassName) > 253 {
		return &ValidationError{Field: "spec.storageClassName", Reason: "required"}
	}
	if err := validateResourceMetadata(intent.Spec.ResourceLabels, false); err != nil {
		return &ValidationError{Field: "spec.resourceLabels", Reason: err.Error()}
	}
	if err := validateResourceMetadata(intent.Spec.ResourceAnnotations, true); err != nil {
		return &ValidationError{Field: "spec.resourceAnnotations", Reason: err.Error()}
	}
	return nil
}

func validatePVCreation(intent *RuntimeIntent) error {
	name, _ := intent.Spec.Parameters["name"].(string)
	capacity, _ := intent.Spec.Parameters["capacity"].(string)
	accessMode, _ := intent.Spec.Parameters["accessMode"].(string)
	nfsServer, _ := intent.Spec.Parameters["nfsServer"].(string)
	nfsPath, _ := intent.Spec.Parameters["nfsPath"].(string)
	if name == "" || len(name) > 253 || capacity == "" || len(capacity) > 64 || nfsServer == "" || len(nfsServer) > 253 || strings.ContainsAny(nfsServer, " \t\r\n") || nfsPath == "" || len(nfsPath) > 1024 {
		return &ValidationError{Field: "spec.parameters", Reason: "name, capacity, accessMode, nfsServer, and nfsPath are required"}
	}
	if !strings.HasPrefix(nfsPath, "/") || strings.Contains(nfsPath, "..") {
		return &ValidationError{Field: "spec.parameters.nfsPath", Reason: "must be absolute without parent traversal"}
	}
	if len(intent.Spec.Parameters) != 6 {
		return &ValidationError{Field: "spec.parameters", Reason: "only action, name, capacity, accessMode, nfsServer, and nfsPath are accepted"}
	}
	switch accessMode {
	case "ReadWriteOnce", "ReadOnlyMany", "ReadWriteMany", "ReadWriteOncePod":
	default:
		return &ValidationError{Field: "spec.parameters.accessMode", Reason: "unsupported access mode"}
	}
	if err := validateResourceMetadata(intent.Spec.ResourceLabels, false); err != nil {
		return &ValidationError{Field: "spec.resourceLabels", Reason: err.Error()}
	}
	if err := validateResourceMetadata(intent.Spec.ResourceAnnotations, true); err != nil {
		return &ValidationError{Field: "spec.resourceAnnotations", Reason: err.Error()}
	}
	return nil
}

func validatePersistentVolumeDelete(parameters map[string]any) error {
	if value, _ := parameters["action"].(string); value != "delete" {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be delete"}
	}
	name, _ := parameters["name"].(string)
	uid, _ := parameters["expectedUID"].(string)
	ack, _ := parameters["dataRetentionAcknowledged"].(string)
	if name == "" || len(name) > 253 || uid == "" || len(uid) > 128 {
		return &ValidationError{Field: "spec.parameters", Reason: "name and expectedUID are required"}
	}
	if ack != "true" {
		return &ValidationError{Field: "spec.parameters.dataRetentionAcknowledged", Reason: "must be true"}
	}
	if len(parameters) != 4 {
		return &ValidationError{Field: "spec.parameters", Reason: "only action, name, expectedUID, and dataRetentionAcknowledged are accepted"}
	}
	return nil
}

var nodeTaintPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+(=[A-Za-z0-9._-]*)?:(NoSchedule|PreferNoSchedule|NoExecute)$`)

func validNodeLabelKey(value string) bool {
	if value == "" || len(value) > 253 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' || char == '/' {
			continue
		}
		return false
	}
	return true
}

func validNodeLabelValue(value string) bool {
	if value == "" || len(value) > 63 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' {
			continue
		}
		return false
	}
	return true
}

func validateResourceMetadata(values map[string]string, rejectHNB bool) error {
	if len(values) > 64 {
		return errors.New("max 64 entries")
	}
	for key, value := range values {
		if strings.TrimSpace(key) == "" || len(key) > 128 || len(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") {
			return errors.New("keys and values must be bounded")
		}
		if rejectHNB {
			switch key {
			case "hnb.io/managed-by", "hnb.io/target-id", "hnb.io/tenant-id", "hnb.io/operation-id", "hnb.io/idempotency-key", "hnb.io/action":
				return errors.New("HNB ownership annotations cannot be overridden")
			}
		}
	}
	return nil
}

func gatewayAction(kind IntentKind) string {
	if kind == IntentDeleteGateway || kind == IntentDeleteHTTPRoute {
		return "delete"
	}
	if kind == IntentRollbackGateway || kind == IntentRollbackHTTPRoute {
		return "rollback"
	}
	return "apply"
}

func gatewayResourceKind(kind IntentKind) string {
	if kind == IntentApplyHTTPRoute || kind == IntentDeleteHTTPRoute || kind == IntentRollbackHTTPRoute {
		return "HTTPRoute"
	}
	return "Gateway"
}

func validateStorageDelete(kind IntentKind, parameters map[string]any) error {
	if kind == IntentDeletePersistentVolume {
		return validatePersistentVolumeDelete(parameters)
	}
	action := "delete"
	if value, _ := parameters["action"].(string); value != action {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be delete"}
	}
	namespace, _ := parameters["namespace"].(string)
	name, _ := parameters["name"].(string)
	uid, _ := parameters["expectedUID"].(string)
	if namespace == "" || len(namespace) > 63 || name == "" || len(name) > 253 || uid == "" || len(uid) > 128 {
		return &ValidationError{Field: "spec.parameters", Reason: "namespace, name, and expectedUID are required"}
	}
	if kind == IntentDeletePersistentVolumeClaim {
		mode, _ := parameters["mode"].(string)
		if mode != "retain" && mode != "delete" {
			return &ValidationError{Field: "spec.parameters.mode", Reason: "must be retain or delete"}
		}
		if value, _ := parameters["dataCleanupAuthorized"].(string); value != "" && value != "true" {
			return &ValidationError{Field: "spec.parameters.dataCleanupAuthorized", Reason: "must be true when present"}
		}
	}
	return nil
}

func validateVolumeSnapshotIntent(kind IntentKind, parameters map[string]any) error {
	action := "create"
	allowed := map[string]bool{"action": true, "namespace": true, "name": true}
	if kind == IntentDeleteVolumeSnapshot {
		// delete is handled by validateStorageDelete
	} else if kind == IntentCreateVolumeSnapshot {
		allowed["sourcePVC"], allowed["snapshotClassName"], allowed["expectedPVCUID"] = true, true, true
	} else if kind == IntentRestoreVolumeSnapshot {
		action = "restore"
		allowed["snapshotName"], allowed["storageClassName"], allowed["expectedSnapshotUID"], allowed["size"] = true, true, true, true
	} else {
		action = "clone"
		allowed["sourcePVC"], allowed["storageClassName"], allowed["expectedPVCUID"], allowed["size"] = true, true, true, true
	}
	if value, _ := parameters["action"].(string); value != action {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be " + action}
	}
	for key := range parameters {
		if !allowed[key] {
			return &ValidationError{Field: "spec.parameters." + key, Reason: "unsupported field"}
		}
	}
	namespace, _ := parameters["namespace"].(string)
	name, _ := parameters["name"].(string)
	if namespace == "" || len(namespace) > 63 || name == "" || len(name) > 253 {
		return &ValidationError{Field: "spec.parameters.namespace", Reason: "namespace and name are required"}
	}
	switch kind {
	case IntentCreateVolumeSnapshot:
		if source, _ := parameters["sourcePVC"].(string); source == "" || len(source) > 253 {
			return &ValidationError{Field: "spec.parameters.sourcePVC", Reason: "is required"}
		}
		if class, _ := parameters["snapshotClassName"].(string); class == "" || len(class) > 253 {
			return &ValidationError{Field: "spec.parameters.snapshotClassName", Reason: "is required"}
		}
		if uid, _ := parameters["expectedPVCUID"].(string); uid == "" || len(uid) > 128 {
			return &ValidationError{Field: "spec.parameters.expectedPVCUID", Reason: "is required"}
		}
	case IntentRestoreVolumeSnapshot:
		if snapshot, _ := parameters["snapshotName"].(string); snapshot == "" || len(snapshot) > 253 {
			return &ValidationError{Field: "spec.parameters.snapshotName", Reason: "is required"}
		}
		if uid, _ := parameters["expectedSnapshotUID"].(string); uid == "" || len(uid) > 128 {
			return &ValidationError{Field: "spec.parameters.expectedSnapshotUID", Reason: "is required"}
		}
		fallthrough
	default:
		if class, _ := parameters["storageClassName"].(string); class == "" || len(class) > 253 {
			return &ValidationError{Field: "spec.parameters.storageClassName", Reason: "is required"}
		}
		if kind == IntentClonePersistentVolumeClaim {
			if source, _ := parameters["sourcePVC"].(string); source == "" || len(source) > 253 {
				return &ValidationError{Field: "spec.parameters.sourcePVC", Reason: "is required"}
			}
			if uid, _ := parameters["expectedPVCUID"].(string); uid == "" || len(uid) > 128 {
				return &ValidationError{Field: "spec.parameters.expectedPVCUID", Reason: "is required"}
			}
		}
	}
	if size, _ := parameters["size"].(string); size != "" && !regexp.MustCompile(`^[1-9][0-9]*(\.[0-9]+)?(Ki|Mi|Gi|Ti|Pi|Ei|k|M|G|T|P|E)?$`).MatchString(strings.TrimSpace(size)) {
		return &ValidationError{Field: "spec.parameters.size", Reason: "must be a positive Kubernetes quantity"}
	}
	return nil
}

func validatePVCExpansion(parameters map[string]any) error {
	allowed := map[string]bool{"action": true, "namespace": true, "name": true, "expectedUID": true, "requestedSize": true, "storageClassUID": true}
	if value, _ := parameters["action"].(string); value != "expand" {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be expand"}
	}
	for key := range parameters {
		if !allowed[key] {
			return &ValidationError{Field: "spec.parameters." + key, Reason: "unsupported field"}
		}
	}
	namespace, _ := parameters["namespace"].(string)
	name, _ := parameters["name"].(string)
	uid, _ := parameters["expectedUID"].(string)
	size, _ := parameters["requestedSize"].(string)
	if namespace == "" || len(namespace) > 63 || name == "" || len(name) > 253 || uid == "" || len(uid) > 128 {
		return &ValidationError{Field: "spec.parameters", Reason: "namespace, name, and expectedUID are required"}
	}
	if !regexp.MustCompile(`^[1-9][0-9]*(\.[0-9]+)?(Ki|Mi|Gi|Ti|Pi|Ei|k|M|G|T|P|E)?$`).MatchString(strings.TrimSpace(size)) {
		return &ValidationError{Field: "spec.parameters.requestedSize", Reason: "must be a positive Kubernetes quantity"}
	}
	if classUID, _ := parameters["storageClassUID"].(string); len(classUID) > 128 {
		return &ValidationError{Field: "spec.parameters.storageClassUID", Reason: "is too long"}
	}
	return nil
}

func validateGatewayManagement(kind IntentKind, parameters map[string]any) error {
	action := gatewayAction(kind)
	allowed := map[string]bool{"action": true, "namespace": true, "name": true}
	if action != "apply" {
		allowed["expectedUID"] = true
	} else if gatewayResourceKind(kind) == "Gateway" {
		allowed["description"], allowed["gatewayClassName"], allowed["listeners"] = true, true, true
	} else {
		allowed["description"], allowed["parentRefs"], allowed["hostnames"], allowed["rules"] = true, true, true, true
	}
	if value, _ := parameters["action"].(string); value != action {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be " + action}
	}
	for key := range parameters {
		if !allowed[key] {
			return &ValidationError{Field: "spec.parameters." + key, Reason: "unsupported field"}
		}
	}
	namespace, _ := parameters["namespace"].(string)
	name, _ := parameters["name"].(string)
	if namespace == "" || len(namespace) > 63 {
		return &ValidationError{Field: "spec.parameters.namespace", Reason: "required"}
	}
	if name == "" || len(name) > 253 {
		return &ValidationError{Field: "spec.parameters.name", Reason: "required"}
	}
	if action != "apply" {
		if uid, _ := parameters["expectedUID"].(string); strings.TrimSpace(uid) == "" || len(uid) > 128 {
			return &ValidationError{Field: "spec.parameters.expectedUID", Reason: "required"}
		}
		return nil
	}
	if gatewayResourceKind(kind) == "Gateway" {
		listeners, ok := parameters["listeners"].([]any)
		if !ok || len(listeners) == 0 || len(listeners) > 8 {
			return &ValidationError{Field: "spec.parameters.listeners", Reason: "must contain 1 to 8 entries"}
		}
		if value, _ := parameters["gatewayClassName"].(string); strings.TrimSpace(value) == "" || len(value) > 253 {
			return &ValidationError{Field: "spec.parameters.gatewayClassName", Reason: "required"}
		}
		return nil
	}
	parents, ok := parameters["parentRefs"].([]any)
	if !ok || len(parents) == 0 || len(parents) > 4 {
		return &ValidationError{Field: "spec.parameters.parentRefs", Reason: "must contain 1 to 4 entries"}
	}
	rules, ok := parameters["rules"].([]any)
	if !ok || len(rules) == 0 || len(rules) > 16 {
		return &ValidationError{Field: "spec.parameters.rules", Reason: "must contain 1 to 16 entries"}
	}
	return nil
}

func validateClusterwidePolicy(kind IntentKind, parameters map[string]any) error {
	action, _ := parameters["action"].(string)
	name, _ := parameters["name"].(string)
	if action != "apply" && action != "delete" {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be apply or delete"}
	}
	if (kind == IntentApplyClusterwidePolicy && action != "apply") || (kind == IntentDeleteClusterwidePolicy && action != "delete") {
		return &ValidationError{Field: "spec.parameters.action", Reason: "does not match intent kind"}
	}
	if !nodeAdditionNamePattern.MatchString(name) || len(name) > 253 {
		return &ValidationError{Field: "spec.parameters.name", Reason: "must be a DNS-1123 subdomain"}
	}
	if action == "apply" {
		if len(parameters) != 3 {
			return &ValidationError{Field: "spec.parameters", Reason: "apply accepts action, name and policy only"}
		}
		policy, ok := parameters["policy"].(map[string]any)
		if !ok || len(policy) == 0 {
			return &ValidationError{Field: "spec.parameters.policy", Reason: "must be a non-empty object"}
		}
		allowed := map[string]bool{"endpointSelector": true, "ingress": true, "egress": true, "ingressDeny": true, "egressDeny": true, "enableDefaultDeny": true, "nodeSelector": true, "description": true}
		for key := range policy {
			if !allowed[key] {
				return &ValidationError{Field: "spec.parameters.policy." + key, Reason: "unsupported clusterwide policy field"}
			}
		}
		encoded, err := json.Marshal(policy)
		if err != nil || len(encoded) > 64<<10 {
			return &ValidationError{Field: "spec.parameters.policy", Reason: "must be valid JSON no larger than 64KiB"}
		}
		return nil
	}
	if len(parameters) != 3 {
		return &ValidationError{Field: "spec.parameters", Reason: "delete accepts action, name and expectedUID only"}
	}
	uid, _ := parameters["expectedUID"].(string)
	if uid == "" || len(uid) > 128 {
		return &ValidationError{Field: "spec.parameters.expectedUID", Reason: "required"}
	}
	return nil
}

func validateNetworkPolicyManagement(kind IntentKind, parameters map[string]any) error {
	action, _ := parameters["action"].(string)
	wantAction := "apply"
	allowed := map[string]bool{"action": true, "namespace": true, "name": true, "description": true, "podSelector": true, "policyTypes": true, "ingress": true, "egress": true}
	if kind == IntentDeleteNetworkPolicy || kind == IntentRollbackNetworkPolicy {
		wantAction = "delete"
		if kind == IntentRollbackNetworkPolicy {
			wantAction = "rollback"
		}
		allowed = map[string]bool{"action": true, "namespace": true, "name": true, "expectedUID": true}
	}
	if strings.TrimSpace(action) != wantAction {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be " + wantAction}
	}
	for key := range parameters {
		if !allowed[key] {
			return &ValidationError{Field: "spec.parameters." + key, Reason: "unsupported field"}
		}
	}
	namespace, _ := parameters["namespace"].(string)
	name, _ := parameters["name"].(string)
	if namespace == "" || len(namespace) > 63 {
		return &ValidationError{Field: "spec.parameters.namespace", Reason: "required"}
	}
	if name == "" || len(name) > 253 {
		return &ValidationError{Field: "spec.parameters.name", Reason: "required"}
	}
	if kind == IntentDeleteNetworkPolicy || kind == IntentRollbackNetworkPolicy {
		if uid, _ := parameters["expectedUID"].(string); strings.TrimSpace(uid) == "" || len(uid) > 128 {
			return &ValidationError{Field: "spec.parameters.expectedUID", Reason: "required"}
		}
		return nil
	}
	types, ok := parameters["policyTypes"].([]any)
	if !ok || len(types) == 0 || len(types) > 2 {
		return &ValidationError{Field: "spec.parameters.policyTypes", Reason: "must contain Ingress and/or Egress"}
	}
	seen := map[string]bool{}
	for _, raw := range types {
		value, _ := raw.(string)
		if value != "Ingress" && value != "Egress" {
			return &ValidationError{Field: "spec.parameters.policyTypes", Reason: "unsupported policy type"}
		}
		if seen[value] {
			return &ValidationError{Field: "spec.parameters.policyTypes", Reason: "duplicate policy type"}
		}
		seen[value] = true
	}
	if selector, ok := parameters["podSelector"]; ok {
		labels, ok := selector.(map[string]any)
		if !ok {
			return &ValidationError{Field: "spec.parameters.podSelector", Reason: "must be an object"}
		}
		for key, raw := range labels {
			value, ok := raw.(string)
			if !ok || !networkPolicyLabelKey(key) || len(value) > 63 {
				return &ValidationError{Field: "spec.parameters.podSelector." + key, Reason: "invalid label"}
			}
		}
	}
	for _, direction := range []string{"ingress", "egress"} {
		if raw, present := parameters[direction]; present {
			rules, ok := raw.([]any)
			if !ok {
				return &ValidationError{Field: "spec.parameters." + direction, Reason: "must be an array"}
			}
			for i, rawRule := range rules {
				rule, ok := rawRule.(map[string]any)
				if !ok {
					return &ValidationError{Field: fmt.Sprintf("spec.parameters.%s[%d]", direction, i), Reason: "must be an object"}
				}
				for key := range rule {
					if key != "namespace" && key != "port" && key != "protocol" {
						return &ValidationError{Field: fmt.Sprintf("spec.parameters.%s[%d].%s", direction, i, key), Reason: "unsupported field"}
					}
				}
				namespace, _ := rule["namespace"].(string)
				if !networkPolicyDNSLabel(namespace) {
					return &ValidationError{Field: fmt.Sprintf("spec.parameters.%s[%d].namespace", direction, i), Reason: "peer namespace is required"}
				}
				if rawPort, present := rule["port"]; present {
					if port, ok := networkPolicyPortNumber(rawPort); !ok || port < 1 || port > 65535 {
						return &ValidationError{Field: fmt.Sprintf("spec.parameters.%s[%d].port", direction, i), Reason: "must be an integer between 1 and 65535"}
					}
				}
				if rawProtocol, present := rule["protocol"]; present {
					protocol, _ := rawProtocol.(string)
					if protocol != "TCP" && protocol != "UDP" && protocol != "SCTP" {
						return &ValidationError{Field: fmt.Sprintf("spec.parameters.%s[%d].protocol", direction, i), Reason: "unsupported protocol"}
					}
				}
			}
		}
	}
	return nil
}

func networkPolicyDNSLabel(value string) bool {
	if len(value) == 0 || len(value) > 63 {
		return false
	}
	matched, _ := regexp.MatchString(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`, value)
	return matched
}

func networkPolicyLabelKey(value string) bool {
	if value == "" || len(value) > 253 {
		return false
	}
	matched, _ := regexp.MatchString(`^([a-z0-9]([-a-z0-9.]*[a-z0-9])?/)?[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`, value)
	return matched
}

func networkPolicyPortNumber(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return int(typed), typed == math.Trunc(typed)
	case int:
		return typed, true
	case int64:
		return int(typed), true
	default:
		return 0, false
	}
}

func validateNodeManagement(parameters map[string]any) error {
	rawAction, present := parameters["action"]
	if !present {
		return &ValidationError{Field: "spec.parameters", Reason: "node management requires action and nodeName"}
	}
	action, ok := rawAction.(string)
	if !ok || (strings.TrimSpace(action) != "cordon" && strings.TrimSpace(action) != "uncordon" && strings.TrimSpace(action) != "drain" && strings.TrimSpace(action) != "remove" && strings.TrimSpace(action) != "replace") {
		return &ValidationError{Field: "spec.parameters.action", Reason: "must be cordon, uncordon, drain, remove, or replace"}
	}
	want := 2
	if strings.TrimSpace(action) == "remove" {
		want = 3
	}
	if strings.TrimSpace(action) == "replace" {
		want = 4
	}
	if len(parameters) != want {
		switch want {
		case 3:
			return &ValidationError{Field: "spec.parameters", Reason: "node remove requires action, nodeName, and nodeUID"}
		case 4:
			return &ValidationError{Field: "spec.parameters", Reason: "node replace requires action, nodeName, nodeUID, and replacement"}
		default:
			return &ValidationError{Field: "spec.parameters", Reason: "node management requires action and nodeName"}
		}
	}
	nodeName, ok := parameters["nodeName"].(string)
	if !ok || len(nodeName) == 0 || len(nodeName) > 253 || !nodeAdditionNamePattern.MatchString(nodeName) {
		return &ValidationError{Field: "spec.parameters.nodeName", Reason: "must be an RFC-1123 subdomain"}
	}
	if strings.TrimSpace(action) == "remove" || strings.TrimSpace(action) == "replace" {
		nodeUID, ok := parameters["nodeUID"].(string)
		if !ok || strings.TrimSpace(nodeUID) == "" || len(nodeUID) > 128 {
			return &ValidationError{Field: "spec.parameters.nodeUID", Reason: "required for node remove or replace"}
		}
	}
	if strings.TrimSpace(action) == "replace" {
		if err := validateReplacement(parameters["replacement"]); err != nil {
			return err
		}
	}
	return nil
}

func validateReplacement(raw any) error {
	obj, ok := raw.(map[string]any)
	if !ok {
		return &ValidationError{Field: "spec.parameters.replacement", Reason: "must be an object"}
	}
	for key := range obj {
		if key != "name" && key != "user" && key != "port" {
			return &ValidationError{Field: "spec.parameters.replacement." + key, Reason: "unsupported field"}
		}
	}
	name, _ := obj["name"].(string)
	if strings.TrimSpace(name) == "" || len(name) > 253 {
		return &ValidationError{Field: "spec.parameters.replacement.name", Reason: "required and must be at most 253 characters"}
	}
	if rawPort, exists := obj["port"]; exists {
		port, ok := rawPort.(float64)
		if !ok || port < 1 || port > 65535 || math.Trunc(port) != port {
			return &ValidationError{Field: "spec.parameters.replacement.port", Reason: "must be an integer between 1 and 65535"}
		}
	}
	return nil
}

// nodeAdditionNamePattern accepts RFC-1123 subdomain node names (the same
// shape kubelet registration requires), rejecting control characters up front.
var nodeAdditionNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// validateNodeAdditions pins the server-owned shape of an AddNodesRuntimeTarget
// payload: the only permitted parameter is "nodes", a bounded list of worker
// node identities. The client cannot author execution fields, roles outside
// "worker", or anything the planner did not ask for.
func validateNodeAdditions(parameters map[string]any) error {
	if len(parameters) != 1 {
		return &ValidationError{Field: "spec.parameters", Reason: "add-nodes intents accept only the nodes parameter"}
	}
	raw, ok := parameters["nodes"]
	if !ok {
		return &ValidationError{Field: "spec.parameters", Reason: "add-nodes intents require a nodes list"}
	}
	entries, ok := raw.([]any)
	if !ok || len(entries) == 0 {
		return &ValidationError{Field: "spec.parameters.nodes", Reason: "must be a non-empty list of node objects"}
	}
	if len(entries) > 100 {
		return &ValidationError{Field: "spec.parameters.nodes", Reason: "max 100 nodes per intent"}
	}
	seen := make(map[string]bool, len(entries))
	for index, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d]", index), Reason: "must be a node object"}
		}
		if len(object) < 2 || len(object) > 4 {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d]", index), Reason: "node objects accept only name, role, labels and taints"}
		}
		for key := range object {
			if key != "name" && key != "role" && key != "labels" && key != "taints" {
				return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d]", index), Reason: "node objects accept only name, role, labels and taints"}
			}
		}
		name, nameOK := object["name"].(string)
		role, roleOK := object["role"].(string)
		if !nameOK || !roleOK {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d]", index), Reason: "node name and role are required strings"}
		}
		if rawTaints, ok := object["taints"]; ok {
			taints, ok := rawTaints.([]any)
			if !ok || len(taints) > 16 {
				return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].taints", index), Reason: "must be an array with at most 16 taints"}
			}
			for taintIndex, rawTaint := range taints {
				taint, ok := rawTaint.(string)
				if !ok || !nodeTaintPattern.MatchString(taint) {
					return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].taints[%d]", index, taintIndex), Reason: "must use key=value:Effect with a supported effect"}
				}
			}
		}
		if rawLabels, ok := object["labels"]; ok {
			labels, ok := rawLabels.(map[string]any)
			if !ok || len(labels) > 16 {
				return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].labels", index), Reason: "must be an object with at most 16 labels"}
			}
			for key, rawValue := range labels {
				value, ok := rawValue.(string)
				if !ok || !validNodeLabelKey(key) || !validNodeLabelValue(value) {
					return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].labels[%s]", index, key), Reason: "invalid Kubernetes node label"}
				}
			}
		}
		if !nodeAdditionNamePattern.MatchString(name) || len(name) > 253 {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].name", index), Reason: "must be an RFC-1123 subdomain node name"}
		}
		if role != "worker" {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].role", index), Reason: "node add joins worker nodes only; control-plane lifecycle belongs to bootstrap or upgrade"}
		}
		if seen[name] {
			return &ValidationError{Field: fmt.Sprintf("spec.parameters.nodes[%d].name", index), Reason: "duplicate node name in the same intent"}
		}
		seen[name] = true
	}
	return nil
}

func normalizeCloudCoreEndpoint(raw string) (string, error) {
	if raw == "" || len(raw) > 512 || strings.ContainsAny(raw, "\x00\r\n\t") {
		return "", errors.New("must be a bounded absolute URL")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "wss") || u.Hostname() == "" {
		return "", errors.New("must use https or wss with a hostname")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("userinfo, query, and fragment are forbidden")
	}
	if port := u.Port(); port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return "", errors.New("port is invalid")
		}
	}
	return u.String(), nil
}

// ValidateWithScope adds tenant-scope validation to standard checks.
func (v *IntentValidator) ValidateWithScope(intent *RuntimeIntent, tenantID string) error {
	if err := v.Validate(intent); err != nil {
		return err
	}
	if tenantID == "" {
		return &ValidationError{Field: "tenantId", Reason: "required for scope validation"}
	}
	return nil
}
