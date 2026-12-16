package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/core"
	"github.com/F31/hnb/pkg/iam"
)

func declaredQuotaBody(t *testing.T, mutate func(*core.QuotaDeclaration)) string {
	t.Helper()
	decl, err := core.NewQuotaDeclaration(core.QuotaSchemaVersionTENANT011, core.Quota{CPU: 1500, Memory: 512})
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(&decl)
	}
	raw, err := json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func quotaRequest(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tenants/default/quota", strings.NewReader(body))
	req.SetPathValue("id", "default")
	return req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: platformTenantID, SubjectID: "subject-a"}))
}

func TestUpdateTenantQuotaRejectsUndeclaredQuota(t *testing.T) {
	handler := NewTenantAdminHandler(nil, "", "", "")
	rec := httptest.NewRecorder()
	handler.UpdateTenantQuota(rec, quotaRequest(`{"cpu":4,"memory":8}`))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var problem response.ValidationError
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	fields := make(map[string]bool)
	for _, field := range problem.Errors {
		fields[field.Field] = true
	}
	for _, want := range []string{"schema_version", "units.cpu", "units.memory"} {
		if !fields[want] {
			t.Fatalf("field %s missing from %+v", want, problem.Errors)
		}
	}
}

func TestUpdateTenantQuotaRejectsBadDeclaration(t *testing.T) {
	cases := []struct {
		name   string
		body   func(*testing.T) string
		field  string
		status int
	}{
		{
			name:  "negative value",
			body:  func(t *testing.T) string { return declaredQuotaBody(t, func(d *core.QuotaDeclaration) { d.CPU = -1 }) },
			field: "cpu",
		},
		{
			name: "mismatched unit",
			body: func(t *testing.T) string {
				return declaredQuotaBody(t, func(d *core.QuotaDeclaration) { d.Units["cpu"] = "cores" })
			},
			field: "units.cpu",
		},
		{
			name: "vgpu out of range",
			body: func(t *testing.T) string {
				return declaredQuotaBody(t, func(d *core.QuotaDeclaration) { d.VGPU = 101 })
			},
			field: "vgpu",
		},
		{
			name: "unknown schema version",
			body: func(t *testing.T) string {
				return declaredQuotaBody(t, func(d *core.QuotaDeclaration) { d.SchemaVersion = "3" })
			},
			field: "schema_version",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewTenantAdminHandler(nil, "", "", "")
			rec := httptest.NewRecorder()
			handler.UpdateTenantQuota(rec, quotaRequest(tc.body(t)))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var problem response.ValidationError
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, field := range problem.Errors {
				if field.Field == tc.field {
					found = true
				}
			}
			if !found {
				t.Fatalf("field %s missing from %+v", tc.field, problem.Errors)
			}
		})
	}
}

