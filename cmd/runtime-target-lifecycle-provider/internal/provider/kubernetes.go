package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/F31/hnb/cmd/runtime-target-lifecycle-provider/internal/provision"
)

const (
	kubernetesManagedByAnnotation = "hnb.io/managed-by"
	kubernetesProviderValue       = "hnb-kubernetes-lifecycle-provider"
	kubernetesTenantAnnotation    = "hnb.io/tenant-id"
	kubernetesTargetAnnotation    = "hnb.io/target-id"
	kubernetesOperationAnnotation = "hnb.io/operation-id"
	kubernetesFencingAnnotation   = "hnb.io/fencing-generation"
	kubernetesVersionAnnotation   = "hnb.io/desired-version"
	kubernetesStepAnnotation      = "hnb.io/step-id"
	kubernetesIdemAnnotation      = "hnb.io/idempotency-key"
	kubernetesAttemptAnnotation   = "hnb.io/execution-attempt-id"
	kubernetesActionAnnotation    = "hnb.io/action"
	// kubernetesEndpointAnnotation records the provisioned control-plane
	// endpoint so later actions (node add, upgrade) can recover it after a
	// provider restart without re-bootstrapping anything.
	kubernetesEndpointAnnotation = "hnb.io/control-plane-endpoint"
	// kubernetesKubeconfigRefAnnotation records where the admin kubeconfig was
	// stored so the provider can reopen the target record after a restart.
	kubernetesKubeconfigRefAnnotation = "hnb.io/kubeconfig-ref"
)

// KubernetesManager implements LifecycleManager for KubernetesRuntimeTarget
// lifecycle actions (5.5/5.6). It manages a namespace per target to track
// lifecycle state, using k8s annotations for fencing/fencing and idempotency.
type KubernetesManager struct {
	profile    Profile
	mu         sync.Mutex
	targets    map[string]targetRecord
	clientFunc func(kubeconfig []byte) (kubernetes.Interface, error)
	client     kubernetes.Interface
	cachedKube string
	now        func() time.Time
	// provisioner is used when create carries user-supplied SSH nodes; it
	// bootstraps a real control-plane/workers (CAPI-aligned), stores the
	// resulting kubeconfig, and registers the target. nil disables provisioning.
	provisioner interface {
		Provision(ctx context.Context, spec provision.ProvisionSpec) (provision.Result, error)
		AddNodes(ctx context.Context, spec provision.AddNodesSpec) (provision.AddNodesResult, error)
	}
	// kubeconfigLoader resolves a stored kubeconfig SecretReference back into
	// plaintext so the provider can persist/reopen the target record inside
	// the provisioned cluster. nil disables record persistence (tests).
	kubeconfigLoader func(ctx context.Context, tenantID string, ref provision.SecretReference) ([]byte, error)
}

// nodeRemover is the optional SSH capability required by node-manage remove.
// The provider remains usable with provisioners that only implement
// Provision/AddNodes; remove then fails closed with UNSUPPORTED_ACTION.
type nodeRemover interface {
	RemoveNode(ctx context.Context, spec provision.RemoveNodeSpec) (provision.RemoveNodeResult, error)
}

// NewKubernetesManager creates a manager that uses the resolved kubeconfig
// from SecretResolver to connect to the target Kubernetes cluster.
func NewKubernetesManager(profile Profile) *KubernetesManager {
	return &KubernetesManager{
		profile:    profile,
		targets:    make(map[string]targetRecord),
		clientFunc: realKubernetesClient,
		now:        time.Now,
	}
}

// NewKubernetesManagerWithProvisioner builds a manager that can self-provision
// clusters over user-supplied SSH nodes (create with sshSecretRef + nodes).
func NewKubernetesManagerWithProvisioner(profile Profile, provisioner interface {
	Provision(ctx context.Context, spec provision.ProvisionSpec) (provision.Result, error)
	AddNodes(ctx context.Context, spec provision.AddNodesSpec) (provision.AddNodesResult, error)
}) *KubernetesManager {
	m := NewKubernetesManager(profile)
	m.provisioner = provisioner
	return m
}

// NewKubernetesManagerWithProvisionerAndLoader additionally enables persisting
// the target record into the provisioned cluster (managed namespace), so a
// provider restart can recover the control-plane endpoint and kubeconfig
// reference for follow-up actions such as node add.
func NewKubernetesManagerWithProvisionerAndLoader(profile Profile, provisioner interface {
	Provision(ctx context.Context, spec provision.ProvisionSpec) (provision.Result, error)
	AddNodes(ctx context.Context, spec provision.AddNodesSpec) (provision.AddNodesResult, error)
}, loader func(ctx context.Context, tenantID string, ref provision.SecretReference) ([]byte, error)) *KubernetesManager {
	m := NewKubernetesManagerWithProvisioner(profile, provisioner)
	m.kubeconfigLoader = loader
	return m
}

// NewKubernetesManagerWithClient allows injecting a fake client for testing.
func NewKubernetesManagerWithClient(profile Profile, clientFunc func(kubeconfig []byte) (kubernetes.Interface, error)) *KubernetesManager {
	return &KubernetesManager{
		profile:    profile,
		targets:    make(map[string]targetRecord),
		clientFunc: clientFunc,
		now:        time.Now,
	}
}

