package iam

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func testAuditEvent(outcome, reason, peer string, at time.Time) MTLSAuditEvent {
	return MTLSAuditEvent{
		Side:         "server",
		Outcome:      outcome,
		ReasonCode:   reason,
		PeerIdentity: peer,
		ObservedAt:   at,
	}
}

func TestOpenMTLSAuditFileSinkWritesJSONLinesAndSyncs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mtls-audit.jsonl")
	sink, err := OpenMTLSAuditFileSink(path)
	if err != nil {
		t.Fatalf("open sink: %v", err)
	}
	at := time.Date(2026, 12, 15, 3, 4, 5, 123456789, time.FixedZone("UTC+8", 8*3600))
	events := []MTLSAuditEvent{
		testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, at),
		{Side: "client", Outcome: PeerOutcomeDeny, ReasonCode: PeerReasonPeerCertUntrusted, ObservedAt: at},
	}
	for _, event := range events {
		if err := sink.Write(event); err != nil {
			t.Fatalf("write event: %v", err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("close sink: %v", err)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("second close must be idempotent: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines=%d, want 2: %q", len(lines), string(raw))
	}
	for i, line := range lines {
		var record MTLSAuditRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("line %d is not valid JSON: %v", i, err)
		}
		if record.SchemaVersion != MTLSAuditSchemaVersion {
			t.Fatalf("line %d schemaVersion=%q", i, record.SchemaVersion)
		}
		if record.ReasonCode != events[i].ReasonCode || record.Outcome != events[i].Outcome || record.Side != events[i].Side {
			t.Fatalf("line %d record=%+v, want %+v", i, record, events[i])
		}
		if record.PeerIdentity != events[i].PeerIdentity {
			t.Fatalf("line %d peer=%q", i, record.PeerIdentity)
		}
		if !record.ObservedAt.Equal(at) || record.ObservedAt.Location() != time.UTC {
			t.Fatalf("line %d observedAt=%v, want UTC %v", i, record.ObservedAt, at.UTC())
		}
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat audit file: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("audit file mode=%o, want 600", perm)
		}
	}
}

func TestMTLSAuditFileSinkRejectsInvalidEventsAndClosedSink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mtls-audit.jsonl")
	sink, err := OpenMTLSAuditFileSink(path)
	if err != nil {
		t.Fatalf("open sink: %v", err)
	}
	valid := testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, time.Now().UTC())
	cases := []struct {
		name  string
		event MTLSAuditEvent
	}{
		{"missing time", MTLSAuditEvent{Side: "server", Outcome: PeerOutcomeObserved, ReasonCode: PeerReasonNotAllowed}},
		{"unknown side", func() MTLSAuditEvent { e := valid; e.Side = "proxy"; return e }()},
		{"unknown outcome", func() MTLSAuditEvent { e := valid; e.Outcome = "bypass"; return e }()},
		{"unknown reason", func() MTLSAuditEvent { e := valid; e.ReasonCode = "PEER_WILDCARD"; return e }()},
	}
	for _, tc := range cases {
		if err := sink.Write(tc.event); !errors.Is(err, ErrMTLSAudit) {
			t.Fatalf("%s: err=%v, want ErrMTLSAudit", tc.name, err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("close sink: %v", err)
	}
	if err := sink.Write(valid); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("write after close err=%v, want ErrMTLSAudit", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	if len(raw) != 0 {
		t.Fatalf("invalid/closed writes changed the file: %q", string(raw))
	}
}

func TestMTLSAuditFileSinkRejectsDirectoryAndSymlink(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenMTLSAuditFileSink(dir); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("directory err=%v, want ErrMTLSAudit", err)
	}
	if _, err := OpenMTLSAuditFileSink("relative/audit.jsonl"); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("relative path err=%v, want ErrMTLSAudit", err)
	}
	if _, err := OpenMTLSAuditFileSink(" "); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("blank path err=%v, want ErrMTLSAudit", err)
	}
	target := filepath.Join(dir, "target.jsonl")
	link := filepath.Join(dir, "link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable in this environment: %v", err)
	}
	if _, err := OpenMTLSAuditFileSink(link); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("symlink err=%v, want ErrMTLSAudit", err)
	}
}

func TestMTLSAuditFileSinkConcurrentAppendIsLineAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.jsonl")
	sink, err := OpenMTLSAuditFileSink(path)
	if err != nil {
		t.Fatalf("open sink: %v", err)
	}
	const writers, perWriter = 16, 4
	var wg sync.WaitGroup
	errCh := make(chan error, writers*perWriter)
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				event := testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, time.Now().UTC())
				errCh <- sink.Write(event)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	if err := sink.Close(); err != nil {
		t.Fatalf("close sink: %v", err)
	}
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent write failed: %v", err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != writers*perWriter {
		t.Fatalf("lines=%d, want %d", len(lines), writers*perWriter)
	}
	for i, line := range lines {
		var record MTLSAuditRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("line %d is torn: %v", i, err)
		}
	}
}

