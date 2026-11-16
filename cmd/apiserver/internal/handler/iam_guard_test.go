package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/F31/hnb/pkg/iam"
)

func TestRequirePlatformUserAdminRejectsTenantAdmin(t *testing.T) {
	for _, tenant := range []string{"tenant-a", "default"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
		req = req.WithContext(iam.WithTrustedContext(req.Context(), iam.TrustedContext{SubjectID: "s", TenantID: tenant}))
		rec := httptest.NewRecorder()
		if allowed := requirePlatformUserAdmin(rec, req); allowed != (tenant == "default") {
			t.Fatalf("tenant %s allowed=%v status=%d", tenant, allowed, rec.Code)
		}
	}
}

func TestRefreshCookieIsHttpOnlyAndAuthScoped(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	setRefreshCookie(rec, req, "refresh-value")
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %+v", cookies)
	}
	cookie := cookies[0]
	if cookie.Name != refreshCookieName || !cookie.HttpOnly || cookie.Path != "/api/v1/auth" || cookie.MaxAge != 86400 {
		t.Fatalf("cookie = %+v", cookie)
	}
}
