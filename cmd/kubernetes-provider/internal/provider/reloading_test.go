package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReloadingMultiExecutorReloadsChangedKubeconfig(t *testing.T) {
	dir := t.TempDir()
	targetID := "47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc"
	targetDir := filepath.Join(dir, targetID)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(targetDir, "kubeconfig")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	builds := 0
	router := NewReloadingMultiExecutor(&recordingExecutor{}, "", "default", false, dir, func(string) (ExecutorAPI, error) {
		builds++
		return &recordingExecutor{}, nil
	})
	execution := ExecutionContext{Inputs: map[string]any{"target_id": targetID}}
	for i := 0; i < 2; i++ {
		if _, err := router.Execute(context.Background(), execution); err != nil {
			t.Fatal(err)
		}
	}
	if builds != 1 {
		t.Fatalf("builds after unchanged file = %d", builds)
	}
	if err := os.WriteFile(path, []byte("two-two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := router.Execute(context.Background(), execution); err != nil {
		t.Fatal(err)
	}
	if builds != 2 {
		t.Fatalf("builds after changed file = %d", builds)
	}
	if err := os.RemoveAll(targetDir); err != nil {
		t.Fatal(err)
	}
	if _, err := router.Execute(context.Background(), execution); err == nil {
		t.Fatal("expected removed target to be rejected")
	}
}

type namedExecutor struct {
	name   string
	inputs map[string]any
}

func (e *namedExecutor) Execute(_ context.Context, execution ExecutionContext) (Result, error) {
	e.inputs = execution.Inputs
	return Result{Outputs: map[string]any{"executor": e.name}}, nil
}

func TestReloadingMultiExecutorSelectsTenantCredential(t *testing.T) {
	dir := t.TempDir()
	targetID := "47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc"
	targetDir := filepath.Join(dir, targetID)
	if err := os.MkdirAll(filepath.Join(targetDir, "tenants", "tenant-b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(targetDir, "kubeconfig"),
		filepath.Join(targetDir, "tenants", "tenant-b", "kubeconfig"),
	} {
		if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	router := NewReloadingMultiExecutor(&namedExecutor{name: "default-cluster"}, "", "default", true, dir, func(path string) (ExecutorAPI, error) {
		if strings.Contains(path, "tenant-b") {
			return &namedExecutor{name: "tenant-b"}, nil
		}
		return &namedExecutor{name: "target-default"}, nil
	})
	for tenant, want := range map[string]string{"default": "target-default", "tenant-b": "tenant-b"} {
		result, err := router.Execute(context.Background(), ExecutionContext{TenantID: tenant, Inputs: map[string]any{"target_id": targetID}})
		if err != nil {
			t.Fatalf("tenant %s: %v", tenant, err)
		}
		if result.Outputs["executor"] != want {
			t.Fatalf("tenant %s executor = %v, want %s", tenant, result.Outputs["executor"], want)
		}
	}
	if _, err := router.Execute(context.Background(), ExecutionContext{TenantID: "tenant-c", Inputs: map[string]any{"target_id": targetID}}); err == nil {
		t.Fatal("expected isolation error for tenant without a credential")
	}
}
