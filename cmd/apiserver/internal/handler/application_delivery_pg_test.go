package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/iam"
	_ "github.com/lib/pq"
)

func TestApplicationDeliveryCreatePostgres(t *testing.T) {
	dsn := os.Getenv("HNB_TEST_DSN")
	targetID := os.Getenv("HNB_TEST_TARGET_ID")
	if dsn == "" || targetID == "" {
		t.Skip("HNB_TEST_DSN and HNB_TEST_TARGET_ID are required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	releaseID := "it-binding-" + time.Now().UTC().Format("20060102150405.000000000")
	body := strings.NewReader(fmt.Sprintf(`{"targetId":%q,"namespace":"hnb-app","releaseId":%q,"releaseVersion":"1.0.0","workloadName":"it-demo","serviceName":"it-demo"}`, targetID, releaseID))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/application-deliveries", body)
	request = request.WithContext(iam.WithTrustedContext(request.Context(), iam.TrustedContext{TenantID: "default", SubjectID: "admin"}))
	recorder := httptest.NewRecorder()
	NewApplicationDeliveryHandler(db).Create(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d %s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Data ApplicationDeliveryBinding `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id := created.Data.ID
	defer db.Exec("DELETE FROM application_delivery_bindings WHERE id=$1", id)
	if created.Data.Revision != 1 || created.Data.Status != "Planned" || created.Data.ResourceUID != "pending" ||
		created.Data.WorkloadName != "it-demo" || created.Data.ServiceName != "it-demo" {
		t.Fatalf("unexpected created binding: %+v", created.Data)
	}
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v1/application-deliveries?releaseId="+releaseID, nil)
	listRequest = listRequest.WithContext(iam.WithTrustedContext(listRequest.Context(), iam.TrustedContext{TenantID: "default"}))
	listRecorder := httptest.NewRecorder()
	NewApplicationDeliveryHandler(db).List(listRecorder, listRequest)
	if listRecorder.Code != http.StatusOK {
		t.Fatalf("list status = %d %s", listRecorder.Code, listRecorder.Body.String())
	}
	var listed struct {
		Data struct {
			Items []ApplicationDeliveryBinding `json:"items"`
			Total int                          `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Data.Total != 1 || listed.Data.Items[0].ID != id || listed.Data.Items[0].WorkloadName != "it-demo" {
		t.Fatalf("unexpected listed binding: %+v", listed.Data)
	}
}
