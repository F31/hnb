package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestValidateRetainedVolumeResultStates(t *testing.T) {
	sanitized := `{"schemaVersion":"1.0.0","state":"Sanitized","volumeId":"vol-1","providerId":"provider","operationId":"11111111-1111-4111-8111-111111111111","stepId":"22222222-2222-4222-8222-222222222222","idempotencyKey":"idem","fencingGeneration":1,"recordedAt":"2026-11-27T00:00:00Z","sanitizationEvidence":{"evidenceRef":"s3://evidence","evidenceDigest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","method":"shred","completedAt":"2026-11-27T00:00:00Z"}}`
	if state, err := validateRetainedVolumeResult([]byte(sanitized)); err != nil || state != "Sanitized" {
		t.Fatalf("sanitized = %s err=%v", state, err)
	}
	manual := `{"schemaVersion":"1.0.0","state":"ManualReleaseRequired","volumeId":"vol-1","providerId":"provider","operationId":"11111111-1111-4111-8111-111111111111","stepId":"22222222-2222-4222-8222-222222222222","idempotencyKey":"idem","fencingGeneration":1,"recordedAt":"2026-11-27T00:00:00Z","manualRelease":{"reason":"retain data","dataRetained":true}}`
	if state, err := validateRetainedVolumeResult([]byte(manual)); err != nil || state != "ManualReleaseRequired" {
		t.Fatalf("manual = %s err=%v", state, err)
	}
}

func TestValidateRetainedVolumeResultFailsClosed(t *testing.T) {
	base := `{"schemaVersion":"1.0.0","state":"Sanitized","volumeId":"vol-1","providerId":"provider","operationId":"11111111-1111-4111-8111-111111111111","stepId":"22222222-2222-4222-8222-222222222222","idempotencyKey":"idem","fencingGeneration":1,"recordedAt":"2026-11-27T00:00:00Z"`
	for _, body := range []string{
		base + `}`,
		base + `,"sanitizationEvidence":{"evidenceRef":"x","evidenceDigest":"sha256:bad","method":"shred","completedAt":"2026-11-27T00:00:00Z"}}`,
		`{"schemaVersion":"1.0.0","state":"ManualReleaseRequired","claimRef":{"name":"x"}}`,
		`{"schemaVersion":"1.0.0","state":"ManualReleaseRequired","volumeId":"vol-1","providerId":"provider","operationId":"11111111-1111-4111-8111-111111111111","stepId":"22222222-2222-4222-8222-222222222222","idempotencyKey":"idem","fencingGeneration":1,"recordedAt":"2026-11-27T00:00:00Z","manualRelease":{"reason":"x","dataRetained":false}}`,
	} {
		if _, err := validateRetainedVolumeResult([]byte(body)); err == nil {
			t.Fatalf("unsafe result accepted: %s", body)
		}
	}
}

func TestRetainedVolumeResultHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	handler := NewResourceClusterHandler(db, "")
	body := `{"schemaVersion":"1.0.0","state":"ManualReleaseRequired","volumeId":"vol-1","providerId":"provider","operationId":"11111111-1111-4111-8111-111111111111","stepId":"22222222-2222-4222-8222-222222222222","idempotencyKey":"idem","fencingGeneration":1,"recordedAt":"2026-11-27T00:00:00Z","manualRelease":{"reason":"retain data","dataRetained":true}}`
	req := withTrusted(httptest.NewRequest(http.MethodPost, "/api/v1/resources/clusters/cluster-a/volumes/retained-result-verify", strings.NewReader(body)))
	req.SetPathValue("id", "cluster-a")
	rec := httptest.NewRecorder()
	handler.VerifyRetainedVolumeResult(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
