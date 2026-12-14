package harbor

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

const testKeyRef = "vault://hnb/backup/harbor"

// fakeRunner answers pg_dump / tar / pg_restore. It writes a real PGDMP-shaped
// dump and a real object tar so the integrity logic is genuinely exercised.
type fakeRunner struct {
	dump         []byte // if set, written instead of a valid PGDMP dump
	objectTar    []byte // if set, written instead of a valid object tar
	dumpErr      error
	objectErr    error
	restoreErr   error
	lastRestore  []string
	lastObjectOp []string
}

func defaultDump() []byte {
	// PGDMP magic followed by a body larger than minMetadataDumpBytes.
	body := append([]byte("PGDMP"), []byte(strings.Repeat("m", minMetadataDumpBytes+256))...)
	return body
}

func defaultObjectTar(t *testing.T) []byte {
	t.Helper()
	// Build a tar in memory via a temp file, then read it back.
	tmp := filepath.Join(t.TempDir(), "o.tar")
	file, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(file)
	for _, name := range []string{"repository/blobs/sha256:abc", "repository/manifests/latest"} {
		payload := []byte("blob-" + name)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(payload)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	switch {
	case name == "pg_dump" || strings.Contains(name, "pg_dump"):
		if f.dumpErr != nil {
			return nil, f.dumpErr
		}
		path := argAfter(args, "--file")
		payload := f.dump
		if payload == nil {
			payload = defaultDump()
		}
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			return nil, err
		}
		return nil, nil
	case name == "tar" || strings.Contains(name, "tar"):
		f.lastObjectOp = append([]string(nil), args...)
		if f.objectErr != nil {
			return nil, f.objectErr
		}
		path := argAfter(args, "-cf")
		payload := f.objectTar
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			return nil, err
		}
		return nil, nil
	case name == "pg_restore" || strings.Contains(name, "pg_restore"):
		f.lastRestore = append([]string(nil), args...)
		if f.restoreErr != nil {
			return nil, f.restoreErr
		}
		return []byte("ok"), nil
	default:
		return nil, fmt.Errorf("unexpected binary %q", name)
	}
}

func argAfter(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func newTestExecutor(t *testing.T, runner Runner) (*Executor, string) {
	t.Helper()
	dir := t.TempDir()
	sourceDir := filepath.Join(dir, "live-objects")
	if err := os.MkdirAll(sourceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	scratchDir := filepath.Join(dir, "scratch-objects")
	cfg := Config{
		MetadataDSN:        "postgres://harbor:secret@harbor-db:5432/registry?sslmode=disable",
		ObjectSource:       sourceDir,
		ScratchMetadataDSN: "postgres://restore:secret@harbor-restore:5432/registry?sslmode=disable",
		ScratchObjectDir:   scratchDir,
		Dir:                filepath.Join(dir, "bundles"),
		KeyRef:             testKeyRef,
		Budget:             backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		Runner:             runner,
		Now:                func() time.Time { return time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC) },
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e, scratchDir
}

func makeBackup(t *testing.T, e *Executor, objectTar []byte) backup.Artifact {
	t.Helper()
	ctx := context.Background()
	// Set the object tar on the fake if it is one.
	if runner, ok := e.cfg.Runner.(*fakeRunner); ok && objectTar != nil {
		runner.objectTar = objectTar
	}
	art, err := e.Backup(ctx, backup.Request{ClusterID: "c1"})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	return art
}

func TestNewRejectsUnsafeWiring(t *testing.T) {
	base := Config{
		MetadataDSN: "postgres://h:5432/r", ObjectSource: "/o", Dir: "/d",
		KeyRef: testKeyRef, Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1},
	}
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"no metadata dsn", func(c *Config) { c.MetadataDSN = "" }},
		{"no object source", func(c *Config) { c.ObjectSource = "" }},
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

func TestBackupRejectsScope(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	if _, err := e.Backup(context.Background(), backup.Request{Scope: "platform"}); !errors.Is(err, ErrScopeNotAllowed) {
		t.Fatalf("expected ErrScopeNotAllowed, got %v", err)
	}
}

func TestBackupRejectsFakeDump(t *testing.T) {
	runner := &fakeRunner{dump: []byte("<html>not a dump</html>")}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrBundleUnverified) {
		t.Fatalf("expected ErrBundleUnverified, got %v", err)
	}
}

func TestBackupRejectsTruncatedDump(t *testing.T) {
	runner := &fakeRunner{dump: []byte("PGDMP")}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrBundleUnverified) {
		t.Fatalf("expected size-floor rejection, got %v", err)
	}
}

func TestBackupRejectsEmptyObjectTar(t *testing.T) {
	runner := &fakeRunner{objectTar: []byte("not a tar")}
	e, _ := newTestExecutor(t, runner)
	if _, err := e.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrBundleUnverified) {
		t.Fatalf("expected empty-object rejection, got %v", err)
	}
}

