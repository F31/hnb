package providerruntime

import (
	"encoding/json"
	"net/http"
)

const ContractVersion = "2.0.0"

// ExecuteResponse is the shared v2 step-execution envelope.
type ExecuteResponse struct {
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

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func WriteExecuteFailure(w http.ResponseWriter, status int, response ExecuteResponse, message, code string) {
	retryable := status >= http.StatusInternalServerError
	response.SchemaVersion = ContractVersion
	response.Status = "failed"
	response.Error = message
	response.ErrorCode = code
	response.Retryable = &retryable
	WriteJSON(w, status, response)
}
