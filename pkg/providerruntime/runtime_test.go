package providerruntime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type testRole struct {
	name string
	err  error
}

func (r testRole) Name() string                  { return r.name }
func (r testRole) Run(ctx context.Context) error { return r.err }

func TestRunRolesFailsClosed(t *testing.T) {
	if err := RunRoles(context.Background(), testRole{name: "ok"}, testRole{name: "bad", err: errors.New("boom")}); err == nil {
		t.Fatal("role failure was ignored")
	}
	if err := RunRoles(context.Background()); err == nil {
		t.Fatal("empty role set accepted")
	}
}

func TestHealthMux(t *testing.T) {
	mux := HealthMux(func() error { return errors.New("not ready") })
	for path, want := range map[string]int{"/healthz": http.StatusOK, "/readyz": http.StatusServiceUnavailable} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
	}
}

func TestWriteExecuteFailure(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteExecuteFailure(rec, http.StatusBadGateway, ExecuteResponse{IdempotencyKey: "idem"}, "failed", "PROVIDER_ERROR")
	if rec.Code != http.StatusBadGateway || rec.Body.Len() == 0 {
		t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRoleFunc(t *testing.T) {
	called := false
	role := RoleFunc{RoleName: "x", RunFunc: func(context.Context) error { called = true; return nil }}
	if role.Name() != "x" {
		t.Fatalf("name = %s", role.Name())
	}
	if err := role.Run(context.Background()); err != nil || !called {
		t.Fatalf("role func did not run: %v", err)
	}
}