func TestBackupKeepsCredentialsOutOfManifest(t *testing.T) {
	runner := &fakeRunner{}
	e, _ := newTestExecutor(t, runner)
	art := makeBackup(t, e, defaultObjectTar(t))
	payload, err := os.ReadFile(filepath.Join(e.cfg.Dir, art.BackupID+ManifestSuffix))
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	// Bare host:port is legitimate provenance; username, password and the DSN
	// scheme must never appear.
	for _, leak := range []string{"secret", "postgres://", "harbor@", "@harbor-db"} {
		if strings.Contains(text, leak) {
			t.Fatalf("manifest leaked %q: %s", leak, text)
		}
	}
	if !strings.Contains(text, `"metadataHost": "harbor-db:5432"`) {
		t.Fatal("expected redacted host:port provenance in manifest")
	}
}

func TestVerifyDetectsTamperedBundle(t *testing.T) {
	runner := &fakeRunner{}
	e, _ := newTestExecutor(t, runner)
	art := makeBackup(t, e, defaultObjectTar(t))
	path := filepath.Join(e.cfg.Dir, art.BackupID+BundleSuffix)
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	payload[len(payload)-1] ^= 0xff
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(context.Background(), art); !errors.Is(err, ErrBundleUnverified) {
		t.Fatalf("expected tamper detection, got %v", err)
	}
}

func TestVerifyDetectsSwappedInnerHalf(t *testing.T) {
	runner := &fakeRunner{}
	e, _ := newTestExecutor(t, runner)
	art := makeBackup(t, e, defaultObjectTar(t))

	// Rebuild the outer bundle with a different object half, then rewrite ONLY
	// the outer digest/size in artifact+manifest. Inner per-half cross-checks
	// must catch the swap.
	members, err := readBundle(filepath.Join(e.cfg.Dir, art.BackupID+BundleSuffix))
	if err != nil {
		t.Fatal(err)
	}
	otherObject := strings.Repeat("x", len(members[ObjectMember]))
	bundlePath := filepath.Join(e.cfg.Dir, art.BackupID+BundleSuffix)
	if err := writeByteBundle(bundlePath, map[string][]byte{
		MetadataMember: members[MetadataMember],
		ObjectMember:   []byte(otherObject),
	}); err != nil {
		t.Fatal(err)
	}
	digest, size, err := fileDigest(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	mpath := filepath.Join(e.cfg.Dir, art.BackupID+ManifestSuffix)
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
	if err := e.Verify(context.Background(), art); !errors.Is(err, ErrBundleUnverified) {
		t.Fatalf("expected inner-half swap detection, got %v", err)
	}
}

func TestRestoreRefusesLiveTarget(t *testing.T) {
	e, _ := newTestExecutor(t, &fakeRunner{})
	if _, err := e.Restore(context.Background(), backup.Artifact{}, backup.RestoreRequest{Isolated: false}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("expected ErrNotIsolated, got %v", err)
	}
}

func TestRestoreRefusesSameTarget(t *testing.T) {
	runner := &fakeRunner{}
	e, _ := newTestExecutor(t, runner)
	e.cfg.ScratchMetadataDSN = e.cfg.MetadataDSN
	if _, err := e.Restore(context.Background(), backup.Artifact{}, backup.RestoreRequest{Isolated: true}); !errors.Is(err, ErrSameTarget) {
		t.Fatalf("expected ErrSameTarget, got %v", err)
	}
}

func TestRestoreNeverGradesPassedBeforeSemanticChecks(t *testing.T) {
	runner := &fakeRunner{}
	e, scratch := newTestExecutor(t, runner)
	art := makeBackup(t, e, defaultObjectTar(t))
	result, err := e.Restore(context.Background(), art, backup.RestoreRequest{Isolated: true, Target: "harbor-restore"})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatal("restore must not grade passed before 3.8 semantic checks")
	}
	if len(runner.lastRestore) == 0 {
		t.Fatal("expected pg_restore call into scratch metadata")
	}
	// The object half must have landed in the isolated scratch dir.
	if _, err := os.Stat(filepath.Join(scratch, "repository", "blobs")); err != nil {
		t.Fatalf("object half not restored into scratch dir: %v", err)
	}
}

func TestRegistryRegistersHarborExecutor(t *testing.T) {
	registry := backup.NewRegistry()
	e, _ := newTestExecutor(t, &fakeRunner{})
	if err := registry.Register(e); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := registry.Register(e); err == nil {
		t.Fatal("duplicate registration must be rejected")
	}
	got, err := registry.Lookup(backup.KindHarbor)
	if err != nil || got != e {
		t.Fatalf("Lookup = %v, %v", got, err)
	}
}