func TestOpenMTLSAuditFromEnvRequiresFileInEnforceMode(t *testing.T) {
	if _, _, err := OpenMTLSAuditFromEnv(nil, nil); err == nil {
		t.Fatal("nil getenv must fail closed")
	}
	enforce := envMap(map[string]string{MTLSEnvMode: string(MTLSModeEnforce)})
	if _, _, err := OpenMTLSAuditFromEnv(enforce, nil); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("enforce without audit file err=%v, want ErrMTLSAudit", err)
	}
	path := filepath.Join(t.TempDir(), "enforce.jsonl")
	values := map[string]string{MTLSEnvMode: string(MTLSModeEnforce), MTLSEnvAuditFile: path}
	hook, closeFn, err := OpenMTLSAuditFromEnv(envMap(values), nil)
	if err != nil {
		t.Fatalf("enforce with audit file: %v", err)
	}
	if hook == nil || closeFn == nil {
		t.Fatal("enforce audit hook/closer must not be nil")
	}
	if err := hook(testAuditEvent(PeerOutcomeDeny, PeerReasonNotAllowed, clientID, time.Now().UTC())); err != nil {
		t.Fatalf("hook write: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Fatalf("close: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), PeerReasonNotAllowed) {
		t.Fatalf("audit file raw=%q err=%v", string(raw), err)
	}
}

func TestOpenMTLSAuditFromEnvAuditOnlyLogsWithoutFile(t *testing.T) {
	var lines []string
	logf := func(format string, _ ...any) { lines = append(lines, format) }
	values := map[string]string{MTLSEnvMode: string(MTLSModeAuditOnly)}
	hook, closeFn, err := OpenMTLSAuditFromEnv(envMap(values), logf)
	if err != nil {
		t.Fatalf("audit-only without file: %v", err)
	}
	if hook == nil || closeFn == nil {
		t.Fatal("audit-only hook/closer must not be nil")
	}
	if err := hook(testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, time.Now().UTC())); err != nil {
		t.Fatalf("log hook returned error: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("log lines=%v, want one", lines)
	}
	if err := closeFn(); err != nil {
		t.Fatalf("no-op close: %v", err)
	}
}

func TestOpenMTLSAuditFromEnvWritesFileAndLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	var logged int
	logf := func(string, ...any) { logged++ }
	values := map[string]string{
		MTLSEnvMode:      string(MTLSModeAuditOnly),
		MTLSEnvAuditFile: path,
	}
	hook, closeFn, err := OpenMTLSAuditFromEnv(envMap(values), logf)
	if err != nil {
		t.Fatalf("open audit from env: %v", err)
	}
	if err := hook(testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, time.Now().UTC())); err != nil {
		t.Fatalf("hook write: %v", err)
	}
	if logged != 1 {
		t.Fatalf("logged=%d, want 1", logged)
	}
	if err := closeFn(); err != nil {
		t.Fatalf("close: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	var record MTLSAuditRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("audit file is not one JSON record: %v", err)
	}
	if record.ReasonCode != PeerReasonNotAllowed || record.Outcome != PeerOutcomeObserved {
		t.Fatalf("record=%+v", record)
	}
}

func TestOpenMTLSAuditFromEnvRejectsAuditFileWithoutIdentityConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orphan.jsonl")
	if _, _, err := OpenMTLSAuditFromEnv(envMap(map[string]string{MTLSEnvAuditFile: path}), nil); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("orphan audit file err=%v, want ErrMTLSAudit", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan audit file must not be created: stat err=%v", err)
	}
}

func TestOpenMTLSAuditFromEnvFailsClosedOnBadAuditPath(t *testing.T) {
	values := map[string]string{
		MTLSEnvMode:      string(MTLSModeAuditOnly),
		MTLSEnvAuditFile: filepath.Join(t.TempDir(), "missing-dir", "audit.jsonl"),
	}
	if _, _, err := OpenMTLSAuditFromEnv(envMap(values), nil); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("unopenable audit file err=%v, want ErrMTLSAudit", err)
	}
}

func TestMTLSAuditFileSinkRotationPreservesEveryRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	sink, err := OpenMTLSAuditFileSinkWithRotation(path, MTLSAuditRotation{MaxBytes: 700, Retention: 100})
	if err != nil {
		t.Fatalf("open rotating sink: %v", err)
	}
	const total = 25
	for i := 0; i < total; i++ {
		event := testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed,
			fmt.Sprintf("peer-%03d", i), time.Now().UTC())
		if err := sink.Write(event); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) < 3 {
		t.Fatalf("expected multiple rotated files, got %d", len(entries))
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if int64(len(raw)) > 700 {
			t.Fatalf("%s size=%d exceeds max bytes", entry.Name(), len(raw))
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var record MTLSAuditRecord
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				t.Fatalf("%s has torn line: %v", entry.Name(), err)
			}
			if seen[record.PeerIdentity] {
				t.Fatalf("duplicated record %q", record.PeerIdentity)
			}
			seen[record.PeerIdentity] = true
		}
	}
	if len(seen) != total {
		t.Fatalf("records preserved=%d, want %d", len(seen), total)
	}
}

