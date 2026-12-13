package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/hnbctl/internal/toolkit"
)

// runCollect exports a redacted support bundle. Every entry is constructed from
// typed, already-sanitized facts; free-form text is redacted before storage.
func runCollect(_ context.Context, env *Env, args []string) Result {
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var runDir, output, reasonCodes, remediationRef, consoleURL, consoleTokenFile, uploadURL string
	var consoleTimeout, retention time.Duration
	fs.StringVar(&runDir, "run-dir", "", "private install run directory")
	fs.StringVar(&output, "output", "", "output archive path (exclusive create, 0600)")
	fs.StringVar(&reasonCodes, "reason-codes", "", "comma-separated reason codes to include")
	fs.StringVar(&remediationRef, "remediation-ref", "", "runbook reference for the failure")
	fs.StringVar(&consoleURL, "console-url", "", "console API HTTPS origin for tenant diagnostics facts")
	fs.StringVar(&consoleTokenFile, "console-token-file", "", "private file holding the console bearer token")
	fs.DurationVar(&consoleTimeout, "console-timeout", 10*time.Second, "console diagnostics request timeout")
	fs.DurationVar(&retention, "retention", toolkit.DefaultBundleRetention, "bundle retention before expiry (max 90d)")
	fs.StringVar(&uploadURL, "upload-url", "", "HTTPS pre-signed URL for bundle transfer")
	if err := fs.Parse(args); err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	if fs.NArg() != 0 {
		return fail(ReasonInvalidConfig, "unexpected collect arguments")
	}
	if output == "" {
		return fail(ReasonInvalidConfig, "--output is required")
	}
	if strings.TrimSpace(output) == "" {
		return fail(ReasonInvalidConfig, "--output must name a file")
	}
	if (consoleURL == "") != (consoleTokenFile == "") {
		return fail(ReasonInvalidConfig, "--console-url and --console-token-file must be supplied together")
	}
	if retention <= 0 || retention > toolkit.MaxBundleRetention {
		return fail(ReasonInvalidConfig, "retention must be between 1ns and 90d")
	}
	if uploadURL != "" {
		parsed, err := url.Parse(uploadURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return fail(ReasonInvalidConfig, "--upload-url must be an HTTPS URL without userinfo")
		}
	}
	now := time.Now().UTC()

	bundleID, err := newBundleID()
	if err != nil {
		return fail(ReasonOutputFailed, "cannot generate bundle identity")
	}
	collector := &toolkit.DiagnosticCollector{BundleID: bundleID, CollectedAt: now, RetainUntil: now.Add(retention)}

	// Install run facts (phases, digests) when a run directory is supplied.
	if runDir != "" {
		run, err := toolkit.LoadRunState(runDir)
		if err != nil {
			return fail(ReasonInvalidConfig, err.Error())
		}
		collector.RunID = run.RunID
		phases := make([]map[string]any, 0, len(run.Phases))
		for name, phase := range run.Phases {
			if phase == nil {
				continue
			}
			phases = append(phases, map[string]any{
				"phase": name, "state": phase.State, "reasonCode": phase.ReasonCode,
				"attempts": phase.Attempts,
			})
		}
		if err := collector.AddJSON("install/run-summary.json", map[string]any{
			"runId": run.RunID, "configDigest": run.ConfigDigest, "lockDigest": run.LockDigest,
			"routingMode": run.RoutingMode, "ownership": run.Ownership,
			"status": run.Status, "startedAt": run.StartedAt, "phases": phases,
		}); err != nil {
			return fail(ReasonOutputFailed, err.Error())
		}
	} else {
		if err := collector.AddText("install/run-summary.txt", "no install run directory supplied"); err != nil {
			return fail(ReasonOutputFailed, err.Error())
		}
	}

	// Capability matrix and tool identity support failure localization.
	if err := collector.AddJSON("tool/identity.json", map[string]any{
		"toolVersion": VersionString,
		"collectedAt": time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		return fail(ReasonOutputFailed, err.Error())
	}

	codes := []string{}
	for _, code := range strings.Split(reasonCodes, ",") {
		if trimmed := strings.TrimSpace(code); trimmed != "" {
			codes = append(codes, trimmed)
		}
	}
	if err := collector.AddJSON("diagnosis/reason-codes.json", map[string]any{
		"reasonCodes": codes, "remediationRef": remediationRef,
	}); err != nil {
		return fail(ReasonOutputFailed, err.Error())
	}

	if consoleURL != "" {
		facts, err := fetchDiagnosticsFacts(consoleURL, consoleTokenFile, consoleTimeout)
		if err != nil {
			return fail(ReasonOutputFailed, err.Error())
		}
		if err := collector.AddJSON("diagnostics/platform-facts.json", facts); err != nil {
			return fail(ReasonOutputFailed, err.Error())
		}
	}

	if err := collector.WriteArchiveFile(output); err != nil {
		return fail(ReasonOutputFailed, err.Error())
	}
	identity := collector.Identity()
	if uploadURL != "" {
		if err := uploadBundle(uploadURL, output, identity.ContentDigest, identity.RetainUntil); err != nil {
			return fail(ReasonOutputFailed, err.Error())
		}
	}
	fmt.Fprintf(env.Stdout, "bundle=%s contentDigest=%s collectedAt=%s retainUntil=%s redacted=%v entries=%d\n",
		identity.BundleID, identity.ContentDigest, identity.CollectedAt.Format(time.RFC3339),
		identity.RetainUntil.Format(time.RFC3339), identity.Redacted, len(identity.EntryPaths))
	return success("")

}

// httpsOnlyClient keeps a caller-supplied transport (tests inject a TLS trust
// store) while forcing HTTPS on every hop. Following a redirect to plain HTTP
// would put the archive, or the console bearer token, on the wire in clear text,
// and the initial URL check cannot see that.
func httpsOnlyClient(base *http.Client, timeout time.Duration) *http.Client {
	client := &http.Client{Timeout: timeout}
	if base != nil {
		client.Transport = base.Transport
		if base.Timeout > 0 {
			client.Timeout = base.Timeout
		}
	}
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if request.URL.Scheme != "https" {
			return fmt.Errorf("refusing to follow a redirect to a non-HTTPS endpoint")
		}
		if len(via) >= 5 {
			return fmt.Errorf("too many diagnostics redirects")
		}
		return nil
	}
	return client
}

