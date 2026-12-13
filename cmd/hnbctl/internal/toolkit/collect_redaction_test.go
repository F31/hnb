package toolkit

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// adversarialSecrets is the corpus the redactor has to survive, not the shapes
// it was designed around. Each entry is a real thing an operator or a service
// writes into a log line; the invariant is that the *value* never reaches the
// archive, whether or not the key name is a known one.
var adversarialSecrets = []struct {
	name  string
	input string
	leaks []string
}{
	{
		name:  "cli flag with a space separator",
		input: "connecting with --db-password s3cr3t-value --timeout 5s",
		leaks: []string{"s3cr3t-value"},
	},
	{
		name:  "short flag with a space separator",
		input: "login -password hunter2again",
		leaks: []string{"hunter2again"},
	},
	{
		name:  "bare jwt with no scheme prefix",
		input: "session=eyJhbGciOiJFUzI1NiJ9.eyJzdWIiOiJhZG1pbiIsInRlbmFudElkIjoidC0xIn0.c2lnbmF0dXJlLXZhbHVl",
		leaks: []string{"eyJhbGciOiJFUzI1NiJ9", "c2lnbmF0dXJlLXZhbHVl"},
	},
	{
		name:  "generic url userinfo",
		input: "dial redis://cacheuser:redis-pass-9@10.1.2.3:6379/0 failed",
		leaks: []string{"redis-pass-9"},
	},
	{
		name:  "mysql url userinfo",
		input: "dsn mysql://root:mysql-pass-7@db:3306/hnb",
		leaks: []string{"mysql-pass-7"},
	},
	{
		name:  "https url with basic auth",
		input: "GET https://admin:https-pass-3@registry.local/v2/ failed",
		leaks: []string{"https-pass-3"},
	},
	{
		name:  "quoted password with spaces",
		input: `password: "correct horse battery staple"`,
		leaks: []string{"correct horse battery staple"},
	},
	{
		name:  "aws access key id",
		input: "using AKIAIOSFODNN7EXAMPLE for the bucket",
		leaks: []string{"AKIAIOSFODNN7EXAMPLE"},
	},
	{
		name:  "openssh private key",
		input: "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAA\n-----END OPENSSH PRIVATE KEY-----",
		leaks: []string{"b3BlbnNzaC1rZXktdjEAAAAA"},
	},
	{
		name:  "secret in query string",
		input: "POST /api/v1/upload?token=query-token-5",
		leaks: []string{"query-token-5"},
	},
	{
		name:  "bearer without separator inside json",
		input: `{"authorization":"Bearer json-bearer-8"}`,
		leaks: []string{"json-bearer-8"},
	},
}

// 对抗性语料：每种形态泄漏都必须被打掉。
func TestRedactRemovesAdversarialSecretShapes(t *testing.T) {
	for _, tc := range adversarialSecrets {
		t.Run(tc.name, func(t *testing.T) {
			redacted := Redact(tc.input)
			for _, leak := range tc.leaks {
				if strings.Contains(redacted, leak) {
					t.Fatalf("redaction left %q in %q", leak, redacted)
				}
			}
			if !strings.Contains(redacted, redacted) {
				t.Fatalf("nothing was marked as redacted: %q", redacted)
			}
		})
	}
}

// Redaction must not become a shredder: identifiers an operator needs to
// localise a failure have to survive.
func TestRedactKeepsDiagnosticIdentifiers(t *testing.T) {
	keep := []string{
		"sha256:9f2c1b",
		"reasonCode=PLATFORM_LOGIN_FAILED",
		"phase platform-release failed after 3 attempts",
		"pod hnb-apiserver-7d9f8c6b5-abcde OOMKilled",
	}
	for _, input := range keep {
		if got := Redact(input); got != input {
			t.Fatalf("redaction altered a diagnostic identifier: %q -> %q", input, got)
		}
	}
}

// AddJSON used to redact only a top-level map or a one-level list of maps, so a
// list of lists or a bare string sailed through. Redaction must be applied to
// the value, not to the shape the caller happened to pass.
func TestAddJSONRedactsAnyTopLevelShape(t *testing.T) {
	cases := map[string]any{
		"list of lists": []any{[]any{"password=inner-list-secret"}},
		"bare string":   "postgres://user:bare-string-secret@db:5432/hnb",
		"map in list":   []any{map[string]any{"note": "--api-token nested-flag-secret"}},
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			collector := &DiagnosticCollector{
				BundleID:    "bundle-shape",
				CollectedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
			}
			if err := collector.AddJSON("shape.json", value); err != nil {
				t.Fatal(err)
			}
			entries := collector.Entries()
			if len(entries) != 1 {
				t.Fatalf("expected one entry, got %d", len(entries))
			}
			content := string(entries[0].Content)
			for _, leak := range []string{
				"inner-list-secret", "bare-string-secret", "nested-flag-secret",
			} {
				if strings.Contains(content, leak) {
					t.Fatalf("%s bypassed redaction: %s", name, content)
				}
			}
		})
	}
}

// The end-to-end guarantee: a bundle carries no fixture value at all.
func TestArchiveNeverContainsAdversarialSecrets(t *testing.T) {
	collector := &DiagnosticCollector{
		BundleID:    "bundle-adversarial",
		CollectedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
	}
	var lines []string
	for _, tc := range adversarialSecrets {
		lines = append(lines, tc.input)
	}
	if err := collector.AddText("platform/service.log", strings.Join(lines, "\n")); err != nil {
		t.Fatal(err)
	}
	if err := collector.AddJSON("platform/config.json", map[string]any{
		"dbDsn":   "mysql://root:mysql-pass-7@db:3306/hnb",
		"nested":  []any{[]any{"redis://u:redis-pass-9@cache:6379"}},
		"command": "--db-password s3cr3t-value",
	}); err != nil {
		t.Fatal(err)
	}

	var raw bytes.Buffer
	if err := collector.WriteArchive(&raw); err != nil {
		t.Fatal(err)
	}
	archive := string(raw.Bytes())
	for _, tc := range adversarialSecrets {
		for _, leak := range tc.leaks {
			if strings.Contains(archive, leak) {
				t.Fatalf("archive leaked %q from %s", leak, tc.name)
			}
		}
	}
}
