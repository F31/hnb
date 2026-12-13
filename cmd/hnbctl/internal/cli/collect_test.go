package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/F31/hnb/cmd/hnbctl/internal/toolkit"
)

// readArchive returns the decompressed text of every entry.
func readArchive(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	out := map[string]string{}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out[header.Name] = string(data)
	}
	return out
}

// 收集包必须输出身份与采集时间，且包含足够的定位证据。
func TestCollectCLIProducesIdentityAndEvidence(t *testing.T) {
	dir := t.TempDir()
	runDir := writeRun(t, dir, toolkit.PhaseFailedState, map[string]string{
		"platform-release":  "failed",
		"platform-verified": "failed",
	})
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, out, errOut := runCLI(t, "collect", "--run-dir", runDir, "--output", output,
		"--reason-codes", "PLATFORM_LOGIN_FAILED", "--remediation-ref", "docs/runbooks/platform-login.md")
	if code != ExitSuccess {
		t.Fatalf("collect failed: %d %s %s", code, out, errOut)
	}
	for _, want := range []string{"bundle=", "contentDigest=sha256:", "collectedAt=", "redacted=true"} {
		if !strings.Contains(out, want) {
			t.Fatalf("collect output missing %q: %s", want, out)
		}
	}
	entries := readArchive(t, output)
	for _, want := range []string{"bundle-identity.json", "install/run-summary.json", "diagnosis/reason-codes.json", "tool/identity.json"} {
		if _, ok := entries[want]; !ok {
			t.Fatalf("archive missing %q: %v", want, entries)
		}
	}
	// Failure localization evidence is retained.
	summary := entries["install/run-summary.json"]
	for _, want := range []string{"platform-release", "platform-verified", "failed"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("run summary missing %q: %s", want, summary)
		}
	}
	if !strings.Contains(entries["diagnosis/reason-codes.json"], "PLATFORM_LOGIN_FAILED") {
		t.Fatalf("reason codes not carried into the bundle: %s", entries["diagnosis/reason-codes.json"])
	}
	var identity struct {
		Classification string `json:"classification"`
		RetainUntil    string `json:"retainUntil"`
	}
	if err := json.Unmarshal([]byte(entries["bundle-identity.json"]), &identity); err != nil || identity.Classification != "internal" || identity.RetainUntil == "" {
		t.Fatalf("bundle identity lacks retention metadata: %+v err=%v", identity, err)
	}
	fi, err := os.Stat(output)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("archive must be private 0600: %v %v", fi, err)
	}
}

// 收集包不得覆盖已存在的文件。
func TestCollectRefusesToOverwriteArchive(t *testing.T) {
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	if code, _, _ := runCLI(t, "collect", "--output", output); code != ExitSuccess {
		t.Fatalf("first collect failed: %d", code)
	}
	code, _, _ := runCLI(t, "collect", "--output", output)
	if code == ExitSuccess {
		t.Fatal("collect overwrote an existing archive")
	}
	// The refusal must come from exclusive creation, not from a partial write.
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("existing archive was removed: %v", err)
	}
}

func TestCollectRequiresOutput(t *testing.T) {
	code, _, errOut := runCLI(t, "collect")
	if code == ExitSuccess || !strings.Contains(errOut, "--output") {
		t.Fatalf("collect without --output accepted: %d %s", code, errOut)
	}
}

func TestCollectRejectsUnknownRunDir(t *testing.T) {
	output := filepath.Join(t.TempDir(), "d.tar.gz")
	code, _, _ := runCLI(t, "collect", "--run-dir", filepath.Join(t.TempDir(), "absent"), "--output", output)
	if code == ExitSuccess {
		t.Fatal("collect with an unknown run dir reported success")
	}
	if _, err := os.Stat(output); err == nil {
		t.Fatal("collect wrote an archive despite an invalid run dir")
	}
}

func TestCollectFetchesRedactedTenantDiagnostics(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/diagnostics/summary" || r.Header.Get("Authorization") != "Bearer fixture-api-token" {
			t.Fatalf("unexpected diagnostics request: %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"schemaVersion":"diagnostics-facts/v1","tenantId":"tenant-a","outboxPending":5,"token":"must-not-leave","privateKey":"must-not-leave"}}`))
	}))
	defer server.Close()
	platformClientOverride = server.Client()
	t.Cleanup(func() { platformClientOverride = nil })
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, out, errOut := runCLI(t, "collect", "--output", output, "--console-url", server.URL, "--console-token-file", writeTokenFile(t))
	if code != ExitSuccess {
		t.Fatalf("collect failed: %d %s %s", code, out, errOut)
	}
	entries := readArchive(t, output)
	facts, ok := entries["diagnostics/platform-facts.json"]
	if !ok || !strings.Contains(facts, `"outboxPending": 5`) {
		t.Fatalf("diagnostics facts missing: %v", entries)
	}
	if strings.Contains(facts, "must-not-leave") || strings.Contains(facts, "fixture-api-token") {
		t.Fatalf("diagnostics facts leaked secret-shaped data: %s", facts)
	}
}

