package cli

import (
	"strings"
	"testing"
)

func TestFunctionalUpgradeRejectsOnlineConfig(t *testing.T) {
	_, configPath := writeExistingFixture(t)
	code, _, errOut := runCLI(t, "upgrade", "--to", "Minimal", "-f", configPath,
		"--execute", "--functional-test", "--chart-package", "chart.tgz", "--bindings", "bindings.yaml")
	if code == ExitSuccess || !strings.Contains(errOut, "existing cluster, offline artifacts and internal image registry") {
		t.Fatalf("online functional upgrade not rejected: %d %s", code, errOut)
	}
}

func TestRollbackExecutionRequiresFunctionalTest(t *testing.T) {
	_, configPath := writeExistingFixture(t)
	code, _, errOut := runCLI(t, "upgrade", "--to", "Minimal", "-f", configPath,
		"--execute", "--rollback", "--chart-package", "chart.tgz", "--bindings", "bindings.yaml")
	if code == ExitSuccess || !strings.Contains(errOut, "--rollback requires --functional-test") {
		t.Fatalf("non-functional rollback not rejected: %d %s", code, errOut)
	}
}
