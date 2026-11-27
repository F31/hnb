package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/alert"
	"github.com/F31/hnb/pkg/iam"
)

type AlertCenterStore interface {
	ListEvents(severity alert.Severity, status alert.Status, limit int) ([]alert.AlertEvent, error)
	GetEvent(id string) (*alert.AlertEvent, error)
	UpdateEvent(event *alert.AlertEvent) error
	SilenceEvent(ctx context.Context, tenantID, alertID, actor, reason string, now, endsAt time.Time) error
	ListAlertDeliveries(ctx context.Context, tenantID, alertID string) ([]alert.AlertDelivery, error)
}

type AlertCenterHandler struct{ store AlertCenterStore }

func NewAlertCenterHandler(store AlertCenterStore) *AlertCenterHandler {
	return &AlertCenterHandler{store: store}
}

func (h *AlertCenterHandler) List(w http.ResponseWriter, r *http.Request) {
	severity := alert.Severity(r.URL.Query().Get("severity"))
	status := alert.Status(r.URL.Query().Get("status"))
	limit := 100
	if value, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && value > 0 && value <= 500 {
		limit = value
	}
	events, err := h.store.ListEvents(severity, status, limit)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "ALERT_READ_FAILED", "Alerts could not be read.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": events, "total": len(events)})
}

func (h *AlertCenterHandler) Silence(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	event, err := h.store.GetEvent(r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	if tenant := event.Labels["tenant_id"]; tenant != "" && tenant != trusted.TenantID {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	if event.Status == alert.StatusResolved {
		responseError(w, http.StatusConflict, "ALERT_RESOLVED", "Resolved alerts cannot be silenced.")
		return
	}
	var input struct {
		DurationMinutes int    `json:"durationMinutes"`
		Reason          string `json:"reason"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil && err != io.EOF {
		responseError(w, http.StatusBadRequest, "INVALID_SILENCE", "Silence input is invalid.")
		return
	}
	if input.DurationMinutes < 1 {
		input.DurationMinutes = 60
	}
	if input.DurationMinutes > 10080 || strings.TrimSpace(input.Reason) == "" {
		responseError(w, http.StatusBadRequest, "INVALID_SILENCE", "reason is required and duration must be 1-10080 minutes.")
		return
	}
	now := time.Now().UTC()
	if err := h.store.SilenceEvent(r.Context(), trusted.TenantID, event.ID, trusted.SubjectID, input.Reason, now, now.Add(time.Duration(input.DurationMinutes)*time.Minute)); err != nil {
		responseError(w, http.StatusInternalServerError, "ALERT_WRITE_FAILED", "Alert could not be silenced.")
		return
	}
	event.Status = alert.StatusSilenced
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": event})
}

func (h *AlertCenterHandler) Deliveries(w http.ResponseWriter, r *http.Request) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	event, err := h.store.GetEvent(r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	if tenant := event.Labels["tenant_id"]; tenant != "" && tenant != trusted.TenantID {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	deliveries, err := h.store.ListAlertDeliveries(r.Context(), trusted.TenantID, event.ID)
	if err != nil {
		responseError(w, http.StatusInternalServerError, "ALERT_DELIVERY_READ_FAILED", "Alert deliveries could not be read.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": deliveries, "total": len(deliveries)})
}

func (h *AlertCenterHandler) Get(w http.ResponseWriter, r *http.Request) {
	event, err := h.store.GetEvent(r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": event})
}

func (h *AlertCenterHandler) Claim(w http.ResponseWriter, r *http.Request) {
	h.assign(w, r, true)
}

func (h *AlertCenterHandler) Acknowledge(w http.ResponseWriter, r *http.Request) {
	h.assign(w, r, false)
}

func (h *AlertCenterHandler) assign(w http.ResponseWriter, r *http.Request, claim bool) {
	trusted, ok := iam.TrustedContextFrom(r.Context())
	if !ok {
		responseError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	event, err := h.store.GetEvent(r.PathValue("id"))
	if err != nil {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	if tenant := event.Labels["tenant_id"]; tenant != "" && tenant != trusted.TenantID {
		responseError(w, http.StatusNotFound, "ALERT_NOT_FOUND", "Alert was not found.")
		return
	}
	if event.Status == alert.StatusResolved {
		responseError(w, http.StatusConflict, "ALERT_RESOLVED", "Resolved alerts cannot be acknowledged.")
		return
	}
	event.Status = alert.StatusAcknowledged
	event.AcknowledgedBy = trusted.SubjectID
	if claim {
		event.AssigneeID = trusted.SubjectID
	}
	if err := h.store.UpdateEvent(event); err != nil {
		responseError(w, http.StatusInternalServerError, "ALERT_WRITE_FAILED", "Alert could not be acknowledged.")
		return
	}
	writeEdgeGroupJSON(w, http.StatusOK, map[string]any{"data": event})
}
