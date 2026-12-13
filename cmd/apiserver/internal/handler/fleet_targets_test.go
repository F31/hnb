package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

const fleetTargetColumns = `id, name, display_name, target_type, connection_type, agent_version,
	lifecycle, health, connectivity, freshness, last_known_state_at, observed_at,
	nodes_total, nodes_ready, providers_degraded, delivery_total, delivery_ready, delivery_failed`

func fleetTargetRowFixture(id, name string) *sqlmock.Rows {
	return sqlmock.NewRows(strings.Split(fleetTargetColumns, ",")).
		AddRow(id, name, name+" display", "kubernetes", "agent", "1.30.0",
			"ACTIVE", "HEALTHY", "CONNECTED", "FRESH",
			time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 12, 10, 0, 5, 0, time.UTC),
			3, 3, 0, 1, 1, 0)
}

func TestFleetTargetsReadModelKeepsStoredHealth(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("FROM runtime_targets rt").
		WithArgs("tenant-a", fleetTargetsLimit+1).
		WillReturnRows(fleetTargetRowFixture("11111111-1111-1111-1111-111111111111", "prod"))

	h := NewFleetTargetsHandler(db)
	rec := httptest.NewRecorder()
	h.List(rec, withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/fleet/targets", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Data fleetTargetsPage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	page := envelope.Data
	if page.Count != 1 || len(page.Targets) != 1 || page.Truncated || page.Limit != fleetTargetsLimit {
		t.Fatalf("page=%+v", page)
	}
	row := page.Targets[0]
	if row.Health.Lifecycle != "ACTIVE" || row.Health.Health != "HEALTHY" ||
		row.Health.Connectivity != "CONNECTED" || row.Health.Freshness != "FRESH" {
		t.Fatalf("health not copied verbatim: %+v", row.Health)
	}
	if row.Health.LastKnownStateAt == nil || !row.Health.LastKnownStateAt.Equal(time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("lastKnownStateAt=%v", row.Health.LastKnownStateAt)
	}
	if row.Nodes.Total != 3 || row.Nodes.Ready != 3 || row.Nodes.NotReady != 0 {
		t.Fatalf("nodes=%+v", row.Nodes)
	}
	if len(row.Attention) != 0 {
		t.Fatalf("healthy target must carry no attention reasons, got %v", row.Attention)
	}
	if !reflect.DeepEqual(page.NotModeled, []string{"policies", "drift"}) {
		t.Fatalf("unmodelled dimensions must be declared, got %v", page.NotModeled)
	}
}

func TestFleetTargetsAttentionOrderAndUnknowns(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows(strings.Split(fleetTargetColumns, ",")).
		AddRow("22222222-2222-2222-2222-222222222222", "edge-1", "", "edge_runtime", "agent", "",
			"FAILED", "DEGRADED", "DISCONNECTED", "STALE",
			nil, nil,
			2, 1, 2, 4, 1, 2).
		AddRow("33333333-3333-3333-3333-333333333333", "new-1", "", "kubernetes", "direct", "",
			"UNKNOWN", "UNKNOWN", "UNKNOWN", "UNKNOWN",
			nil, nil,
			0, 0, 0, 0, 0, 0).
		AddRow("44444444-4444-4444-4444-444444444444", "weird-1", "", "kubernetes", "agent", "",
			"PAUSED", "HEALTHY", "CONNECTED", "FRESH",
			nil, nil,
			1, 1, 0, 0, 0, 0)
	mock.ExpectQuery("FROM runtime_targets rt").
		WithArgs("tenant-a", fleetTargetsLimit+1).
		WillReturnRows(rows)

	h := NewFleetTargetsHandler(db)
	rec := httptest.NewRecorder()
	h.List(rec, withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/fleet/targets", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Data fleetTargetsPage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(envelope.Data.Targets) != 3 {
		t.Fatalf("targets=%d", len(envelope.Data.Targets))
	}

	degraded := envelope.Data.Targets[0].Attention
	want := []string{
		"lifecycle_failed", "connectivity_disconnected", "health_degraded", "freshness_stale",
		"nodes_not_ready", "providers_degraded", "delivery_not_ready",
	}
	if !reflect.DeepEqual(degraded, want) {
		t.Fatalf("attention=%v want %v", degraded, want)
	}
	if envelope.Data.Targets[0].Nodes.NotReady != 1 {
		t.Fatalf("notReady=%d", envelope.Data.Targets[0].Nodes.NotReady)
	}

	unknown := envelope.Data.Targets[1].Attention
	wantUnknown := []string{"lifecycle_unknown", "connectivity_unknown", "health_unknown", "freshness_unknown"}
	if !reflect.DeepEqual(unknown, wantUnknown) {
		t.Fatalf("unknown attention=%v want %v", unknown, wantUnknown)
	}

	// An unrecognised lifecycle value must surface as schema drift, not as OK.
	if got := envelope.Data.Targets[2].Attention; !reflect.DeepEqual(got, []string{"lifecycle_unrecognized"}) {
		t.Fatalf("unrecognized attention=%v", got)
	}
}

func TestFleetTargetsTruncatesInsteadOfDroppingSilently(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows(strings.Split(fleetTargetColumns, ","))
	for i := 0; i <= fleetTargetsLimit; i++ {
		rows.AddRow("id", "target", "", "kubernetes", "agent", "",
			"ACTIVE", "HEALTHY", "CONNECTED", "FRESH", nil, nil,
			1, 1, 0, 0, 0, 0)
	}
	mock.ExpectQuery("FROM runtime_targets rt").
		WithArgs("tenant-a", fleetTargetsLimit+1).
		WillReturnRows(rows)

	h := NewFleetTargetsHandler(db)
	rec := httptest.NewRecorder()
	h.List(rec, withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/fleet/targets", nil)))
	var envelope struct {
		Data fleetTargetsPage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !envelope.Data.Truncated || envelope.Data.Count != fleetTargetsLimit || len(envelope.Data.Targets) != fleetTargetsLimit {
		t.Fatalf("truncated=%v count=%d len=%d", envelope.Data.Truncated, envelope.Data.Count, len(envelope.Data.Targets))
	}
}

func TestFleetTargetsRequiresTrustedContext(t *testing.T) {
	h := NewFleetTargetsHandler(nil)
	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/fleet/targets", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestFleetTargetsQueryErrorIsNotAnEmptyFleet(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("FROM runtime_targets rt").
		WithArgs("tenant-a", fleetTargetsLimit+1).
		WillReturnError(errFleetQuery{})
	h := NewFleetTargetsHandler(db)
	rec := httptest.NewRecorder()
	h.List(rec, withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/fleet/targets", nil)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"targets":[]`) {
		t.Fatalf("query failure must not be rendered as an empty fleet: %s", rec.Body.String())
	}
}

type errFleetQuery struct{}

func (errFleetQuery) Error() string { return "connection reset" }
