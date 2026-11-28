package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const ContractVersion = "2.0.0"
const ExecuteBodyLimit = 64 << 10

type Config struct {
	ProviderID string
	TargetID   string
}

type Executor struct {
	config Config
	kube   kubernetes.Interface
}

func NewExecutor(config Config, kube kubernetes.Interface) (*Executor, error) {
	if config.ProviderID == "" || config.TargetID == "" || kube == nil {
		return nil, errors.New("provider id, target id, and Kubernetes client are required")
	}
	return &Executor{config: config, kube: kube}, nil
}

type resourceEvidence struct {
	Name             string `json:"name"`
	Namespace        string `json:"namespace,omitempty"`
	UID              string `json:"uid"`
	ResourceVersion  string `json:"resourceVersion"`
	ReclaimPolicy    string `json:"reclaimPolicy,omitempty"`
	Phase            string `json:"phase,omitempty"`
	DeletionObserved bool   `json:"deletionObserved,omitempty"`
}

type WorkflowInput struct {
	SchemaVersion                  string           `json:"schemaVersion"`
	Workflow                       string           `json:"workflow"`
	VolumeID                       string           `json:"volumeId"`
	TargetID                       string           `json:"targetId"`
	TargetProjectionVersion        int64            `json:"targetProjectionVersion"`
	PersistentVolume               resourceEvidence `json:"persistentVolume"`
	PersistentVolumeClaim          resourceEvidence `json:"persistentVolumeClaim"`
	PodDependencies                []string         `json:"podDependencies"`
	StatefulSetDependencies        []string         `json:"statefulSetDependencies"`
	ApprovalPolicy                 string           `json:"approvalPolicy"`
	ProviderConformanceEvidenceRef string           `json:"providerConformanceEvidenceRef"`
	IdempotencyKey                 string           `json:"idempotencyKey"`
	FencingGeneration              int64            `json:"fencingGeneration"`
}

type Result struct {
	State             string         `json:"state"`
	VolumeID          string         `json:"volumeId"`
	ProviderID        string         `json:"providerId"`
	OperationID       string         `json:"operationId"`
	StepID            string         `json:"stepId"`
	IdempotencyKey    string         `json:"idempotencyKey"`
	FencingGeneration int64          `json:"fencingGeneration"`
	RecordedAt        string         `json:"recordedAt"`
	ManualRelease     *ManualRelease `json:"manualRelease,omitempty"`
}

type ManualRelease struct {
	Reason       string `json:"reason"`
	DataRetained bool   `json:"dataRetained"`
}

type execution struct {
	StepID             string          `json:"step_id"`
	OperationID        string          `json:"operation_id"`
	ProviderID         string          `json:"provider_id"`
	ProviderVersion    string          `json:"provider_version"`
	ProviderDigest     string          `json:"provider_digest"`
	ProtocolVersion    string          `json:"provider_protocol_version"`
	Inputs             json.RawMessage `json:"inputs"`
	IdempotencyKey     string          `json:"idempotency_key"`
	ExecutionAttemptID string          `json:"execution_attempt_id"`
	FencingGeneration  string          `json:"fencing_generation"`
}

type executeRequest struct {
	SchemaVersion string    `json:"schemaVersion"`
	Execution     execution `json:"execution"`
}

type executeResponse struct {
	SchemaVersion           string            `json:"schemaVersion"`
	Status                  string            `json:"status"`
	ExecutionAttemptID      string            `json:"executionAttemptId"`
	IdempotencyKey          string            `json:"idempotencyKey"`
	FencingGeneration       string            `json:"fencingGeneration"`
	ProviderVersion         string            `json:"providerVersion"`
	ProviderDigest          string            `json:"providerDigest"`
	ProviderProtocolVersion string            `json:"providerProtocolVersion"`
	Outputs                 map[string]string `json:"outputs,omitempty"`
	Error                   string            `json:"error,omitempty"`
	ErrorCode               string            `json:"errorCode,omitempty"`
	Retryable               *bool             `json:"retryable,omitempty"`
}