func TestCollectRejectsNonHTTPSUploadAndBadRetention(t *testing.T) {
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	if code, _, errOut := runCLI(t, "collect", "--output", output, "--upload-url", "http://example.com/upload"); code == ExitSuccess || !strings.Contains(errOut, "HTTPS") {
		t.Fatalf("non-HTTPS upload accepted: %d %s", code, errOut)
	}
	if _, err := os.Stat(output); err == nil {
		t.Fatal("collect wrote an archive despite an invalid upload URL")
	}
	if code, _, errOut := runCLI(t, "collect", "--output", output, "--retention", "0s"); code == ExitSuccess || !strings.Contains(errOut, "retention") {
		t.Fatalf("invalid retention accepted: %d %s", code, errOut)
	}
}

func TestCollectUploadsBundleWithDigestAndRetention(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.Header.Get("Content-Type") != "application/gzip" ||
			!strings.HasPrefix(r.Header.Get("X-HNB-Bundle-Digest"), "sha256:") ||
			r.Header.Get("X-HNB-Retain-Until") == "" {
			t.Fatalf("unexpected upload request: method=%s digest=%q retain=%q", r.Method, r.Header.Get("X-HNB-Bundle-Digest"), r.Header.Get("X-HNB-Retain-Until"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) == 0 {
			t.Fatalf("upload body empty: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	platformClientOverride = server.Client()
	t.Cleanup(func() { platformClientOverride = nil })
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, out, errOut := runCLI(t, "collect", "--output", output, "--retention", "24h", "--upload-url", server.URL)
	if code != ExitSuccess {
		t.Fatalf("collect upload failed: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "retainUntil=") {
		t.Fatalf("collect output missing retention: %s", out)
	}
}

func TestCollectRejectsLooseConsoleTokenFile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer server.Close()
	platformClientOverride = server.Client()
	t.Cleanup(func() { platformClientOverride = nil })
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture-api-token"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, _, errOut := runCLI(t, "collect", "--output", output, "--console-url", server.URL, "--console-token-file", token)
	if code == ExitSuccess || !strings.Contains(errOut, "0600") {
		t.Fatalf("loose token file accepted: %d %s", code, errOut)
	}
	if _, err := os.Stat(output); err == nil {
		t.Fatal("collect wrote an archive despite a loose token file")
	}
}

// 上传 307 跳到明文 http：必须在跳转前拒绝，且明文端点一次都不能被访问。
func TestCollectUploadRefusesRedirectToPlainHTTP(t *testing.T) {
	var plaintextHit bool
	plaintext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		plaintextHit = true
		w.WriteHeader(http.StatusCreated)
	}))
	defer plaintext.Close()
	redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plaintext.URL+"/upload", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()
	platformClientOverride = redirector.Client()
	t.Cleanup(func() { platformClientOverride = nil })

	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, _, errOut := runCLI(t, "collect", "--output", output, "--upload-url", redirector.URL)
	if code == ExitSuccess {
		t.Fatalf("upload followed a redirect to plain HTTP: %s", errOut)
	}
	if plaintextHit {
		t.Fatal("the bundle was sent to a plaintext endpoint")
	}
	if !strings.Contains(errOut, "non-HTTPS") {
		t.Fatalf("refusal did not name the cause: %s", errOut)
	}
}

// 诊断取数同理：跳转明文会把 bearer token 送出去。
func TestCollectFactsRefuseRedirectToPlainHTTP(t *testing.T) {
	var plaintextHit bool
	plaintext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		plaintextHit = true
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer plaintext.Close()
	redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plaintext.URL+"/api/v1/diagnostics/summary", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()
	platformClientOverride = redirector.Client()
	t.Cleanup(func() { platformClientOverride = nil })

	output := filepath.Join(t.TempDir(), "diagnostics.tar.gz")
	code, _, errOut := runCLI(t, "collect", "--output", output,
		"--console-url", redirector.URL, "--console-token-file", writeTokenFile(t))
	if code == ExitSuccess {
		t.Fatalf("diagnostics fetch followed a redirect to plain HTTP: %s", errOut)
	}
	if plaintextHit {
		t.Fatal("the console bearer token was sent to a plaintext endpoint")
	}
}
