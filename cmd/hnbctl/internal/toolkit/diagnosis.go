package toolkit

import (
	"regexp"
	"time"
)

// secretPattern matches common secret shapes so diagnostics can be redacted.
// The list is deliberately adversarial: these are the shapes operators and
// services actually write into logs, not the ones a happy-path fixture uses.
var secretPatterns = []*regexp.Regexp{
	// Flags whose value is separated by a space (`--db-password hunter2`). The
	// key=value rule below never matches these, so without this they leak whole.
	regexp.MustCompile(`(?i)--?(?:[a-z0-9][a-z0-9_-]*)?(password|passwd|pwd|secret|token|api[-_]?key|private[-_]?key)\s+\S+`),
	// key=value / key: value. Allows a quoted JSON key and a quoted value so
	// `"authorization":"Bearer abc"` is consumed whole instead of up to a space.
	regexp.MustCompile(`(?i)(password|passwd|pwd|secret|token|api[-_]?key|private[-_]?key|authorization|bearer)"?\s*[=:]\s*(?:"[^"]*"|'[^']*'|\S+)`),
	regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)kubeconfig`),
	// Any URL carrying userinfo, not just the two backends shipped today: a
	// redis/mysql/registry DSN leaks exactly the way a postgres one does.
	regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.\-]*://[^\s"'/@:]+:[^\s"'/@]+@[^\s"']+`),
	regexp.MustCompile(`(?i)postgres(ql)?://[^\s"']+`),
	regexp.MustCompile(`(?i)nats://[^\s"']+`),
	// Bare JWTs, which land in logs without a `Bearer` prefix.
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\b`),
	// Cloud access key ids.
	regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
}

const redacted = "[REDACTED]"

// Redact removes common secret forms from diagnostics and normal terminal output.
func Redact(input string) string {
	out := input
	for _, pattern := range secretPatterns {
		out = pattern.ReplaceAllString(out, redacted)
	}
	return out
}

// DiagnosisBundle describes a collected support archive. It never contains
// plaintext credentials, kubeconfigs, tokens or customer data.
type DiagnosisBundle struct {
	SchemaVersion  string    `yaml:"schemaVersion" json:"schemaVersion"`
	BundleID       string    `yaml:"bundleId" json:"bundleId"`
	RunID          string    `yaml:"runId" json:"runId"`
	CollectedAt    time.Time `yaml:"collectedAt" json:"collectedAt"`
	Redacted       bool      `yaml:"redacted" json:"redacted"`
	EntryPaths     []string  `yaml:"entryPaths" json:"entryPaths"`
	ReasonCodes    []string  `yaml:"reasonCodes" json:"reasonCodes"`
	RemediationRef string    `yaml:"remediationRef" json:"remediationRef"`
}

// sensitiveKey matches diagnostic map keys whose values should be dropped.
var sensitiveKey = regexp.MustCompile(`(?i)(password|passwd|pwd|secret|token|api[-_]?key|private[-_]?key|authorization|kubeconfig|dsn|url)`)

// RedactValue redacts an arbitrary decoded-JSON value in place and returns it.
// It exists so callers cannot accidentally redact only the JSON shapes they
// expected: a list of lists or a bare string is as leaky as a map.
func RedactValue(v any) any {
	switch typed := v.(type) {
	case string:
		return Redact(typed)
	case map[string]any:
		RedactMap(typed)
		return typed
	case []any:
		for i, item := range typed {
			typed[i] = RedactValue(item)
		}
		return typed
	}
	return v
}

// RedactMap redacts sensitive values in a nested map (used for diagnostics).
// Sensitive keys have their entire value dropped regardless of shape.
func RedactMap(input map[string]any) {
	for k, child := range input {
		if sensitiveKey.MatchString(k) {
			input[k] = redacted
			continue
		}
		input[k] = RedactValue(child)
	}
}