// Apply implements LifecycleManager with real Kubernetes operations.
// For "create" (provision-and-register): creates a managed namespace.
// For "import" (register): validates connectivity without modifying resources.
// For "upgrade": validates the target and updates the managed version.
// For "unmanage": cleans up the managed namespace (not non-Operation-owned resources).
func (m *KubernetesManager) Apply(ctx context.Context, execution ExecutionContext, input LifecycleInput) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, targetError("apply lifecycle action", err)
	}

	if err := m.validateFencing(execution, input); err != nil {
		return Result{}, err
	}

	m.mu.Lock()
	record, ok := m.targets[input.TargetID]
	m.mu.Unlock()
	// Self-hosted provisioning has no kubeconfig before it boots the cluster, so
	// skip namespace-record recovery when bootstrapping over SSH.
	provisioningCreate := input.Action == "create" && input.SSHSecretRef != nil && m.provisioner != nil
	if !ok && input.Action != "import" && !provisioningCreate {
		loaded, found, err := m.loadRecordFromNamespace(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		if found {
			record, ok = loaded, true
		}
	}

	if ok {
		switch {
		case record.TenantID != execution.TenantID || record.TargetKind != input.TargetKind:
			return Result{}, fail(409, ErrorResourceConflict, false, "target management relation belongs to a different tenant or kind")
		case record.FencingGeneration > execution.FencingGeneration:
			return Result{}, fail(409, ErrorFenced, false, "target fencing generation %d is newer than request generation %d", record.FencingGeneration, execution.FencingGeneration)
		case record.FencingGeneration == execution.FencingGeneration:
			if record.StepID != execution.StepID || record.OperationID != execution.OperationID ||
				record.IdempotencyKey != execution.IdempotencyKey ||
				record.ExecutionAttemptID != execution.ExecutionAttemptID || record.Action != input.Action {
				return Result{}, fail(409, ErrorResourceConflict, false, "equal-generation lifecycle action is not an exact replay")
			}
			return Result{Outputs: copyMap(record.Outputs), Checkpoint: record.Checkpoint}, nil
		}
	}

	if input.Action == "unmanage" && (!ok || !record.Managed) {
		return Result{}, fail(409, ErrorResourceConflict, false, "target is not managed by this lifecycle provider")
	}

	managed := input.Action != "unmanage"

	var provisionOutputs map[string]string
	switch input.Action {
	case "create":
		// Self-hosted creation over user-supplied SSH nodes: bootstrap a real
		// control-plane/workers, store the kubeconfig, and register the target.
		// Without an SSH key the manager falls back to the legacy
		// "register an existing cluster" semantics.
		if input.SSHSecretRef != nil && m.provisioner != nil {
			outputs, err := m.provision(ctx, execution, input)
			if err != nil {
				return Result{}, err
			}
			provisionOutputs = outputs
		} else if err := m.provisionNamespace(ctx, execution, input); err != nil {
			return Result{}, err
		}
	case "import":
		if err := m.validateConnectivity(ctx, execution, input); err != nil {
			return Result{}, err
		}
	case "upgrade":
		if err := m.updateVersion(ctx, execution, input); err != nil {
			return Result{}, err
		}
	case "node-add":
		if m.provisioner == nil {
			return Result{}, fail(400, ErrorUnsupportedAction, false, "node add is not enabled for this provider build")
		}
		// Node addition inherits cluster identity; it does not change the version.
		input.DesiredVersion = record.DesiredVersion
		outputs, err := m.addNodes(ctx, execution, input, record)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "node-manage":
		action, _ := input.Parameters["action"].(string)
		switch strings.TrimSpace(action) {
		case "cordon", "uncordon":
			outputs, err := m.setNodeSchedulable(ctx, execution, input, strings.TrimSpace(action) == "cordon")
			if err != nil {
				return Result{}, err
			}
			provisionOutputs = outputs
		case "drain":
			outputs, err := m.drainNode(ctx, execution, input)
			if err != nil {
				return Result{}, err
			}
			provisionOutputs = outputs
		case "remove":
			outputs, err := m.removeNode(ctx, execution, input)
			if err != nil {
				return Result{}, err
			}
			provisionOutputs = outputs
		case "replace":
			outputs, err := m.replaceNode(ctx, execution, input, record)
			if err != nil {
				return Result{}, err
			}
			provisionOutputs = outputs
		default:
			return Result{}, fail(400, ErrorUnsupportedAction, false, "unsupported node manage action %q", action)
		}
	case "network-policy":
		outputs, err := m.applyNetworkPolicy(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "pvc-create":
		outputs, err := m.createPVC(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "pv-create", "pv-delete":
		outputs, err := m.managePersistentVolume(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "clusterwide-policy":
		outputs, err := m.manageClusterwidePolicy(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "storage-class":
		outputs, err := m.manageStorageClass(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "gateway":
		outputs, err := m.applyGateway(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "pvc-expand":
		outputs, err := m.expandPVC(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "snapshot-create", "snapshot-restore", "pvc-clone":
		outputs, err := m.manageVolumeSnapshot(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "snapshot-delete", "pvc-delete":
		outputs, err := m.manageStorageDelete(ctx, execution, input)
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "node-cordon", "node-uncordon":
		outputs, err := m.setNodeSchedulable(ctx, execution, input, input.Action == "node-cordon")
		if err != nil {
			return Result{}, err
		}
		provisionOutputs = outputs
	case "unmanage":
		if err := m.cleanupNamespace(ctx, execution, input); err != nil {
			return Result{}, err
		}
	default:
		return Result{}, fail(400, ErrorUnsupportedAction, false, "unsupported action %q", input.Action)
	}

	outputs := map[string]string{
		"targetId":        input.TargetID,
		"targetKind":      input.TargetKind,
		"action":          input.Action,
		"managed":         fmt.Sprintf("%t", managed),
		"observationKind": m.profile.ObservationKind,
	}
	for key, value := range provisionOutputs {
		outputs[key] = value
	}
	if len(input.Parameters) > 0 {
		if encoded, err := json.Marshal(input.Parameters); err == nil {
			outputs["parameters"] = string(encoded)
		}
	}
	if input.DesiredVersion != "" {
		outputs["desiredVersion"] = input.DesiredVersion
	}
	if input.Action == "upgrade" {
		outputs["upgradeMode"] = "metadata-only"
	}
	checkpoint := fmt.Sprintf("%s:%s:%d", input.TargetKind, input.TargetID, execution.FencingGeneration)

	m.mu.Lock()
	m.targets[input.TargetID] = targetRecord{
		TenantID: execution.TenantID, TargetID: input.TargetID, TargetKind: input.TargetKind,
		Action: input.Action, StepID: execution.StepID, OperationID: execution.OperationID,
		IdempotencyKey: execution.IdempotencyKey, ExecutionAttemptID: execution.ExecutionAttemptID,
		FencingGeneration: execution.FencingGeneration, Managed: managed, DesiredVersion: input.DesiredVersion,
		Outputs: outputs, Checkpoint: checkpoint,
	}
	m.mu.Unlock()

	return Result{Outputs: outputs, Checkpoint: checkpoint}, nil
}

func (m *KubernetesManager) validateFencing(execution ExecutionContext, input LifecycleInput) error {
	if input.FencingGeneration != execution.FencingGeneration {
		return fail(400, ErrorInvalidRequest, false, "inputs.fencingGeneration must match execution fencing_generation")
	}
	if execution.FencingGeneration <= 0 {
		return fail(400, ErrorInvalidRequest, false, "fencing_generation must be positive")
	}
	return nil
}

func (m *KubernetesManager) provision(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	spec, err := m.provisionSpec(execution, input)
	if err != nil {
		return nil, err
	}
	result, err := m.provisioner.Provision(ctx, spec)
	if err != nil {
		return nil, fail(500, ErrorTargetUnavailable, true, "provision cluster: %v", err)
	}
	outputs := map[string]string{
		"provisioned": "true",
		"nodeCount":   fmt.Sprintf("%d", result.NodeCount),
		"endpoint":    result.ControlPlaneEndpoint,
	}
	if ref := result.KubeconfigRef; ref.Provider != "" {
		encoded, _ := json.Marshal(map[string]string{
			"provider": ref.Provider, "scope": ref.Scope, "name": ref.Name, "version": ref.Version,
		})
		outputs["kubeconfigRef"] = string(encoded)
	}
	// Persist the target record inside the provisioned cluster so a provider
	// restart can recover the endpoint/kubeconfig reference for follow-up
	// actions (node add, upgrade) without re-bootstrapping anything.
	if m.kubeconfigLoader != nil {
		kubeconfig, err := m.kubeconfigLoader(ctx, execution.TenantID, result.KubeconfigRef)
		if err != nil {
			return nil, fail(500, ErrorTargetUnavailable, true, "resolve provisioned kubeconfig: %v", err)
		}
		client, err := m.clientFunc(kubeconfig)
		if err != nil {
			return nil, fail(500, ErrorTargetUnavailable, true, "open provisioned cluster: %v", err)
		}
		extra := map[string]string{kubernetesEndpointAnnotation: result.ControlPlaneEndpoint}
		if refJSON := outputs["kubeconfigRef"]; refJSON != "" {
			extra[kubernetesKubeconfigRefAnnotation] = refJSON
		}
		if err := m.writeTargetRecord(ctx, client, execution, input, extra); err != nil {
			return nil, fail(500, ErrorTargetUnavailable, true, "persist target record: %v", err)
		}
	}
	return outputs, nil
}

// provisionSpec translates the lifecycle input into the provisioner spec,
// parsing the user-supplied SSH node list from parameters.
func (m *KubernetesManager) provisionSpec(execution ExecutionContext, input LifecycleInput) (provision.ProvisionSpec, error) {
	if input.SSHSecretRef == nil {
		return provision.ProvisionSpec{}, fail(400, ErrorInvalidRequest, false, "sshSecretRef is required for provisioning")
	}
	nodes, err := parseNodes(input.Parameters)
	if err != nil {
		return provision.ProvisionSpec{}, fail(400, ErrorInvalidRequest, false, "parameters.nodes: %v", err)
	}
	if len(nodes) == 0 {
		return provision.ProvisionSpec{}, fail(400, ErrorInvalidRequest, false, "parameters.nodes requires at least one node")
	}
	return provision.ProvisionSpec{
		TenantID:             execution.TenantID,
		TargetID:             input.TargetID,
		DisplayName:          input.DisplayName,
		DesiredVersion:       input.DesiredVersion,
		PodCIDR:              parameterString(input.Parameters, "podCidr"),
		ServiceCIDR:          parameterString(input.Parameters, "serviceCidr"),
		ClusterDomain:        parameterString(input.Parameters, "clusterDomain"),
		NetworkPlugin:        parameterString(input.Parameters, "networkPlugin"),
		NetworkVersion:       parameterString(input.Parameters, "networkVersion"),
		ImageRepository:      parameterString(input.Parameters, "imageRepository"),
		SandboxImage:         parameterString(input.Parameters, "sandboxImage"),
		CNIImageRepository:   parameterString(input.Parameters, "cniImageRepository"),
		HelmChartRepository:  parameterString(input.Parameters, "helmChartRepository"),
		AdvertiseAddress:     parameterString(input.Parameters, "advertiseAddress"),
		ControlPlaneEndpoint: parameterString(input.Parameters, "controlPlaneEndpoint"),
		IdempotencyKey:       input.IdempotencyKey,
		Nodes:                nodes,
		SSHCredential: provision.SecretReference{
			Provider: input.SSHSecretRef.Provider,
			Scope:    input.SSHSecretRef.Scope,
			Name:     input.SSHSecretRef.Name,
			Version:  input.SSHSecretRef.Version,
		},
	}, nil
}

func parseNodes(params map[string]any) ([]provision.NodeSpec, error) {
	raw, ok := params["nodes"]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("must be an array of node objects")
	}
	nodes := make([]provision.NodeSpec, 0, len(list))
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("nodes[%d] must be an object", i)
		}
		node := provision.NodeSpec{
			ID:   stringValue(obj["id"]),
			Host: stringValue(obj["host"]),
			User: stringValue(obj["user"]),
			Role: provision.NodeRole(stringValue(obj["role"])),
		}
		if port, err := int64Value(obj["port"]); err == nil {
			node.Port = int(port)
		}
		if node.Host == "" || node.Role == "" {
			return nil, fmt.Errorf("nodes[%d] requires host and role", i)
		}
		if node.Role != provision.RoleControlPlane && node.Role != provision.RoleWorker {
			return nil, fmt.Errorf("nodes[%d].role must be control-plane or worker", i)
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func parameterString(params map[string]any, key string) string {
	raw, ok := params[key]
	if !ok || raw == nil {
		return ""
	}
	if text, ok := raw.(string); ok {
		return text
	}
	return fmt.Sprintf("%v", raw)
}

// addNodes joins new worker nodes to the provisioned cluster over SSH. The
// control-plane endpoint and desired version come from the durable target
// record (in-memory or namespace-recovered); the caller supplies only node
// identities plus the SSH credential scope.
func (m *KubernetesManager) addNodes(ctx context.Context, execution ExecutionContext, input LifecycleInput, record targetRecord) (map[string]string, error) {
	endpoint := record.Outputs["endpoint"]
	if endpoint == "" {
		return nil, fail(409, ErrorResourceConflict, false,
			"node add requires a toolkit-provisioned cluster with a recorded control-plane endpoint; imported clusters have no SSH bootstrap path")
	}
	desiredVersion := record.DesiredVersion
	if desiredVersion == "" {
		return nil, fail(409, ErrorResourceConflict, false, "node add requires the cluster's desired version to be recorded")
	}
	nodes, err := parseAddNodes(input.Parameters)
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "parameters.nodes: %v", err)
	}
	result, err := m.provisioner.AddNodes(ctx, provision.AddNodesSpec{
		TenantID:             execution.TenantID,
		TargetID:             input.TargetID,
		ControlPlaneEndpoint: endpoint,
		DesiredVersion:       desiredVersion,
		IdempotencyKey:       input.IdempotencyKey,
		Nodes:                nodes,
		SSHCredential: provision.SecretReference{
			Provider: input.SSHSecretRef.Provider,
			Scope:    input.SSHSecretRef.Scope,
			Name:     input.SSHSecretRef.Name,
			Version:  input.SSHSecretRef.Version,
		},
	})
	if err != nil {
		return nil, fail(500, ErrorTargetUnavailable, true, "add nodes: %v", err)
	}
	// Refresh the durable record (fencing + action) so a later restart sees
	// the node-add operation rather than the original create.
	if err := m.persistAfterNodeAdd(ctx, execution, input, record); err != nil {
		return nil, err
	}
	return map[string]string{
		"endpoint":           result.Endpoint,
		"kubeconfigRef":      record.Outputs["kubeconfigRef"],
		"nodeCount":          fmt.Sprintf("%d", result.Requested),
		"joinedCount":        fmt.Sprintf("%d", result.Joined),
		"alreadyJoinedCount": fmt.Sprintf("%d", result.AlreadyJoined),
	}, nil
}

// parseAddNodes translates the intent-owned node identities (name + worker
// role only) into SSH node specs: the name doubles as the SSH address and the
// kubelet node name. Execution fields cannot arrive through this path.
func parseAddNodes(params map[string]any) ([]provision.NodeSpec, error) {
	raw, ok := params["nodes"]
	if !ok || raw == nil {
		return nil, fmt.Errorf("nodes list is required")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("must be a non-empty array of node objects")
	}
	nodes := make([]provision.NodeSpec, 0, len(list))
	seen := make(map[string]bool, len(list))
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("nodes[%d] must be an object", i)
		}
		name, _ := obj["name"].(string)
		role, _ := obj["role"].(string)
		if name == "" || role != string(provision.RoleWorker) {
			return nil, fmt.Errorf("nodes[%d] requires a name and the worker role", i)
		}
		labels := map[string]string{}
		taints := []string{}
		if raw, ok := obj["taints"]; ok {
			rawTaints, ok := raw.([]any)
			if !ok || len(rawTaints) > 16 {
				return nil, fmt.Errorf("nodes[%d].taints must be an array", i)
			}
			for _, rawTaint := range rawTaints {
				taint, ok := rawTaint.(string)
				if !ok || taint == "" {
					return nil, fmt.Errorf("nodes[%d].taints entries must be strings", i)
				}
				taints = append(taints, taint)
			}
		}
		if raw, ok := obj["labels"]; ok {
			rawMap, ok := raw.(map[string]any)
			if !ok || len(rawMap) > 16 {
				return nil, fmt.Errorf("nodes[%d].labels must be an object", i)
			}
			for key, value := range rawMap {
				text, ok := value.(string)
				if !ok || text == "" {
					return nil, fmt.Errorf("nodes[%d].labels[%s] must be a non-empty string", i, key)
				}
				labels[key] = text
			}
		}
		if seen[name] {
			return nil, fmt.Errorf("nodes[%d]: duplicate node name %q", i, name)
		}
		seen[name] = true
		nodes = append(nodes, provision.NodeSpec{ID: name, Host: name, Role: provision.RoleWorker, Labels: labels, Taints: taints})
	}
	return nodes, nil
}

// persistAfterNodeAdd refreshes the managed-namespace record after a
// successful node add. Legacy records without a kubeconfig reference skip the
// bookkeeping rather than failing the completed join.
func (m *KubernetesManager) persistAfterNodeAdd(ctx context.Context, execution ExecutionContext, input LifecycleInput, record targetRecord) error {
	if m.kubeconfigLoader == nil {
		return nil
	}
	refJSON := record.Outputs["kubeconfigRef"]
	if refJSON == "" {
		return nil
	}
	var ref provision.SecretReference
	if err := json.Unmarshal([]byte(refJSON), &ref); err != nil {
		return nil
	}
	kubeconfig, err := m.kubeconfigLoader(ctx, execution.TenantID, ref)
	if err != nil {
		return fail(500, ErrorTargetUnavailable, true, "resolve stored kubeconfig: %v", err)
	}
	client, err := m.clientFunc(kubeconfig)
	if err != nil {
		return fail(500, ErrorTargetUnavailable, true, "open target cluster: %v", err)
	}
	extra := map[string]string{kubernetesKubeconfigRefAnnotation: refJSON}
	if endpoint := record.Outputs["endpoint"]; endpoint != "" {
		extra[kubernetesEndpointAnnotation] = endpoint
	}
	if err := m.writeTargetRecord(ctx, client, execution, input, extra); err != nil {
		return fail(500, ErrorTargetUnavailable, true, "persist target record: %v", err)
	}
	return nil
}

// writeTargetRecord creates or refreshes the managed-namespace record inside
// the target cluster, carrying the fencing/operation identity plus the extra
// annotations (endpoint, kubeconfig reference). Ownership is validated before
// any update so a foreign namespace is never rewritten.
func (m *KubernetesManager) writeTargetRecord(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput, extra map[string]string) error {
	namespaceName := "hnb-target-" + input.TargetID[:8]
	annotations := map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue,
		kubernetesTenantAnnotation:    execution.TenantID,
		kubernetesTargetAnnotation:    input.TargetID,
		kubernetesOperationAnnotation: execution.OperationID,
		kubernetesFencingAnnotation:   fmt.Sprintf("%d", execution.FencingGeneration),
		kubernetesStepAnnotation:      execution.StepID,
		kubernetesIdemAnnotation:      execution.IdempotencyKey,
		kubernetesAttemptAnnotation:   execution.ExecutionAttemptID,
		kubernetesActionAnnotation:    input.Action,
	}
	if input.DesiredVersion != "" {
		annotations[kubernetesVersionAnnotation] = input.DesiredVersion
	}
	mergeParameterAnnotations(annotations, input.Parameters)
	for key, value := range extra {
		annotations[key] = value
	}
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:        namespaceName,
			Annotations: annotations,
			Labels: map[string]string{
				"hnb.io/managed-by": kubernetesProviderValue,
				"hnb.io/target-id":  input.TargetID,
			},
		},
	}
	_, err := client.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err == nil {
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return targetError("create managed namespace", err)
	}
	existing, err := client.CoreV1().Namespaces().Get(ctx, namespaceName, metav1.GetOptions{})
	if err != nil {
		return targetError("get managed namespace", err)
	}
	ann := existing.GetAnnotations()
	if ann[kubernetesManagedByAnnotation] != kubernetesProviderValue ||
		ann[kubernetesTenantAnnotation] != execution.TenantID || ann[kubernetesTargetAnnotation] != input.TargetID {
		return fail(409, ErrorResourceConflict, false, "managed namespace belongs to a different target management relation")
	}
	// Follow-up actions keep carrying the durable identity annotations when
	// they do not restate them (for example the version on node add).
	if _, present := annotations[kubernetesVersionAnnotation]; !present && ann[kubernetesVersionAnnotation] != "" {
		annotations[kubernetesVersionAnnotation] = ann[kubernetesVersionAnnotation]
	}
	for _, key := range []string{kubernetesEndpointAnnotation, kubernetesKubeconfigRefAnnotation} {
		if _, present := annotations[key]; !present && ann[key] != "" {
			annotations[key] = ann[key]
		}
	}
	existing.SetAnnotations(annotations)
	if _, err := client.CoreV1().Namespaces().Update(ctx, existing, metav1.UpdateOptions{}); err != nil {
		return targetError("update managed namespace", err)
	}
	return nil
}

func stringValue(v any) string {
	if text, ok := v.(string); ok {
		return text
	}
	return ""
}

func int64Value(v any) (int64, error) {
	switch typed := v.(type) {
	case float64:
		return int64(typed), nil
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	case string:
		return strconv.ParseInt(typed, 10, 64)
	}
	return 0, fmt.Errorf("not an integer")
}

func (m *KubernetesManager) provisionNamespace(ctx context.Context, execution ExecutionContext, input LifecycleInput) error {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return err
	}
	namespaceName := "hnb-target-" + input.TargetID[:8]
	annotations := map[string]string{
		kubernetesManagedByAnnotation: kubernetesProviderValue,
		kubernetesTenantAnnotation:    execution.TenantID,
		kubernetesTargetAnnotation:    input.TargetID,
		kubernetesOperationAnnotation: execution.OperationID,
		kubernetesFencingAnnotation:   fmt.Sprintf("%d", execution.FencingGeneration),
		kubernetesVersionAnnotation:   input.DesiredVersion,
		kubernetesStepAnnotation:      execution.StepID,
		kubernetesIdemAnnotation:      execution.IdempotencyKey,
		kubernetesAttemptAnnotation:   execution.ExecutionAttemptID,
		kubernetesActionAnnotation:    input.Action,
	}
	mergeParameterAnnotations(annotations, input.Parameters)
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:        namespaceName,
			Annotations: annotations,
			Labels: map[string]string{
				"hnb.io/managed-by": kubernetesProviderValue,
				"hnb.io/target-id":  input.TargetID,
			},
		},
	}
	_, err = client.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		return targetError("create managed namespace", err)
	}
	return nil
}