func uploadBundle(endpoint, archive, digest string, retainUntil time.Time) error {
	data, err := os.ReadFile(archive)
	if err != nil {
		return fmt.Errorf("cannot read diagnostics archive for upload")
	}
	request, err := http.NewRequest(http.MethodPut, endpoint, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("diagnostics upload request is invalid")
	}
	request.Header.Set("Content-Type", "application/gzip")
	request.Header.Set("X-HNB-Bundle-Digest", digest)
	request.Header.Set("X-HNB-Retain-Until", retainUntil.UTC().Format(time.RFC3339))
	client := httpsOnlyClient(platformClientOverride, 30*time.Second)
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("diagnostics upload failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("diagnostics upload returned HTTP %d", response.StatusCode)
	}
	return nil
}

func fetchDiagnosticsFacts(baseURL, tokenFile string, timeout time.Duration) (json.RawMessage, error) {
	if !strings.HasPrefix(baseURL, "https://") {
		return nil, fmt.Errorf("--console-url must be an HTTPS origin")
	}
	info, err := os.Stat(tokenFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("console token file must be a private regular file (0600)")
	}
	token, err := os.ReadFile(tokenFile)
	if err != nil || strings.TrimSpace(string(token)) == "" {
		return nil, fmt.Errorf("console token file is unavailable")
	}
	client := httpsOnlyClient(platformClientOverride, timeout)
	request, err := http.NewRequest(http.MethodGet, strings.TrimSuffix(baseURL, "/")+"/api/v1/diagnostics/summary", nil)
	if err != nil {
		return nil, fmt.Errorf("console diagnostics request is invalid")
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("console diagnostics request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("console diagnostics returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("console diagnostics body is unreadable")
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || len(envelope.Data) == 0 {
		return nil, fmt.Errorf("console diagnostics response is invalid")
	}
	return envelope.Data, nil
}

func newBundleID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
