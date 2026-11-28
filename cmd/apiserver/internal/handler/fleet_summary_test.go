package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestFleetSummaryReadModel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tenant := "tenant-a"
	mock.ExpectQuery("FROM runtime_targets WHERE tenant_id").
		WithArgs(tenant).
		WillReturnRows(sqlmock.NewRows([]string{"total", "kubernetes", "edge"}).AddRow(3, 2, 1))
	mock.ExpectQuery("FROM runtime_target_nodes").
		WithArgs(tenant).
		WillReturnRows(sqlmock.NewRows([]string{"total", "ready"}).AddRow(5, 4))
	mock.ExpectQuery("FROM provider_bindings").
		WithArgs(tenant).
		WillReturnRows(sqlmock.NewRows([]string{"degraded"}).AddRow(1))
	mock.ExpectQuery("FROM runtime_targets rt").
		WithArgs(tenant).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "not_ready", "degraded"}).AddRow("c1", "prod", 1, 1))
	handler := NewFleetSummaryHandler(db, nil)
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/fleet/summary", nil))
	rec := httptest.NewRecorder()
	handler.Summary(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalClusters":3`) || !strings.Contains(rec.Body.String(), `"nodesNotReady":1`) || !strings.Contains(rec.Body.String(), `"node_not_ready"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
