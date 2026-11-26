package main

import (
	"testing"
	"time"

	"github.com/F31/hnb/pkg/alert"
)

func TestMapAlertmanagerAlertIsTenantScopedAndDeterministic(t *testing.T) {
	item := alertmanagerAlert{
		Status:      "resolved",
		Labels:      map[string]string{"tenant_id": "tenant-a", "severity": "critical", "alertname": "NodeDown"},
		Annotations: map[string]string{"summary": "node is down", "runbook_url": "https://runbook"},
		StartsAt:    time.Unix(100, 0).UTC(),
		EndsAt:      time.Unix(200, 0).UTC(),
	}
	fingerprint, event := mapAlertmanagerAlert(item, "tenant-trusted")
	if event.Status != alert.StatusResolved || event.Severity != alert.SeverityCritical {
		t.Fatalf("unexpected mapping: event=%+v", event)
	}
	if event.Labels["tenant_id"] != "tenant-trusted" || event.RunbookRef != "https://runbook" {
		t.Fatalf("labels/runbook not preserved: %+v", event)
	}
	if event.ResolvedAt == nil || !event.ResolvedAt.Equal(item.EndsAt) {
		t.Fatalf("resolvedAt not mapped: %+v", event.ResolvedAt)
	}
	if second := alertFingerprint(event.Labels); second != fingerprint {
		t.Fatalf("fingerprint is not deterministic: %q vs %q", fingerprint, second)
	}
}