func (m *KubernetesManager) setNodeSchedulable(ctx context.Context, execution ExecutionContext, input LifecycleInput, unschedulable bool) (map[string]string, error) {
	nodeName, _ := input.Parameters["nodeName"].(string)
	nodeName = strings.TrimSpace(nodeName)
	if nodeName == "" || len(nodeName) > 253 {
		return nil, fail(400, ErrorInvalidRequest, false, "nodeName is required for node cordon action")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get node for cordon action", err)
	}
	before := node.Spec.Unschedulable
	if node.Spec.Unschedulable != unschedulable {
		node.Spec.Unschedulable = unschedulable
		if _, err := client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{}); err != nil {
			return nil, targetError("update node schedulability", err)
		}
	}
	return map[string]string{"nodeName": nodeName, "unschedulable": fmt.Sprintf("%t", unschedulable), "changed": fmt.Sprintf("%t", before != unschedulable)}, nil
}

// drainNode cordons a node and evicts every non-DaemonSet, non-static pod
// through the policy/v1 eviction API. It is deliberately fail-closed: an
// unmanaged pod, a local-storage pod, or a PodDisruptionBudget rejection
// aborts the drain and restores the node's prior schedulability when this
// operation performed the cordon. Successful evictions are waited on so the
// Operation does not report completion while pods are still terminating.
func (m *KubernetesManager) drainNode(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	nodeName, _ := input.Parameters["nodeName"].(string)
	nodeName = strings.TrimSpace(nodeName)
	if nodeName == "" || len(nodeName) > 253 {
		return nil, fail(400, ErrorInvalidRequest, false, "nodeName is required for node drain action")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get node for drain action", err)
	}
	performedCordon := !node.Spec.Unschedulable
	if performedCordon {
		node.Spec.Unschedulable = true
		if _, err := client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{}); err != nil {
			return nil, targetError("cordon node for drain action", err)
		}
	}
	restoreSchedulable := func() {
		if !performedCordon {
			return
		}
		latest, getErr := client.CoreV1().Nodes().Get(context.Background(), nodeName, metav1.GetOptions{})
		if getErr != nil {
			return
		}
		if latest.Spec.Unschedulable {
			latest.Spec.Unschedulable = false
			_, _ = client.CoreV1().Nodes().Update(context.Background(), latest, metav1.UpdateOptions{})
		}
	}
	abort := func(code ErrorCode, retryable bool, format string, args ...any) (map[string]string, error) {
		restoreSchedulable()
		return nil, fail(409, code, retryable, format, args...)
	}

	pods, err := client.CoreV1().Pods("").List(ctx, metav1.ListOptions{FieldSelector: "spec.nodeName=" + nodeName})
	if err != nil {
		restoreSchedulable()
		return nil, targetError("list pods for drain action", err)
	}
	type evictionTarget struct {
		namespace string
		name      string
	}
	evictions := make([]evictionTarget, 0, len(pods.Items))
	skipped := 0
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Spec.NodeName != nodeName || pod.DeletionTimestamp != nil {
			continue
		}
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if isMirrorOrStaticPod(pod) || isDaemonSetPod(pod) {
			skipped++
			continue
		}
		controller := metav1.GetControllerOf(pod)
		if controller == nil {
			return abort(ErrorResourceConflict, false, "drain refused: pod %s/%s has no controller; use an explicit workload migration first", pod.Namespace, pod.Name)
		}
		if podHasLocalStorage(pod) {
			return abort(ErrorResourceConflict, false, "drain refused: pod %s/%s uses emptyDir or hostPath storage; migrate its data first", pod.Namespace, pod.Name)
		}
		evictions = append(evictions, evictionTarget{namespace: pod.Namespace, name: pod.Name})
	}
	evictedNames := make([]string, 0, len(evictions))
	for _, target := range evictions {
		eviction := &policyv1.Eviction{ObjectMeta: metav1.ObjectMeta{Name: target.name, Namespace: target.namespace}}
		if err := client.PolicyV1().Evictions(target.namespace).Evict(ctx, eviction); err != nil {
			if apierrors.IsTooManyRequests(err) {
				return abort(ErrorTargetUnavailable, true, "drain blocked by PodDisruptionBudget for pod %s/%s: %v", target.namespace, target.name, err)
			}
			return abort(ErrorTargetUnavailable, true, "evict pod %s/%s: %v", target.namespace, target.name, err)
		}
		evictedNames = append(evictedNames, target.namespace+"/"+target.name)
	}

	deadline := time.Now().Add(2 * time.Minute)
	for len(evictedNames) > 0 {
		if err := ctx.Err(); err != nil {
			restoreSchedulable()
			return nil, targetError("wait for drain evictions", err)
		}
		remaining := evictedNames[:0]
		for _, name := range evictedNames {
			parts := strings.SplitN(name, "/", 2)
			if len(parts) != 2 {
				continue
			}
			_, getErr := client.CoreV1().Pods(parts[0]).Get(ctx, parts[1], metav1.GetOptions{})
			if apierrors.IsNotFound(getErr) {
				continue
			}
			if getErr != nil {
				restoreSchedulable()
				return nil, targetError("wait for pod termination", getErr)
			}
			remaining = append(remaining, name)
		}
		evictedNames = remaining
		if len(evictedNames) == 0 {
			break
		}
		if time.Now().After(deadline) {
			return abort(ErrorTargetUnavailable, true, "drain timed out waiting for %d pod(s) to terminate", len(evictedNames))
		}
		select {
		case <-ctx.Done():
			restoreSchedulable()
			return nil, targetError("wait for drain evictions", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}

	return map[string]string{
		"nodeName":      nodeName,
		"unschedulable": "true",
		"changed":       fmt.Sprintf("%t", performedCordon),
		"evictedPods":   fmt.Sprintf("%d", len(evictions)),
		"skippedPods":   fmt.Sprintf("%d", skipped),
		"drainComplete": "true",
	}, nil
}

type replacementNode struct {
	Name string
	User string
	Port int
}

func parseReplacement(parameters map[string]any) (replacementNode, error) {
	raw, ok := parameters["replacement"].(map[string]any)
	if !ok {
		return replacementNode{}, fmt.Errorf("must be an object with name, user, and port")
	}
	for key := range raw {
		if key != "name" && key != "user" && key != "port" {
			return replacementNode{}, fmt.Errorf("unsupported field %q", key)
		}
	}
	name := strings.TrimSpace(stringValue(raw["name"]))
	if name == "" || len(name) > 253 {
		return replacementNode{}, fmt.Errorf("name is required and must be at most 253 characters")
	}
	user := strings.TrimSpace(stringValue(raw["user"]))
	if user == "" {
		user = "root"
	}
	port := 22
	if rawPort, exists := raw["port"]; exists {
		parsed, err := int64Value(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			return replacementNode{}, fmt.Errorf("port must be between 1 and 65535")
		}
		port = int(parsed)
	}
	return replacementNode{Name: name, User: user, Port: port}, nil
}

// replaceNode adds a replacement worker first and only removes the old node
// after the replacement has passed readiness acceptance. If addition fails the
// old node is untouched. If removal fails the new node remains and the old node
// is not deleted, leaving a recoverable partial state for a retry.
func (m *KubernetesManager) replaceNode(ctx context.Context, execution ExecutionContext, input LifecycleInput, record targetRecord) (map[string]string, error) {
	oldName, _ := input.Parameters["nodeName"].(string)
	oldName = strings.TrimSpace(oldName)
	oldUID, _ := input.Parameters["nodeUID"].(string)
	oldUID = strings.TrimSpace(oldUID)
	if oldName == "" || oldUID == "" {
		return nil, fail(400, ErrorInvalidRequest, false, "nodeName and nodeUID are required for node replace")
	}
	replacement, err := parseReplacement(input.Parameters)
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "parameters.replacement: %v", err)
	}
	if replacement.Name == oldName {
		return nil, fail(400, ErrorInvalidRequest, false, "replacement node must differ from the old node")
	}
	if input.SSHSecretRef == nil {
		return nil, fail(400, ErrorInvalidRequest, false, "sshSecretRef is required for node replace")
	}
	if record.Outputs["endpoint"] == "" || record.DesiredVersion == "" {
		return nil, fail(409, ErrorResourceConflict, false, "node replace requires a toolkit-provisioned target with recorded endpoint and desired version")
	}
	if m.provisioner == nil {
		return nil, fail(400, ErrorUnsupportedAction, false, "node replace is not enabled for this provider build")
	}
	if _, ok := m.provisioner.(nodeRemover); !ok {
		return nil, fail(400, ErrorUnsupportedAction, false, "node replace requires SSH removal capability")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	// Preflight the old node before changing the cluster. This prevents joining
	// a replacement for a node that is not actually ready to be removed.
	if _, err := m.validateNodeRemoval(ctx, client, oldName, oldUID); err != nil {
		return nil, err
	}
	if _, err := client.CoreV1().Nodes().Get(ctx, replacement.Name, metav1.GetOptions{}); err == nil {
		return nil, fail(409, ErrorResourceConflict, false, "replacement node %q already exists", replacement.Name)
	} else if !apierrors.IsNotFound(err) {
		return nil, targetError("check replacement node", err)
	}
	addResult, err := m.provisioner.AddNodes(ctx, provision.AddNodesSpec{
		TenantID: execution.TenantID, TargetID: input.TargetID,
		ControlPlaneEndpoint: record.Outputs["endpoint"], DesiredVersion: record.DesiredVersion,
		IdempotencyKey: input.IdempotencyKey,
		Nodes:          []provision.NodeSpec{{ID: replacement.Name, Host: replacement.Name, Port: replacement.Port, User: replacement.User, Role: provision.RoleWorker}},
		SSHCredential: provision.SecretReference{
			Provider: input.SSHSecretRef.Provider, Scope: input.SSHSecretRef.Scope,
			Name: input.SSHSecretRef.Name, Version: input.SSHSecretRef.Version,
		},
	})
	if err != nil {
		return nil, fail(409, ErrorTargetUnavailable, true, "join replacement node: %v", err)
	}
	outputs, err := m.removeNode(ctx, execution, input)
	if err != nil {
		return nil, fail(409, ErrorTargetUnavailable, true, "replacement %s joined but old node removal failed; old node was not deleted: %v", replacement.Name, err)
	}
	outputs["replacementName"] = replacement.Name
	outputs["replacementJoined"] = fmt.Sprintf("%d", addResult.Joined+addResult.AlreadyJoined)
	return outputs, nil
}

