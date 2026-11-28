package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNetworkPolicyTraceCallsBoundProvider(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM provider_bindings").WithArgs("cluster-a").WillReturnRows(sqlmock.NewRows([]string{"provider"}).AddRow("cilium"))
	var subject string
	var payload map[string]string
	request := func(value string, data []byte, _ time.Duration) ([]byte, error) {
		subject = value
		_ = json.Unmarshal(data, &payload)
		return []byte(`{"status":"succeeded","trace_result":"{\"verdict\":\"allowed\",\"log\":\"ok\"}"}`), nil
	}
	handler := NewNetworkPolicyTraceHandler(db, request)
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/network-policies:trace", strings.NewReader(`{"source":{"app":"web"},"destination":{"app":"db"},"direction":"egress"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Trace(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"verdict":"allowed"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if subject != "hnb.network.cilium.policy-trace" || payload["action"] != "policy-trace" || payload["target_id"] != "cluster-a" {
		t.Fatalf("subject=%s payload=%+v", subject, payload)
	}
}

func TestNetworkPolicyTraceRequiresBinding(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM provider_bindings").WithArgs("cluster-a").WillReturnError(sql.ErrNoRows)
	handler := NewNetworkPolicyTraceHandler(db, func(string, []byte, time.Duration) ([]byte, error) { return nil, nil })
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/network-policies:trace", strings.NewReader(`{"source":{"app":"web"},"direction":"egress"}`)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.Trace(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
