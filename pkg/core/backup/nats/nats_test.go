package nats

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const testKeyRef = "vault://hnb/backup/nats"

// fakeRunner answers the three CLI calls the executor makes and writes a real
// tar for `stream backup`, so digest/tar/stream-state checks are genuinely
// exercised without a NATS server.
type fakeRunner struct {
	infoJSON  string
	listJSON  string
	backupErr error
	restoreErr error
	lastRestore []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name != "nats" {
		return nil, fmt.Errorf("unexpected binary %q", name)
	}
	joined := strings.Join(args, " ")
	switch {
	case strings.Contains(joined, "stream info"):
		if f.infoJSON == "" {
			return []byte(`{"config":{"name":"ORDERS"},"state":{"messages":10,"bytes":2048,"first_seq":1,"last_seq":10}}`), nil
		}
		return []byte(f.infoJSON), nil
	case strings.Contains(joined, "stream list"):
		if f.listJSON == "" {
			return []byte(`[{"name":"ORDERS"},{"name":"BILLING"}]`), nil
		}
		return []byte(f.listJSON), nil
	case strings.Contains(joined, "stream backup"):
		if f.backupErr != nil {
			return nil, f.backupErr
		}
		// The output path is the last argument.
		path := args[len(args)-1]
		return nil, writeTar(path, "ORDERS.config", "1.blk")
	case strings.Contains(joined, "stream restore"):
		f.lastRestore = append([]string(nil), args...)
		if f.restoreErr != nil {
			return nil, f.restoreErr
		}
		return []byte("ok"), nil
	default:
		return nil, fmt.Errorf("unexpected args %q", joined)
	}
}

func writeTar(path string, names ...string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	tw := tar.NewWriter(file)
	for _, name := range names {
		payload := []byte("snapshot-" + name)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(payload)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tw.Write(payload); err != nil {
			return err
		}
	}
	return tw.Close()
}

func newTestExecutor(t *testing.T, runner Runner) (*Executor, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{
		ServerURL: "nats://hnb:secret@nats.example:4222",
		Dir:       dir,
		KeyRef:    testKeyRef,
		Budget:    backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		Runner:    runner,
		Now:       func() time.Time { return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) },
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e, dir
}

func makeBackup(t *testing.T, e *Executor) backup.Artifact {
	t.Helper()
	art, err := e.Backup(context.Background(), backup.Request{Scope: "ORDERS", ClusterID: "c1"})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	return art
}

func TestNewRejectsUnsafeWiring(t *testing.T) {
	base := Config{ServerURL: "nats://h:4222", Dir: "/d", KeyRef: testKeyRef, Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}}
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"no scheme", func(c *Config) { c.ServerURL = "h:4222" }},
		{"no dir", func(c *Config) { c.Dir = " " }},
		{"plaintext key", func(c *Config) { c.KeyRef = "supersecret" }},
		{"no budget", func(c *Config) { c.Budget = backup.Budget{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected config rejection")
			}
		})
	}
}

func TestBackupRequiresExplicitStream(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	if _, err := e.Backup(context.Background(), backup.Request{ClusterID: "c1"}); !errors.Is(err, ErrStreamRequired) {
		t.Fatalf("expected ErrStreamRequired, got %v", err)
	}
}

func TestBackupRejectsEmptyStreamState(t *testing.T) {
	runner := &fakeRunner{infoJSON: `{"config":{"name":"ORDERS"},"state":{"messages":0,"bytes":0,"first_seq":0,"last_seq":0}}`}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{Scope: "ORDERS"}); !errors.Is(err, ErrStreamStateUnusable) {
		t.Fatalf("expected ErrStreamStateUnusable, got %v", err)
	}
}

func TestBackupRejectsNameMismatchInProbe(t *testing.T) {
	runner := &fakeRunner{infoJSON: `{"config":{"name":"OTHER"},"state":{"messages":1,"bytes":1,"first_seq":1,"last_seq":1}}`}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{Scope: "ORDERS"}); err == nil {
		t.Fatal("expected mismatch rejection")
	}
}

func TestBackupRejectsFakeTar(t *testing.T) {
	runner := &fakeRunner{backupErr: errors.New("cli failed")}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{Scope: "ORDERS"}); err == nil {
		t.Fatal("expected backup failure to propagate")
	}
}

