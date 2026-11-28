package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/google/uuid"
)

var retainedEvidenceDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type retainedVolumeEvidence struct {
	EvidenceRef    string `json:"evidenceRef"`
	EvidenceDigest string `json:"evidenceDigest"`
	Method         string `json:"method"`
	CompletedAt    string `json:"completedAt"`
}

type retainedVolumeResult struct {
	SchemaVersion        string                  `json:"schemaVersion"`
	State                string                  `json:"state"`
	VolumeID             string                  `json:"volumeId"`
	ProviderID           string                  `json:"providerId"`
	OperationID          string                  `json:"operationId"`
	StepID               string                  `json:"stepId"`
	IdempotencyKey       string                  `json:"idempotencyKey"`
	FencingGeneration    int                     `json:"fencingGeneration"`
	RecordedAt           string                  `json:"recordedAt"`
	SanitizationEvidence *retainedVolumeEvidence `json:"sanitizationEvidence,omitempty"`
	ManualRelease        *struct {
		Reason       string `json:"reason"`
		DataRetained bool   `json:"dataRetained"`
	} `json:"manualRelease,omitempty"`
}

func (h *ResourceClusterHandler) VerifyRetainedVolumeResult(w http.ResponseWriter, r *http.Request) {
	if !requireClusterAccess(h.db, w, r, r.PathValue("id"), "") {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		response.BadRequest(w, "invalid retained-volume result")
		return
	}
	state, err := validateRetainedVolumeResult(body)
	if err != nil {
		response.Success(w, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	response.Success(w, map[string]any{"valid": true, "state": state})
}

func validateRetainedVolumeResult(body []byte) (string, error) {
	var document map[string]any
	if err := json.Unmarshal(body, &document); err != nil {
		return "", fmt.Errorf("result is not valid JSON")
	}
	if containsKey(document, "claimref") {
		return "", fmt.Errorf("retained-volume result must not contain claimRef")
	}
	var result retainedVolumeResult
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return "", fmt.Errorf("result has unknown or invalid fields")
	}
	if result.SchemaVersion != "1.0.0" {
		return "", fmt.Errorf("unsupported result schemaVersion")
	}
	if result.State != "Sanitized" && result.State != "ManualReleaseRequired" {
		return "", fmt.Errorf("unsupported result state")
	}
	if !boundedRetainedString(result.VolumeID, 128) || !boundedRetainedString(result.ProviderID, 256) || !boundedRetainedString(result.IdempotencyKey, 128) {
		return "", fmt.Errorf("result identity is incomplete")
	}
	if _, err := uuid.Parse(result.OperationID); err != nil {
		return "", fmt.Errorf("operationId must be a UUID")
	}
	if _, err := uuid.Parse(result.StepID); err != nil {
		return "", fmt.Errorf("stepId must be a UUID")
	}
	if result.FencingGeneration < 1 {
		return "", fmt.Errorf("fencingGeneration must be positive")
	}
	if _, err := time.Parse(time.RFC3339, result.RecordedAt); err != nil {
		return "", fmt.Errorf("recordedAt must be RFC3339")
	}
	if result.State == "Sanitized" {
		if result.SanitizationEvidence == nil || result.ManualRelease != nil {
			return "", fmt.Errorf("Sanitized requires provider evidence and no manualRelease")
		}
		evidence := result.SanitizationEvidence
		if !boundedRetainedString(evidence.EvidenceRef, 2048) || !retainedEvidenceDigest.MatchString(evidence.EvidenceDigest) ||
			!boundedRetainedString(evidence.Method, 256) {
			return "", fmt.Errorf("sanitization evidence is incomplete")
		}
		if _, err := time.Parse(time.RFC3339, evidence.CompletedAt); err != nil {
			return "", fmt.Errorf("sanitization evidence completedAt must be RFC3339")
		}
		return result.State, nil
	}
	if result.ManualRelease == nil || result.SanitizationEvidence != nil {
		return "", fmt.Errorf("ManualReleaseRequired requires manualRelease and no sanitization evidence")
	}
	if !boundedRetainedString(result.ManualRelease.Reason, 2048) || !result.ManualRelease.DataRetained {
		return "", fmt.Errorf("manual release must retain data and provide a reason")
	}
	return result.State, nil
}

func containsKey(value any, key string) bool {
	switch typed := value.(type) {
	case map[string]any:
		for name, nested := range typed {
			if strings.EqualFold(name, key) || containsKey(nested, key) {
				return true
			}
		}
	case []any:
		for _, nested := range typed {
			if containsKey(nested, key) {
				return true
			}
		}
	}
	return false
}
