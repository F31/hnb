package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func prometheusFixture(t *testing.T, series map[string]map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		result := make([]map[string]any, 0)
		for metric, labels := range series {
			if strings.Contains(query, metric) {
				result = append(result, map[string]any{"metric": labels, "value": []any{1700000000, "107374182400"}})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": result}})
	}))
}

func TestNodeDisksFromPrometheus(t *testing.T) {
	server := prometheusFixture(t, map[string]map[string]string{
		"node_filesystem_size_bytes": {"device": "/dev/sda1", "mountpoint": "/", "fstype": "ext4"},
		"node_disk_info":             {"device": "sda", "model": "Example SSD", "rotational": "0"},
	})
	defer server.Close()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a", "node-1").WillReturnRows(sqlmock.NewRows([]string{"name", "ip"}).AddRow("node-a", "10.0.0.12"))
	handler := NewClusterMonitoringHandler(db, server.URL)
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/nodes/node-1/disks", nil))
	req.SetPathValue("id", "cluster-a")
	req.SetPathValue("nodeId", "node-1")
	rec := httptest.NewRecorder()
	handler.NodeDisks(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"model":"Example SSD"`) || !strings.Contains(rec.Body.String(), `"type":"ssd"`) || !strings.Contains(rec.Body.String(), `"mountPoint":"/"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNodeNICsFromPrometheus(t *testing.T) {
	server := prometheusFixture(t, map[string]map[string]string{
		"node_network_info":         {"device": "eth0", "address": "aa:bb:cc:dd:ee:ff", "operstate": "up", "duplex": "full"},
		"node_network_speed_bytes":  {"device": "eth0"},
		"node_network_address_info": {"device": "eth0", "address": "10.0.0.12/24"},
	})
	defer server.Close()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM runtime_target_nodes").WithArgs("cluster-a", "node-1").WillReturnRows(sqlmock.NewRows([]string{"name", "ip"}).AddRow("node-a", "10.0.0.12"))
	handler := NewClusterMonitoringHandler(db, server.URL)
	req := withTrusted(httptest.NewRequest(http.MethodGet, "/api/v1/resources/clusters/cluster-a/nodes/node-1/nics", nil))
	req.SetPathValue("id", "cluster-a")
	req.SetPathValue("nodeId", "node-1")
	rec := httptest.NewRecorder()
	handler.NodeNICs(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mac":"aa:bb:cc:dd:ee:ff"`) || !strings.Contains(rec.Body.String(), `"status":"available"`) || !strings.Contains(rec.Body.String(), `"ip":"10.0.0.12"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