// validateNodeRemoval is shared by remove and replace so a replacement is
// never joined for a node that still has workloads.
func (m *KubernetesManager) validateNodeRemoval(ctx context.Context, client kubernetes.Interface, nodeName, nodeUID string) (*corev1.Node, error) {
	node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get node for removal", err)
	}
	if string(node.UID) != nodeUID {
		return nil, fail(409, ErrorResourceConflict, false, "node UID changed; refusing to remove a different node with the same name")
	}
	if !node.Spec.Unschedulable {
		return nil, fail(409, ErrorResourceConflict, false, "node must be cordoned and drained before removal")
	}
	pods, err := client.CoreV1().Pods("").List(ctx, metav1.ListOptions{FieldSelector: "spec.nodeName=" + nodeName})
	if err != nil {
		return nil, targetError("list pods for removal", err)
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Spec.NodeName != nodeName || pod.DeletionTimestamp != nil {
			continue
		}
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if isMirrorOrStaticPod(pod) || isDaemonSetPod(pod) {
			continue
		}
		return nil, fail(409, ErrorResourceConflict, false, "node removal requires a completed drain; pod %s/%s is still present", pod.Namespace, pod.Name)
	}
	return node, nil
}

// removeNode is the destructive half of node replacement. It requires an
// explicit drained/cordoned node, a matching Node UID, and an SSH credential.
// SSH reset happens before the Node object is deleted; if SSH fails nothing is
// deleted. A node that re-registers after reset is reported as a failed
// half-delete instead of being silently accepted.
func (m *KubernetesManager) removeNode(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	nodeName, _ := input.Parameters["nodeName"].(string)
	nodeName = strings.TrimSpace(nodeName)
	nodeUID, _ := input.Parameters["nodeUID"].(string)
	nodeUID = strings.TrimSpace(nodeUID)
	if nodeName == "" || len(nodeName) > 253 {
		return nil, fail(400, ErrorInvalidRequest, false, "nodeName is required for node remove action")
	}
	if nodeUID == "" || len(nodeUID) > 128 {
		return nil, fail(400, ErrorInvalidRequest, false, "nodeUID is required for node remove action")
	}
	if input.SSHSecretRef == nil {
		return nil, fail(400, ErrorInvalidRequest, false, "sshSecretRef is required for node remove action")
	}
	remover, ok := m.provisioner.(nodeRemover)
	if !ok {
		return nil, fail(400, ErrorUnsupportedAction, false, "node remove is not enabled for this provider build")
	}
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	node, err := m.validateNodeRemoval(ctx, client, nodeName, nodeUID)
	if err != nil {
		return nil, err
	}
	if _, err := remover.RemoveNode(ctx, provision.RemoveNodeSpec{
		TenantID: execution.TenantID, TargetID: input.TargetID, NodeName: nodeName,
		IdempotencyKey: input.IdempotencyKey,
		SSHCredential: provision.SecretReference{
			Provider: input.SSHSecretRef.Provider, Scope: input.SSHSecretRef.Scope,
			Name: input.SSHSecretRef.Name, Version: input.SSHSecretRef.Version,
		},
	}); err != nil {
		return nil, fail(409, ErrorTargetUnavailable, true, "reset node over SSH: %v", err)
	}
	if err := client.CoreV1().Nodes().Delete(ctx, nodeName, metav1.DeleteOptions{
		Preconditions: &metav1.Preconditions{UID: &node.UID},
	}); err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("delete reset node", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		latest, getErr := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
		if apierrors.IsNotFound(getErr) {
			break
		}
		if getErr != nil {
			return nil, targetError("wait for node removal", getErr)
		}
		if latest.UID != node.UID {
			return nil, fail(409, ErrorTargetUnavailable, false, "node re-registered after SSH reset; kubelet removal was not durable")
		}
		if time.Now().After(deadline) {
			return nil, fail(409, ErrorTargetUnavailable, true, "timed out waiting for node removal")
		}
		select {
		case <-ctx.Done():
			return nil, targetError("wait for node removal", ctx.Err())
		case <-time.After(time.Second):
		}
	}
	return map[string]string{
		"nodeName":    nodeName,
		"nodeUID":     nodeUID,
		"removed":     "true",
		"removalMode": "ssh-reset-and-node-delete",
	}, nil
}