func TestBackupKeepsCredentialsOutOfManifest(t *testing.T) {
	e, dir := newTestExecutor(t, &fakeRunner{})
	art := makeBackup(t, e)
	payload, err := os.ReadFile(filepath.Join(dir, art.BackupID+ManifestSuffix))
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, leak := range []string{"secret", "nats://hnb:", "@nats.example"} {
		if strings.Contains(text, leak) {
			t.Fatalf("manifest leaked %q: %s", leak, text)
		}
	}
	// Only the bare host survives.
	var record manifest
	if err := json.Unmarshal(payload, &record); err != nil {
		t.Fatal(err)
	}
	if record.SourceHost != "nats.example:4222" {
		t.Fatalf("sourceHost = %q", record.SourceHost)
	}
}

func TestVerifyDetectsTamperedBytes(t *testing.T) {
	e, dir := newTestExecutor(t, &fakeRunner{})
	art := makeBackup(t, e)
	path := filepath.Join(dir, art.BackupID+BackupSuffix)
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	payload[len(payload)-1] ^= 0xff
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("expected tamper detection, got %v", err)
	}
}

func TestVerifyDetectsSwappedEntrySet(t *testing.T) {
	e, dir := newTestExecutor(t, &fakeRunner{})
	art := makeBackup(t, e)
	// Replace the tar with a different but structurally valid one, then rewrite
	// the manifest digest/size so only the entry-set cross-check can catch it.
	path := filepath.Join(dir, art.BackupID+BackupSuffix)
	if err := writeTar(path, "OTHER.config", "9.blk"); err != nil {
		t.Fatal(err)
	}
	digest, size, err := fileDigest(path)
	if err != nil {
		t.Fatal(err)
	}
	mpath := filepath.Join(dir, art.BackupID+ManifestSuffix)
	raw, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	var record manifest
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	record.Digest, record.SizeBytes = digest, size
	updated, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mpath, updated, 0o600); err != nil {
		t.Fatal(err)
	}
	art.Digest, art.SizeBytes = digest, size
	if err := e.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("expected entry-set detection, got %v", err)
	}
}

func TestVerifyDetectsStreamNameMismatch(t *testing.T) {
	e, dir := newTestExecutor(t, &fakeRunner{})
	art := makeBackup(t, e)
	mpath := filepath.Join(dir, art.BackupID+ManifestSuffix)
	raw, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	var record manifest
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	record.Stream.Stream = "BILLING"
	updated, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mpath, updated, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("expected stream-name detection, got %v", err)
	}
}

func TestRestoreRefusesLiveTarget(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	if _, err := e.Restore(context.Background(), backup.Artifact{}, backup.RestoreRequest{Isolated: false}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("expected ErrNotIsolated, got %v", err)
	}
}

func TestRestoreRefusesSameServer(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	if _, err := e.Restore(context.Background(), backup.Artifact{}, backup.RestoreRequest{
		Isolated: true,
		Target:   "nats://backup:pass@nats.example:4222",
	}); !errors.Is(err, ErrSameTarget) {
		t.Fatalf("expected ErrSameTarget, got %v", err)
	}
}

func TestRestoreNeverGradesPassedBeforeSemanticChecks(t *testing.T) {
	runner := &fakeRunner{}
	e, _ := newTestExecutor(t, runner)
	art := makeBackup(t, e)
	result, err := e.Restore(context.Background(), art, backup.RestoreRequest{
		Isolated: true,
		Target:   "nats://hnb:secret@restore.example:4222",
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatal("restore must not grade passed before 3.8 semantic checks")
	}
	if len(runner.lastRestore) == 0 {
		t.Fatal("expected restore CLI call against isolated target")
	}
}

func TestStreamsParsesBothFormats(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	streams, err := e.Streams(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 2 || streams[0] != "BILLING" || streams[1] != "ORDERS" {
		t.Fatalf("streams = %v", streams)
	}
}

func TestParseStreamInfoAcceptsFlatShape(t *testing.T) {
	state, err := parseStreamInfo([]byte(`{"name":"ORDERS","messages":"3","bytes":"7","firstSeq":1,"lastSeq":3}`), "ORDERS")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.verify(); err != nil {
		t.Fatalf("flat shape should verify: %v", err)
	}
}

func TestRegistryRegistersNATSEncoding(t *testing.T) {
	registry := backup.NewRegistry()
	e, _ := newTestExecutor(t, &fakeRunner{})
	if err := registry.Register(e); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := registry.Register(e); err == nil {
		t.Fatal("duplicate registration must be rejected")
	}
	got, err := registry.Lookup(backup.KindNATS)
	if err != nil || got != e {
		t.Fatalf("Lookup = %v, %v", got, err)
	}
}
