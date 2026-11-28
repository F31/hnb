package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/google/uuid"
)

type NetworkPolicyTraceHandler struct {
	db      *sql.DB
	request func(subject string, data []byte, timeout time.Duration) ([]byte, error)
}

type networkPolicyTraceInput struct {
	Source      map[string]string `json:"source"`
	Destination map[string]string `json:"destination"`
	Direction   string            `json:"direction"`
	Verbose     bool              `json:"verbose"`
}

type networkPolicyTraceResult struct {
	Verdict string `json:"verdict"`
	Log     string `json:"log,omitempty"`
}

func NewNetworkPolicyTraceHandler(db *sql.DB, request func(string, []byte, time.Duration) ([]byte, error)) *NetworkPolicyTraceHandler {
	return &NetworkPolicyTraceHandler{db: db, request: request}
}

func (h *NetworkPolicyTraceHandler) Trace(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	if h.request == nil {
		response.Error(w, http.StatusServiceUnavailable, response.CodeConflict, "network provider request path is unavailable")
		return
	}
	var input networkPolicyTraceInput
	decoder := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || strings.TrimSpace(input.Direction) == "" || (len(input.Source) == 0 && len(input.Destination) == 0) {
		response.BadRequest(w, "policy trace requires direction and source or destination")
		return
	}
	var provider string
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT provider FROM provider_bindings
		WHERE cluster_id=$1 AND phase IN ('ready', 'degraded')
		ORDER BY updated_at DESC LIMIT 1`, clusterID).Scan(&provider); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.Error(w, http.StatusConflict, response.CodeConflict, "no active network provider binding")
		} else {
			response.InternalError(w, err.Error())
		}
		return
	}
	traceJSON, err := json.Marshal(input)
	if err != nil {
		response.BadRequest(w, "policy trace is invalid")
		return
	}
	payload, _ := json.Marshal(map[string]string{
		"operation_id": "bff-trace-" + uuid.NewString(),
		"action":       "policy-trace",
		"provider":     provider,
		"target_id":    clusterID,
		"trace_json":   string(traceJSON),
	})
	raw, err := h.request("hnb.network."+provider+".policy-trace", payload, 30*time.Second)
	if err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "network provider trace request failed")
		return
	}
	var result struct {
		Status      string `json:"status"`
		Error       string `json:"error"`
		TraceResult string `json:"trace_result"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Status != "succeeded" {
		message := "network provider policy trace failed"
		if result.Error != "" {
			message = result.Error
		}
		response.Error(w, http.StatusBadGateway, response.CodeConflict, message)
		return
	}
	var trace networkPolicyTraceResult
	if err := json.Unmarshal([]byte(result.TraceResult), &trace); err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "network provider returned an invalid trace result")
		return
	}
	response.Success(w, trace)
}
