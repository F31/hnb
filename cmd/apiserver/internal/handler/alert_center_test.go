package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/alert"
	"github.com/F31/hnb/pkg/iam"
)

var errAlertNotFound = errors.New("alert not found")

type fakeAlertCenterStore struct {
	events     map[string]alert.AlertEvent
	deliveries []alert.AlertDelivery
}

func (f *fakeAlertCenterStore) ListEvents(severity alert.Severity, status alert.Status, limit int) ([]alert.AlertEvent, error) {
	result := []alert.AlertEvent{}
	for _, event := range f.events {
		if severity != "" && event.Severity != severity {
			continue
		}
		if status != "" && event.Status != status {
			continue
		}
		result = append(result, event)
	}
	return result, nil
}
func (f *fakeAlertCenterStore) GetEvent(id string) (*alert.AlertEvent, error) {
	event, ok := f.events[id]
	if !ok {
		return nil, errAlertNotFound
	}
	return &event, nil
}
func (f *fakeAlertCenterStore) UpdateEvent(event *alert.AlertEvent) error {
	f.events[event.ID] = *event
	return nil
}
func (f *fakeAlertCenterStore) SilenceEvent(ctx context.Context, tenantID, alertID, actor, reason string, now, endsAt time.Time) error {
	event, ok := f.events[alertID]
	if !ok || event.Labels["tenant_id"] != tenantID {
		return errAlertNotFound
	}
	event.Status = alert.StatusSilenced
	f.events[alertID] = event
	return nil
}

func (f *fakeAlertCenterStore) ListAlertDeliveries(ctx context.Context, tenantID, alertID string) ([]alert.AlertDelivery, error) {
	event, ok := f.events[alertID]
	if !ok || event.Labels["tenant_id"] != tenantID {
		return nil, errAlertNotFound
	}
	return f.deliveries, nil
}

func TestAlertCenterDeliveriesCheckTenant(t *testing.T) {
	store := &fakeAlertCenterStore{
		events: map[string]alert.AlertEvent{
			"alert-a": {ID: "alert-a", Labels: map[string]string{"tenant_id": "tenant-a"}},
			"alert-b": {ID: "alert-b", Labels: map[string]string{"tenant_id": "tenant-b"}},
		},
		deliveries: []alert.AlertDelivery{{ID: "delivery-a", ChannelType: "email", State: "delivered", AttemptCount: 1}},
	}
	actor := iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts/alert-a/deliveries", nil)
	req.SetPathValue("id", "alert-a")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), actor))
	rec := httptest.NewRecorder()
	NewAlertCenterHandler(store).Deliveries(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"channelType":"email"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/alerts/alert-b/deliveries", nil)
	req.SetPathValue("id", "alert-b")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), actor))
	rec = httptest.NewRecorder()
	NewAlertCenterHandler(store).Deliveries(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAlertCenterAcknowledgeChecksTenant(t *testing.T) {
	store := &fakeAlertCenterStore{events: map[string]alert.AlertEvent{
		"alert-a": {ID: "alert-a", Severity: alert.SeverityWarning, Status: alert.StatusFiring, Labels: map[string]string{"tenant_id": "tenant-a"}},
		"alert-b": {ID: "alert-b", Severity: alert.SeverityWarning, Status: alert.StatusFiring, Labels: map[string]string{"tenant_id": "tenant-b"}},
	}}
	actor := iam.TrustedContext{SubjectID: "subject-a", TenantID: "tenant-a"}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/alerts/alert-a:acknowledge", nil)
	req.SetPathValue("id", "alert-a")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), actor))
	rec := httptest.NewRecorder()
	NewAlertCenterHandler(store).Acknowledge(rec, req)
	if rec.Code != http.StatusOK || store.events["alert-a"].Status != alert.StatusAcknowledged || store.events["alert-a"].AcknowledgedBy != "subject-a" {
		t.Fatalf("status=%d event=%+v body=%s", rec.Code, store.events["alert-a"], rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/alerts/alert-b:acknowledge", nil)
	req.SetPathValue("id", "alert-b")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), actor))
	rec = httptest.NewRecorder()
	NewAlertCenterHandler(store).Acknowledge(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant status=%d body=%s", rec.Code, rec.Body.String())
	}
}
