package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/F31/hnb/pkg/supplychain"
)

type executeFixture struct {
	dir, chart, bindings, lock, kubeconfig, config string
}

// buildInstallExecuteFixture creates the certified existing-cluster fixture
// with fixture helm/kubectl binaries on PATH.
func buildInstallExecuteFixture(t *testing.T) executeFixture {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, bin, "helm", "#!/bin/sh\ncat <<'EOF'\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: hnb-fixture\ndata:\n  ok: \"true\"\nEOF\n")
	writeExecutable(t, bin, "kubectl", "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	chart := filepath.Join(dir, "hnb.tgz")
	writeChartPackage(t, chart)
	chartBytes, err := os.ReadFile(chart)
	if err != nil {
		t.Fatal(err)
	}
	chartDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(chartBytes))

	kubeconfig := filepath.Join(dir, "fixture-kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte("fixture-only"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "release.lock.yaml")
	lockBody := "schemaVersion: release-lock/v1\nreleaseId: fixture\nreleaseVersion: test\n" +
		"images:\n  - name: portal\n    ref: registry.invalid/portal:v1\n    digest: sha256:" + strings.Repeat("a", 64) + "\n    manifestDigest: sha256:" + strings.Repeat("c", 64) + "\n    platform: linux/amd64\n" +
		"charts:\n  - name: hnb\n    version: 0.1.0\n    digest: " + chartDigest + "\n" +
		"compatibility:\n  os: [ubuntu-24.04]\n  arch: [amd64]\n  profiles: [Minimal]\n"
	if err := os.WriteFile(lock, []byte(lockBody), 0o600); err != nil {
		t.Fatal(err)
	}
	bindings := filepath.Join(dir, "bindings.yaml")
	if err := os.WriteFile(bindings, []byte("portal:\n  db:\n    existingSecret: hnb-platform-pg\n    secretKey: dsn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return executeFixture{dir: dir, chart: chart, bindings: bindings, lock: lock, kubeconfig: kubeconfig}
}

// buildUpgradeExecuteFixture creates the Minimal->Minimal certified upgrade
// fixture with fixture helm/kubectl binaries on PATH.
func buildUpgradeExecuteFixture(t *testing.T) executeFixture {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, bin, "helm", "#!/bin/sh\ncat <<'EOF'\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: hnb-upgrade-fixture\ndata:\n  ok: \"true\"\nEOF\n")
	writeExecutable(t, bin, "kubectl", "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	chart := filepath.Join(dir, "hnb.tgz")
	writeChartPackage(t, chart)
	chartBytes, err := os.ReadFile(chart)
	if err != nil {
		t.Fatal(err)
	}
	chartDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(chartBytes))

	kubeconfig := filepath.Join(dir, "fixture-kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte("fixture-only"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "release.lock.yaml")
	lockBody := "schemaVersion: release-lock/v1\nreleaseId: fixture\nreleaseVersion: 0.1.0\n" +
		"images:\n  - name: portal\n    ref: registry.invalid/portal:v1\n    digest: sha256:" + strings.Repeat("a", 64) + "\n    manifestDigest: sha256:" + strings.Repeat("c", 64) + "\n    platform: linux/amd64\n" +
		"charts:\n  - name: hnb\n    version: 0.1.0\n    digest: " + chartDigest + "\n" +
		"supportedUpgrades:\n  - {from: Minimal, to: Minimal}\n" +
		"compatibility:\n  os: [ubuntu-24.04]\n  arch: [amd64]\n  profiles: [Minimal]\n"
	if err := os.WriteFile(lock, []byte(lockBody), 0o600); err != nil {
		t.Fatal(err)
	}
	draft, err := templateConfig("existing", "Minimal")
	if err != nil {
		t.Fatal(err)
	}
	draft = strings.Replace(draft, "releaseLock: ./release.lock.yaml", "releaseLock: "+lock, 1)
	draft = strings.Replace(draft, "kubeconfigFile: \"\"", "kubeconfigFile: "+kubeconfig, 1)
	draft = strings.Replace(draft, "publicBaseURL: \"\"", "publicBaseURL: https://fixture.invalid", 1)
	draft = strings.Replace(draft, "existingSecret: \"\"", "existingSecret: fixture-tls", 1)
	draft = strings.Replace(draft, "className: \"\"", "className: fixture-storage", 1)
	configPath := filepath.Join(dir, "hnb.yaml")
	if err := os.WriteFile(configPath, []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	bindings := filepath.Join(dir, "bindings.yaml")
	if err := os.WriteFile(bindings, []byte("portal:\n  db:\n    existingSecret: hnb-platform-pg\n    secretKey: dsn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return executeFixture{dir: dir, chart: chart, bindings: bindings, lock: lock, kubeconfig: kubeconfig, config: configPath}
}

func installExecuteArgs(fx executeFixture, runs string, extra ...string) []string {
	args := []string{"install", "--kubeconfig", fx.kubeconfig, "--domain", "fixture.invalid",
		"--tls-secret", "fixture-tls", "--storage-class", "fixture-storage",
		"--lock", fx.lock, "--runs-dir", runs, "--format", "json",
		"--execute", "--chart-package", fx.chart, "--bindings", fx.bindings,
		"--workload", "Deployment/portal"}
	return append(args, extra...)
}

func TestInstallExecuteSupplyChainNotEvaluatedByDefault(t *testing.T) {
	fx := buildInstallExecuteFixture(t)
	runs := filepath.Join(fx.dir, "runs-default")
	code, out, errOut := runCLI(t, installExecuteArgs(fx, runs)...)
	if code != ExitSuccess {
		t.Fatalf("default execute failed: %d %s %s", code, out, errOut)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["supplyChainGate"] != "not-evaluated" {
		t.Fatalf("supplyChainGate=%v, want not-evaluated", doc["supplyChainGate"])
	}
	if executed, _ := doc["executionAuthorized"].(bool); !executed {
		t.Fatalf("default execute did not run: %s", out)
	}
}

func TestInstallExecuteSupplyChainPassesWithValidEvidence(t *testing.T) {
	fx := buildInstallExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, nil)
	runs := filepath.Join(fx.dir, "runs-valid")
	code, out, errOut := runCLI(t, installExecuteArgs(fx, runs, "--supply-chain-evidence", evidence)...)
	if code != ExitSuccess {
		t.Fatalf("install execute with valid evidence failed: %d %s %s", code, out, errOut)
	}
	var doc struct {
		ExecutionAuthorized bool   `json:"executionAuthorized"`
		SupplyChainGate     string `json:"supplyChainGate"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.ExecutionAuthorized || doc.SupplyChainGate != "passed" {
		t.Fatalf("unexpected install execute document: %+v", doc)
	}
}

func TestInstallExecuteSupplyChainFailsClosedBeforeRun(t *testing.T) {
	fx := buildInstallExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, func(b *supplychain.EvidenceBundle) {
		b.Images[0].Signature.Signature[0] ^= 0xff
	})
	runs := filepath.Join(fx.dir, "runs-invalid")
	code, out, errOut := runCLI(t, installExecuteArgs(fx, runs, "--supply-chain-evidence", evidence)...)
	if code == ExitSuccess {
		t.Fatalf("install execute accepted failed supply-chain evidence: %s", out)
	}
	if !strings.Contains(errOut, supplychain.ReasonSignatureInvalid) {
		t.Fatalf("stderr missing %s: %s", supplychain.ReasonSignatureInvalid, errOut)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("failed preflight created history run directory: %v", err)
	}
}

func TestInstallExecuteSupplyChainRejectsEvidenceWithoutExecute(t *testing.T) {
	fx := buildInstallExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, nil)
	args := []string{"install", "--kubeconfig", fx.kubeconfig, "--domain", "fixture.invalid",
		"--tls-secret", "fixture-tls", "--storage-class", "fixture-storage",
		"--lock", fx.lock, "--plan", "--supply-chain-evidence", evidence}
	code, out, errOut := runCLI(t, args...)
	if code != ExitUsage {
		t.Fatalf("evidence without --execute accepted: %d %s %s", code, out, errOut)
	}
}

func TestInstallBootstrapExecuteSupplyChainFailsClosedBeforeRun(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(key, []byte("fixture-only-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "release.lock.yaml")
	lockBody := "schemaVersion: release-lock/v1\nreleaseId: fixture\nreleaseVersion: test\n" +
		"images:\n  - name: fixture\n    ref: registry.invalid/fixture:v1\n    digest: sha256:" + strings.Repeat("a", 64) + "\n" +
		"compatibility:\n  os: [ubuntu-24.04]\n  arch: [amd64]\n  kubernetesVersions: [1.36.5]\n  profiles: [Minimal]\n"
	if err := os.WriteFile(lock, []byte(lockBody), 0o600); err != nil {
		t.Fatal(err)
	}
	evidence := buildSupplyChainEvidence(t, lock, func(b *supplychain.EvidenceBundle) {
		b.Images[0].Trivy.Report = testTrivyReport(t, b.Images[0].Image.Name, "CRITICAL")
	})
	runs := filepath.Join(dir, "runs-bootstrap")
	args := []string{"install", "--host", "192.0.2.10", "--ssh-key", key,
		"--domain", "fixture.invalid", "--tls-secret", "fixture-tls", "--storage-class", "fixture-storage",
		"--lock", lock, "--runs-dir", runs, "--execute", "--supply-chain-evidence", evidence}
	code, out, errOut := runCLI(t, args...)
	if code == ExitSuccess {
		t.Fatalf("bootstrap execute accepted failed supply-chain evidence: %s", out)
	}
	if !strings.Contains(errOut, supplychain.ReasonTrivyVulnerabilityBlocked) {
		t.Fatalf("stderr missing %s: %s", supplychain.ReasonTrivyVulnerabilityBlocked, errOut)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("failed bootstrap preflight created run directory: %v", err)
	}
}

func upgradeExecuteArgs(fx executeFixture, runs string, extra ...string) []string {
	args := []string{"upgrade", "-f", fx.config, "--to", "Minimal", "--execute",
		"--chart-package", fx.chart, "--bindings", fx.bindings,
		"--workload", "Deployment/apiserver", "--runs-dir", runs, "--format", "json"}
	return append(args, extra...)
}

func TestUpgradeExecuteSupplyChainNotEvaluatedByDefault(t *testing.T) {
	fx := buildUpgradeExecuteFixture(t)
	runs := filepath.Join(fx.dir, "runs-default")
	code, out, errOut := runCLI(t, upgradeExecuteArgs(fx, runs)...)
	if code != ExitSuccess {
		t.Fatalf("default upgrade failed: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "supplyChain=not-evaluated") {
		t.Fatalf("upgrade output missing default supplyChain state: %s", out)
	}
}

func TestUpgradeExecuteSupplyChainPassesWithValidEvidence(t *testing.T) {
	fx := buildUpgradeExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, nil)
	runs := filepath.Join(fx.dir, "runs-valid")
	code, out, errOut := runCLI(t, upgradeExecuteArgs(fx, runs, "--supply-chain-evidence", evidence)...)
	if code != ExitSuccess {
		t.Fatalf("upgrade with valid evidence failed: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "supplyChain=passed") {
		t.Fatalf("upgrade output missing passed supplyChain state: %s", out)
	}
}

func TestUpgradeExecuteSupplyChainFailsClosedBeforeRun(t *testing.T) {
	fx := buildUpgradeExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, func(b *supplychain.EvidenceBundle) {
		b.Images[0].Signature.Signature[0] ^= 0xff
	})
	runs := filepath.Join(fx.dir, "runs-invalid")
	code, out, errOut := runCLI(t, upgradeExecuteArgs(fx, runs, "--supply-chain-evidence", evidence)...)
	if code == ExitSuccess {
		t.Fatalf("upgrade accepted failed supply-chain evidence: %s", out)
	}
	if !strings.Contains(errOut, supplychain.ReasonSignatureInvalid) {
		t.Fatalf("stderr missing %s: %s", supplychain.ReasonSignatureInvalid, errOut)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("failed preflight created upgrade run directory: %v", err)
	}
}

func TestUpgradeExecuteSupplyChainRejectsEvidenceWithoutExecute(t *testing.T) {
	fx := buildUpgradeExecuteFixture(t)
	evidence := buildSupplyChainEvidence(t, fx.lock, nil)
	args := []string{"upgrade", "-f", fx.config, "--to", "Minimal", "--supply-chain-evidence", evidence}
	code, out, errOut := runCLI(t, args...)
	if code != ExitUsage {
		t.Fatalf("evidence without --execute accepted: %d %s %s", code, out, errOut)
	}
}