func (e *Executor) Execute(ctx context.Context, stepID, operationID, idempotencyKey string, generation int64, input WorkflowInput) (Result, error) {
	if err := validateInput(e.config, input, idempotencyKey, generation); err != nil {
		return Result{}, err
	}
	if input.Workflow == "sanitize" {
		return Result{}, &StatusError{Code: "UNSUPPORTED_ACTION", Message: "sanitize requires a storage backend that can prove data destruction; this provider only performs manual release", Retryable: false, Status: http.StatusConflict}
	}
	pv, err := e.kube.CoreV1().PersistentVolumes().Get(ctx, input.PersistentVolume.Name, metav1.GetOptions{})
	if err != nil {
		return Result{}, &StatusError{Code: "RESOURCE_NOT_FOUND", Message: "persistent volume is unavailable", Retryable: true, Status: http.StatusBadGateway}
	}
	if string(pv.UID) != input.PersistentVolume.UID || pv.ResourceVersion != input.PersistentVolume.ResourceVersion {
		return Result{}, &StatusError{Code: "STALE", Message: "persistent volume identity changed", Retryable: false, Status: http.StatusConflict}
	}
	if pv.Spec.PersistentVolumeReclaimPolicy != corev1.PersistentVolumeReclaimRetain || pv.Status.Phase != corev1.VolumeReleased {
		return Result{}, &StatusError{Code: "RESOURCE_CONFLICT", Message: "persistent volume must be Released with Retain", Retryable: false, Status: http.StatusConflict}
	}
	if pv.Spec.ClaimRef != nil {
		pv = pv.DeepCopy()
		pv.Spec.ClaimRef = nil
		updated, err := e.kube.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{})
		if err != nil {
			return Result{}, &StatusError{Code: "PROVIDER_ERROR", Message: "remove stale claimRef failed", Retryable: true, Status: http.StatusBadGateway}
		}
		if updated.Spec.ClaimRef != nil {
			return Result{}, &StatusError{Code: "PROVIDER_ERROR", Message: "claimRef is still present", Retryable: false, Status: http.StatusBadGateway}
		}
	} else if pv.Status.Phase == corev1.VolumeBound {
		return Result{}, &StatusError{Code: "RESOURCE_CONFLICT", Message: "persistent volume is still bound", Retryable: false, Status: http.StatusConflict}
	}
	return Result{State: "ManualReleaseRequired", VolumeID: input.VolumeID, ProviderID: e.config.ProviderID,
		OperationID: operationID, StepID: stepID, IdempotencyKey: idempotencyKey, FencingGeneration: generation,
		RecordedAt:    time.Now().UTC().Format(time.RFC3339),
		ManualRelease: &ManualRelease{Reason: "data retained; manual release clears the stale claimRef only", DataRetained: true}}, nil
}

func validateInput(config Config, input WorkflowInput, idempotencyKey string, generation int64) error {
	invalid := func(message string) error {
		return &StatusError{Code: "INVALID_REQUEST", Message: message, Retryable: false, Status: http.StatusBadRequest}
	}
	if input.SchemaVersion != "1.0.0" || (input.Workflow != "sanitize" && input.Workflow != "manualRelease") {
		return invalid("unsupported workflow contract")
	}
	if input.TargetID != config.TargetID || input.TargetProjectionVersion < 1 || input.FencingGeneration != generation || input.IdempotencyKey != idempotencyKey {
		return invalid("target, generation or idempotency key mismatch")
	}
	if input.VolumeID == "" || input.PersistentVolume.Name == "" || input.PersistentVolume.UID == "" || input.PersistentVolume.ResourceVersion == "" {
		return invalid("volume identity is incomplete")
	}
	if input.PersistentVolumeClaim.Namespace == "" || !input.PersistentVolumeClaim.DeletionObserved {
		return invalid("persistent volume claim deletion must be observed")
	}
	if len(input.PodDependencies) != 0 || len(input.StatefulSetDependencies) != 0 {
		return invalid("active dependencies prohibit retained-volume release")
	}
	if input.ApprovalPolicy != "explicit-operation-approval" || input.ProviderConformanceEvidenceRef == "" {
		return invalid("approval policy and conformance evidence are required")
	}
	return nil
}