func isMirrorOrStaticPod(pod *corev1.Pod) bool {
	if pod.Annotations["kubernetes.io/config.mirror"] != "" {
		return true
	}
	if pod.Annotations["kubernetes.io/config.source"] == "file" || pod.Annotations["kubernetes.io/config.source"] == "http" {
		return true
	}
	for _, owner := range pod.OwnerReferences {
		if owner.Kind == "Node" {
			return true
		}
	}
	return false
}

func isDaemonSetPod(pod *corev1.Pod) bool {
	controller := metav1.GetControllerOf(pod)
	return controller != nil && controller.Kind == "DaemonSet"
}

func podHasLocalStorage(pod *corev1.Pod) bool {
	for _, volume := range pod.Spec.Volumes {
		if volume.EmptyDir != nil || volume.HostPath != nil {
			return true
		}
	}
	return false
}

func (m *KubernetesManager) validateConnectivity(ctx context.Context, execution ExecutionContext, input LifecycleInput) error {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return err
	}
	_, err = client.Discovery().ServerVersion()
	if err != nil {
		return targetError("validate kubernetes connectivity", err)
	}
	return nil
}

func (m *KubernetesManager) updateVersion(ctx context.Context, execution ExecutionContext, input LifecycleInput) error {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return err
	}
	namespaceName := "hnb-target-" + input.TargetID[:8]
	existing, err := client.CoreV1().Namespaces().Get(ctx, namespaceName, metav1.GetOptions{})
	if err != nil {
		return targetError("get managed namespace", err)
	}
	ann := existing.GetAnnotations()
	if ann == nil {
		ann = make(map[string]string)
	}
	if ann[kubernetesManagedByAnnotation] != kubernetesProviderValue {
		return fail(409, ErrorResourceConflict, false, "namespace is not managed by this provider")
	}
	if ann[kubernetesTenantAnnotation] != execution.TenantID {
		return fail(409, ErrorResourceConflict, false, "namespace belongs to a different tenant")
	}
	ann[kubernetesVersionAnnotation] = input.DesiredVersion
	ann[kubernetesFencingAnnotation] = fmt.Sprintf("%d", execution.FencingGeneration)
	ann[kubernetesOperationAnnotation] = execution.OperationID
	ann[kubernetesStepAnnotation] = execution.StepID
	ann[kubernetesIdemAnnotation] = execution.IdempotencyKey
	ann[kubernetesAttemptAnnotation] = execution.ExecutionAttemptID
	ann[kubernetesActionAnnotation] = input.Action
	mergeParameterAnnotations(ann, input.Parameters)
	existing.SetAnnotations(ann)
	_, err = client.CoreV1().Namespaces().Update(ctx, existing, metav1.UpdateOptions{})
	if err != nil {
		return targetError("update managed namespace", err)
	}
	return nil
}