func TestUpdateTenantQuotaRejectsUnknownFields(t *testing.T) {
	handler := NewTenantAdminHandler(nil, "", "", "")
	rec := httptest.NewRecorder()
	handler.UpdateTenantQuota(rec, quotaRequest(`{"schema_version":"2","units":{},"cpu":1,"surprise":1}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestResolveOptionalQuotaAbsentIsCanonicalZero(t *testing.T) {
	quota, ok := resolveOptionalQuota(httptest.NewRecorder(), nil)
	if !ok || quota != (core.Quota{}) {
		t.Fatalf("absent quota = %+v, ok=%v", quota, ok)
	}
	decl := canonicalQuotaDeclaration(quota)
	if decl.SchemaVersion != "2" || len(decl.Units) != 6 {
		t.Fatalf("echo declaration = %+v", decl)
	}
}

func TestResolveNamespaceQuotaProfileRejectsUndeclaredAndUnknown(t *testing.T) {
	cases := []struct {
		name      string
		profile   string
		labels    map[string]string
		quota     core.Quota
		provided  bool
		wantField string
	}{
		{"quota without profile", "", nil, core.Quota{CPU: 100}, true, "quota_profile"},
		{"unknown profile", "huge", nil, core.Quota{}, false, "quota_profile"},
		{"blank profile is not a default", "   ", nil, core.Quota{}, false, ""},
		{"conflicting stored profile", "small", map[string]string{"hnb.cloud/quota-profile": "large"}, core.Quota{}, false, "quota_profile"},
		{"cpu over profile", "small", nil, core.Quota{CPU: 3000}, true, "cpu"},
		{"memory over profile", "small", nil, core.Quota{Memory: 8192}, true, "memory"},
		{"stored profile cannot be enlarged silently", "small", map[string]string{"hnb.cloud/quota-profile": "large"}, core.Quota{}, false, "quota_profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			labels, ok := resolveNamespaceQuotaProfile(rec, tc.profile, tc.labels, tc.quota, tc.provided)
			if tc.wantField == "" {
				if !ok {
					t.Fatalf("blank profile should be ignored, body = %s", rec.Body.String())
				}
				if labels["hnb.cloud/quota-profile"] != "" {
					t.Fatalf("blank profile added a label: %+v", labels)
				}
				return
			}
			if ok {
				t.Fatalf("invalid profile accepted: %+v", labels)
			}
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var problem response.ValidationError
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, field := range problem.Errors {
				if field.Field == tc.wantField {
					found = true
				}
			}
			if !found {
				t.Fatalf("field %s missing from %+v", tc.wantField, problem.Errors)
			}
		})
	}
}

func TestResolveNamespaceQuotaProfileAcceptsDeclaredUnits(t *testing.T) {
	cases := []struct {
		name     string
		profile  string
		labels   map[string]string
		quota    core.Quota
		provided bool
	}{
		{"zero quota stays unlimited", "small", nil, core.Quota{}, true},
		{"within closed profile", "small", nil, core.Quota{CPU: 1500, Memory: 2048}, true},
		{"stored profile reused without redeclaration", "", map[string]string{"hnb.cloud/quota-profile": "standard", "keep": "yes"}, core.Quota{CPU: 4000, Memory: 8192}, true},
		{"metadata-only update keeps stored profile", "", map[string]string{"hnb.cloud/quota-profile": "large"}, core.Quota{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			labels, ok := resolveNamespaceQuotaProfile(httptest.NewRecorder(), tc.profile, tc.labels, tc.quota, tc.provided)
			if !ok {
				t.Fatalf("valid profile rejected")
			}
			if tc.profile != "" && labels["hnb.cloud/quota-profile"] != tc.profile {
				t.Fatalf("labels = %+v, want profile %q", labels, tc.profile)
			}
			for key, value := range tc.labels {
				if key == "hnb.cloud/quota-profile" && tc.profile != "" {
					continue
				}
				if labels[key] != value {
					t.Fatalf("label %s = %q, want %q", key, labels[key], value)
				}
			}
		})
	}
}

func namespaceQuotaBody(t *testing.T, mutate func(*core.QuotaDeclaration), profile string, create bool) string {
	t.Helper()
	decl, err := core.NewQuotaDeclaration(core.QuotaSchemaVersionTENANT011, core.Quota{CPU: 1500, Memory: 512})
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(&decl)
	}
	body := map[string]any{"quota": decl}
	if profile != "" {
		body["quota_profile"] = profile
	}
	if create {
		body["name"] = "t-tenant-w-space"
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestCreateNamespacePersistsDeclaredQuotaProfile(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, display_name, tenant_id, labels, quota, quota_schema_version, is_active, created_at, updated_at FROM workspaces WHERE id = $1`)).
		WithArgs("ws-a").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "display_name", "tenant_id", "labels", "quota", "quota_schema_version", "is_active", "created_at", "updated_at"}).
			AddRow("ws-a", "ws", "", "tenant-a", []byte(`{}`), []byte(`{}`), int16(2), true, now, now))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT tenant_id FROM workspaces WHERE id=$1`)).
		WithArgs("ws-a").
		WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}).AddRow("tenant-a"))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO namespaces`)).
		WithArgs("t-tenant-w-space", "ws-a", "tenant-a", nil, "t-tenant-w-space", "",
			[]byte(`{"hnb.cloud/quota-profile":"small"}`), []byte(`{"cpu":1500,"memory":512}`), int16(2), "active").
		WillReturnResult(sqlmock.NewResult(0, 1))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-a/namespaces", strings.NewReader(namespaceQuotaBody(t, nil, "small", true)))
	req.SetPathValue("workspace_id", "ws-a")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: "tenant-a", SubjectID: "subject-a"}))
	rec := httptest.NewRecorder()
	NewTenantHandler(db).CreateNamespace(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateNamespaceRejectsProfileBeforeRepositoryWrite(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	body := namespaceQuotaBody(t, func(d *core.QuotaDeclaration) { d.CPU = 3000 }, "small", true)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-a/namespaces", strings.NewReader(body))
	req.SetPathValue("workspace_id", "ws-a")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: "tenant-a", SubjectID: "subject-a"}))
	rec := httptest.NewRecorder()
	NewTenantHandler(db).CreateNamespace(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var problem response.ValidationError
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if len(problem.Errors) != 1 || problem.Errors[0].Field != "cpu" {
		t.Fatalf("errors = %+v, body = %s", problem.Errors, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateNamespaceReusesStoredProfileInDeclaredUnits(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`FROM namespaces WHERE id=$1 AND tenant_id=$2`)).
		WithArgs("t-tenant-w-space", "tenant-a").
		WillReturnRows(sqlmock.NewRows([]string{"id", "workspace_id", "cluster_id", "name", "description", "labels", "quota", "quota_schema_version", "status", "created_at", "updated_at"}).
			AddRow("t-tenant-w-space", "ws-a", nil, "t-tenant-w-space", "old", []byte(`{"hnb.cloud/quota-profile":"standard"}`), []byte(`{"cpu":1000,"memory":512}`), int16(2), "active", now, now))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE namespaces SET description=$1, cluster_id=$2, labels=$3, quota=$4, quota_schema_version=$5, updated_at=NOW() WHERE id=$6 AND tenant_id=$7`)).
		WithArgs("", nil, []byte(`{"hnb.cloud/quota-profile":"standard"}`), []byte(`{"cpu":1500,"memory":512}`), int16(2), "t-tenant-w-space", "tenant-a").
		WillReturnResult(sqlmock.NewResult(0, 1))

	body := namespaceQuotaBody(t, nil, "", false)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/ws-a/namespaces/t-tenant-w-space", strings.NewReader(body))
	req.SetPathValue("workspace_id", "ws-a")
	req.SetPathValue("namespace_id", "t-tenant-w-space")
	req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{TenantID: "tenant-a", SubjectID: "subject-a"}))
	rec := httptest.NewRecorder()
	NewTenantHandler(db).UpdateNamespace(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