func (e *Executor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "providerId": e.config.ProviderID, "contractVersion": ContractVersion})
	})
	mux.HandleFunc("POST /v2/steps:execute", e.handleExecute)
	return mux
}

func (e *Executor) handleExecute(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, ExecuteBodyLimit)
	var request executeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeFailure(w, http.StatusBadRequest, request.Execution, "invalid request")
		return
	}
	if request.SchemaVersion != ContractVersion || request.Execution.ProviderID != e.config.ProviderID || request.Execution.ProtocolVersion != ContractVersion {
		writeFailure(w, http.StatusBadRequest, request.Execution, "provider contract mismatch")
		return
	}
	generation, err := strconv.ParseInt(request.Execution.FencingGeneration, 10, 64)
	if err != nil || generation < 1 {
		writeFailure(w, http.StatusBadRequest, request.Execution, "invalid fencing generation")
		return
	}
	var input WorkflowInput
	decoder := json.NewDecoder(bytesReader(request.Execution.Inputs))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeFailure(w, http.StatusBadRequest, request.Execution, "invalid workflow input")
		return
	}
	result, err := e.Execute(r.Context(), request.Execution.StepID, request.Execution.OperationID, request.Execution.IdempotencyKey, generation, input)
	if err != nil {
		var statusErr *StatusError
		if errors.As(err, &statusErr) {
			writeFailure(w, statusErr.Status, request.Execution, statusErr.Message)
			return
		}
		writeFailure(w, http.StatusInternalServerError, request.Execution, "provider error")
		return
	}
	payload, _ := json.Marshal(result)
	outputs := map[string]string{
		"state": result.State, "volumeId": result.VolumeID, "providerId": result.ProviderID,
		"operationId": result.OperationID, "stepId": result.StepID, "idempotencyKey": result.IdempotencyKey,
		"fencingGeneration": strconv.FormatInt(result.FencingGeneration, 10), "recordedAt": result.RecordedAt,
		"dataRetained": "true", "result": string(payload),
	}
	writeJSON(w, http.StatusOK, executeResponse{SchemaVersion: ContractVersion, Status: "succeeded",
		ExecutionAttemptID: request.Execution.ExecutionAttemptID, IdempotencyKey: request.Execution.IdempotencyKey,
		FencingGeneration: request.Execution.FencingGeneration, ProviderVersion: request.Execution.ProviderVersion,
		ProviderDigest: request.Execution.ProviderDigest, ProviderProtocolVersion: request.Execution.ProtocolVersion,
		Outputs: outputs})
}

func writeFailure(w http.ResponseWriter, status int, execution execution, message string) {
	retryable := status >= 500
	writeJSON(w, status, executeResponse{SchemaVersion: ContractVersion, Status: "failed",
		ExecutionAttemptID: execution.ExecutionAttemptID, IdempotencyKey: execution.IdempotencyKey,
		FencingGeneration: execution.FencingGeneration, ProviderVersion: execution.ProviderVersion,
		ProviderDigest: execution.ProviderDigest, ProviderProtocolVersion: execution.ProtocolVersion,
		Error: message, ErrorCode: errorCode(status), Retryable: &retryable})
}

func errorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "INVALID_REQUEST"
	case http.StatusConflict:
		return "RESOURCE_CONFLICT"
	default:
		return "PROVIDER_ERROR"
	}
}

type StatusError struct {
	Code      string
	Message   string
	Retryable bool
	Status    int
}

func (e *StatusError) Error() string { return e.Message }

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func bytesReader(data json.RawMessage) *bytes.Reader { return bytes.NewReader(data) }
