package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