func TestMTLSAuditFileSinkRotationPrunesToRetentionAndKeepsUnrelatedFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	unrelated := filepath.Join(dir, "audit.jsonl.keep")
	if err := os.WriteFile(unrelated, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("write unrelated: %v", err)
	}
	sink, err := OpenMTLSAuditFileSinkWithRotation(path, MTLSAuditRotation{MaxBytes: 400, Retention: 2})
	if err != nil {
		t.Fatalf("open rotating sink: %v", err)
	}
	for i := 0; i < 40; i++ {
		event := testAuditEvent(PeerOutcomeObserved, PeerReasonAllowed,
			fmt.Sprintf("peer-%03d", i), time.Now().UTC())
		if err := sink.Write(event); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var rotated []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "audit.jsonl.") {
			if name == "audit.jsonl.keep" {
				continue
			}
			if mtlsAuditRotatedSuffix.MatchString(strings.TrimPrefix(name, "audit.jsonl.")) {
				rotated = append(rotated, name)
			}
		}
	}
	if len(rotated) != 2 {
		t.Fatalf("rotated files=%v, want exactly retention=2", rotated)
	}
	raw, err := os.ReadFile(unrelated)
	if err != nil || string(raw) != "keep\n" {
		t.Fatalf("unrelated file changed: raw=%q err=%v", string(raw), err)
	}
}

func TestMTLSAuditFileSinkRotationFailureFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("removing an open file is not supported on Windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	sink, err := OpenMTLSAuditFileSinkWithRotation(path, MTLSAuditRotation{MaxBytes: 100, Retention: 2})
	if err != nil {
		t.Fatalf("open rotating sink: %v", err)
	}
	defer sink.Close()
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove spool path: %v", err)
	}
	event := testAuditEvent(PeerOutcomeObserved, PeerReasonNotAllowed, clientID, time.Now().UTC())
	if err := sink.Write(event); err != nil {
		t.Fatalf("first write (before rotation) should succeed: %v", err)
	}
	if err := sink.Write(event); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("rotation failure err=%v, want ErrMTLSAudit", err)
	}
	if err := sink.Write(event); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("write after rotation failure err=%v, want ErrMTLSAudit", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed rotation must not create a successor spool: stat err=%v", err)
	}
}

func TestMTLSAuditRotationEnvValidation(t *testing.T) {
	dir := t.TempDir()
	base := map[string]string{
		MTLSEnvMode:      string(MTLSModeAuditOnly),
		MTLSEnvAuditFile: filepath.Join(dir, "audit.jsonl"),
	}
	invalid := []map[string]string{
		{MTLSEnvAuditMaxBytes: "0"},
		{MTLSEnvAuditMaxBytes: "-1"},
		{MTLSEnvAuditMaxBytes: "abc"},
		{MTLSEnvAuditRetention: "0"},
		{MTLSEnvAuditRetention: "1.5"},
		{MTLSEnvAuditMaxBytes: "1024", MTLSEnvAuditRetention: "0"},
	}
	for _, extra := range invalid {
		values := map[string]string{}
		for k, v := range base {
			values[k] = v
		}
		for k, v := range extra {
			values[k] = v
		}
		if _, _, err := OpenMTLSAuditFromEnv(envMap(values), nil); !errors.Is(err, ErrMTLSAudit) {
			t.Fatalf("invalid rotation env %v err=%v, want ErrMTLSAudit", extra, err)
		}
	}
	orphan := map[string]string{
		MTLSEnvMode:          string(MTLSModeAuditOnly),
		MTLSEnvAuditMaxBytes: "1024",
	}
	if _, _, err := OpenMTLSAuditFromEnv(envMap(orphan), nil); !errors.Is(err, ErrMTLSAudit) {
		t.Fatalf("rotation override without audit file err=%v, want ErrMTLSAudit", err)
	}
	values := map[string]string{}
	for k, v := range base {
		values[k] = v
	}
	values[MTLSEnvAuditMaxBytes] = "400"
	values[MTLSEnvAuditRetention] = "1"
	hook, closeFn, err := OpenMTLSAuditFromEnv(envMap(values), nil)
	if err != nil {
		t.Fatalf("valid rotation env: %v", err)
	}
	event := testAuditEvent(PeerOutcomeObserved, PeerReasonAllowed, clientID, time.Now().UTC())
	for i := 0; i < 8; i++ {
		if err := hook(event); err != nil {
			t.Fatalf("hook write %d: %v", i, err)
		}
	}
	if err := closeFn(); err != nil {
		t.Fatalf("close: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "audit.jsonl.*"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("rotated files=%v err=%v, want exactly retention=1", matches, err)
	}
}