func (m *KubernetesManager) loadRecordFromNamespace(ctx context.Context, execution ExecutionContext, input LifecycleInput) (targetRecord, bool, error) {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return targetRecord{}, false, err
	}
	ns, err := client.CoreV1().Namespaces().Get(ctx, "hnb-target-"+input.TargetID[:8], metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return targetRecord{}, false, nil
	}
	if err != nil {
		return targetRecord{}, false, targetError("get managed namespace", err)
	}
	ann := ns.GetAnnotations()
	if ann[kubernetesManagedByAnnotation] != kubernetesProviderValue {
		return targetRecord{}, false, nil
	}
	if ann[kubernetesTenantAnnotation] != execution.TenantID || ann[kubernetesTargetAnnotation] != input.TargetID {
		return targetRecord{}, false, fail(409, ErrorResourceConflict, false, "namespace belongs to a different target management relation")
	}
	var generation int64
	if _, err := fmt.Sscanf(ann[kubernetesFencingAnnotation], "%d", &generation); err != nil || generation <= 0 {
		return targetRecord{}, false, fail(409, ErrorResourceConflict, false, "managed namespace has invalid fencing generation")
	}
	managed := ann[kubernetesActionAnnotation] != "unmanage"
	outputs := map[string]string{
		"targetId":        input.TargetID,
		"targetKind":      input.TargetKind,
		"action":          ann[kubernetesActionAnnotation],
		"managed":         fmt.Sprintf("%t", managed),
		"observationKind": m.profile.ObservationKind,
	}
	if ann[kubernetesVersionAnnotation] != "" {
		outputs["desiredVersion"] = ann[kubernetesVersionAnnotation]
	}
	if ann[kubernetesEndpointAnnotation] != "" {
		outputs["endpoint"] = ann[kubernetesEndpointAnnotation]
	}
	if ann[kubernetesKubeconfigRefAnnotation] != "" {
		outputs["kubeconfigRef"] = ann[kubernetesKubeconfigRefAnnotation]
	}
	return targetRecord{
		TenantID: execution.TenantID, TargetID: input.TargetID, TargetKind: input.TargetKind,
		Action: ann[kubernetesActionAnnotation], StepID: ann[kubernetesStepAnnotation], OperationID: ann[kubernetesOperationAnnotation],
		IdempotencyKey: ann[kubernetesIdemAnnotation], ExecutionAttemptID: ann[kubernetesAttemptAnnotation],
		FencingGeneration: generation, Managed: managed, DesiredVersion: ann[kubernetesVersionAnnotation],
		Outputs: outputs, Checkpoint: fmt.Sprintf("%s:%s:%d", input.TargetKind, input.TargetID, generation),
	}, true, nil
}

func mergeParameterAnnotations(annotations map[string]string, params map[string]any) {
	for key, value := range params {
		name := strings.TrimSpace(key)
		if name == "" || value == nil || len(name) > 50 {
			continue
		}
		annotations["hnb.io/parameter."+name] = fmt.Sprintf("%v", value)
	}
}

func (m *KubernetesManager) cleanupNamespace(ctx context.Context, execution ExecutionContext, input LifecycleInput) error {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return err
	}
	namespaceName := "hnb-target-" + input.TargetID[:8]
	existing, err := client.CoreV1().Namespaces().Get(ctx, namespaceName, metav1.GetOptions{})
	if err != nil {
		return targetError("get managed namespace", err)
	}
	ann := existing.GetAnnotations()
	if ann[kubernetesManagedByAnnotation] != kubernetesProviderValue {
		return fail(409, ErrorResourceConflict, false, "namespace is not managed by this provider")
	}
	if ann[kubernetesTenantAnnotation] != execution.TenantID {
		return fail(409, ErrorResourceConflict, false, "namespace belongs to a different tenant")
	}
	err = client.CoreV1().Namespaces().Delete(ctx, namespaceName, metav1.DeleteOptions{})
	if err != nil {
		return targetError("delete managed namespace", err)
	}
	return nil
}

func (m *KubernetesManager) k8sClient(ctx context.Context, execution ExecutionContext, _ LifecycleInput) (kubernetes.Interface, error) {
	kubeconfig, ok := execution.Inputs["_resolvedSecretContent"].(string)
	if !ok || kubeconfig == "" {
		return nil, fail(400, ErrorInvalidRequest, false, "resolved kubeconfig is required for kubernetes lifecycle actions")
	}
	if m.client != nil && m.cachedKube == kubeconfig {
		return m.client, nil
	}
	client, err := m.clientFunc([]byte(kubeconfig))
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "invalid kubeconfig: %v", err)
	}
	m.client = client
	m.cachedKube = kubeconfig
	return client, nil
}

func (m *KubernetesManager) HealthCheck(ctx context.Context) error {
	return nil
}
