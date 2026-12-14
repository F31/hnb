package etcd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const goodStatus = `{"hash":3610484607,"revision":4211,"totalKey":317,"totalSize":245760}`

// fakeRunner stands in for etcdctl. "save" writes content to the requested path,
// "restore" creates the data dir, "status" returns statusJSON.
type fakeRunner struct {
	content    []byte
	statusJSON string
	saveErr    error
	statusErr  error
	restoreErr error
	calls      []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	sub := subcommand(args)
	switch sub {
	case "save":
		if f.saveErr != nil {
			return nil, f.saveErr
		}
		target := args[len(args)-1]
		if err := os.WriteFile(target, f.content, 0o600); err != nil {
			return nil, err
		}
		return []byte("Snapshot saved at " + target + "\n"), nil
	case "status":
		if f.statusErr != nil {
			return nil, f.statusErr
		}
		return []byte(f.statusJSON), nil
	case "restore":
		for _, arg := range args {
			if strings.HasPrefix(arg, "--data-dir=") {
				if err := os.MkdirAll(strings.TrimPrefix(arg, "--data-dir="), 0o700); err != nil {
					return nil, err
				}
			}
		}
		if f.restoreErr != nil {
			return nil, f.restoreErr
		}
		return []byte("restored\n"), nil
	default:
		return nil, fmt.Errorf("unexpected subcommand %q", sub)
	}
}

func subcommand(args []string) string {
	for i, arg := range args {
		if arg == "snapshot" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func newTestExecutor(t *testing.T, runner *fakeRunner) *Executor {
	t.Helper()
	if runner.statusJSON == "" {
		runner.statusJSON = goodStatus
	}
	if runner.content == nil {
		runner.content = []byte("etcd-snapshot-bytes")
	}
	executor, err := New(Config{
		Endpoints: []string{"https://etcd-0:2379", "https://etcd-1:2379"},
		Etcdctl:   "etcdctl",
		Dir:       t.TempDir(),
		KeyRef:    "kms://hnb/backup/etcd",
		Budget:    backup.Budget{RTOSeconds: 900, RPOSeconds: 60},
		Runner:    runner,
		Now:       func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return executor
}

func TestBackupProducesVerifiedArtifact(t *testing.T) {
	runner := &fakeRunner{}
	executor := newTestExecutor(t, runner)

	art, err := executor.Backup(context.Background(), backup.Request{ClusterID: "c1", TraceID: "trace-1", RetainFor: 48 * time.Hour})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if art.Kind != backup.KindEtcd {
		t.Fatalf("kind = %q, want etcd", art.Kind)
	}
	if art.Plane != "" {
		t.Fatalf("etcd artifact must not carry a plane, got %q", art.Plane)
	}
	if err := art.Validate(); err != nil {
		t.Fatalf("artifact invalid: %v", err)
	}
	if !strings.HasPrefix(art.BackupID, "etcd-20261214T090000Z-") {
		t.Fatalf("backupId = %q, want timestamped prefix", art.BackupID)
	}
	if art.KeyRef != "kms://hnb/backup/etcd" {
		t.Fatalf("keyRef = %q, want the reference, never the key", art.KeyRef)
	}
	if got := art.RetainUntil.Sub(time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)); got != 48*time.Hour {
		t.Fatalf("retainUntil offset = %v, want 48h from request", got)
	}

	snapshot := filepath.Join(executor.cfg.Dir, art.BackupID+SnapshotSuffix)
	if _, err := os.Stat(snapshot); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("snapshot perm = %o, want 0600", perm)
		}
	}
	record, err := executor.readManifest(art.BackupID)
	if err != nil {
		t.Fatalf("manifest unreadable: %v", err)
	}
	if record.Hash != 3610484607 || record.Revision != 4211 || record.TotalKeys != 317 {
		t.Fatalf("manifest did not record status: %+v", record)
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes {
		t.Fatalf("manifest digest/size disagree with artifact")
	}
	if err := executor.Verify(context.Background(), art); err != nil {
		t.Fatalf("Verify on fresh artifact: %v", err)
	}
}

func TestBackupRejectsEmptySnapshot(t *testing.T) {
	for name, statusJSON := range map[string]string{
		"zero revision": `{"hash":1,"revision":0,"totalKey":10,"totalSize":1024}`,
		"zero keys":     `{"hash":1,"revision":9,"totalKey":0,"totalSize":0}`,
		"zero hash":     `{"hash":0,"revision":9,"totalKey":10,"totalSize":1024}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			runner := &fakeRunner{statusJSON: statusJSON}
			executor, err := New(Config{
				Endpoints: []string{"https://etcd-0:2379"},
				Dir:       dir,
				KeyRef:    "kms://hnb/backup/etcd",
				Budget:    backup.Budget{RTOSeconds: 900, RPOSeconds: 60},
				Runner:    runner,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := executor.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrSnapshotUnverified) {
				t.Fatalf("Backup err = %v, want ErrSnapshotUnverified", err)
			}
			entries, _ := os.ReadDir(dir)
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), SnapshotSuffix) || strings.HasSuffix(entry.Name(), ManifestSuffix) {
					t.Fatalf("rejected backup left %q behind", entry.Name())
				}
			}
		})
	}
}

func TestBackupPropagatesRunnerFailure(t *testing.T) {
	runner := &fakeRunner{saveErr: errors.New("connection refused")}
	executor := newTestExecutor(t, runner)
	if _, err := executor.Backup(context.Background(), backup.Request{}); err == nil {
		t.Fatal("Backup returned an artifact despite a failed snapshot save")
	}
}

func TestBackupRejectsUnparsableStatus(t *testing.T) {
	for name, statusJSON := range map[string]string{
		"not json":       `Snapshot saved at /tmp/x`,
		"missing fields": `{"revision":10}`,
		"non-numeric":    `{"hash":"abc","revision":1,"totalKey":1,"totalSize":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{statusJSON: statusJSON}
			executor := newTestExecutor(t, runner)
			if _, err := executor.Backup(context.Background(), backup.Request{}); err == nil {
				t.Fatal("Backup accepted an unparsable snapshot status")
			}
		})
	}
}

func TestStatusAcceptsKebabCase(t *testing.T) {
	status, err := parseStatus([]byte(`{"hash":"42","revision":7,"total-key":3,"total-size":4096}`))
	if err != nil {
		t.Fatalf("parseStatus: %v", err)
	}
	if status.Hash != 42 || status.Revision != 7 || status.TotalKeys != 3 || status.TotalSize != 4096 {
		t.Fatalf("status = %+v", status)
	}
}

func TestVerifyDetectsTamperedBytes(t *testing.T) {
	runner := &fakeRunner{}
	executor := newTestExecutor(t, runner)
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(executor.cfg.Dir, art.BackupID+SnapshotSuffix)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), original...)
	tampered[0] ^= 0xff
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("Verify err = %v, want ErrSnapshotUnverified", err)
	}
}

func TestVerifyDetectsSwappedSnapshotWithSameShape(t *testing.T) {
	// The bytes are a valid snapshot with the same size; only the etcd-internal
	// hash/revision differ. A digest-only check would miss this.
	runner := &fakeRunner{}
	executor := newTestExecutor(t, runner)
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	runner.statusJSON = `{"hash":999,"revision":4211,"totalKey":317,"totalSize":245760}`
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("Verify err = %v, want ErrSnapshotUnverified for a swapped snapshot", err)
	}
}

func TestVerifyDetectsArtifactManifestMismatch(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	art.Digest = "sha256:" + strings.Repeat("a", 64)
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("Verify err = %v, want ErrSnapshotUnverified", err)
	}
}

func TestVerifyRejectsNonEtcdKind(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	art.Kind = backup.KindPostgres
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrSnapshotUnverified) {
		t.Fatalf("Verify err = %v, want ErrSnapshotUnverified", err)
	}
}

func TestRestoreRefusesLiveTarget(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "live"}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("Restore err = %v, want ErrNotIsolated", err)
	}
}

func TestRestoreNeverGradesPassedBeforeSemanticChecks(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "hnb-restore-drill", Isolated: true})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatalf("etcd restore graded passed before HARD-003 3.8: %+v", result.Verdict)
	}
	if result.Verdict.Reason != backup.VerdictCheckFailed {
		t.Fatalf("verdict reason = %q, want %q", result.Verdict.Reason, backup.VerdictCheckFailed)
	}
	wantFailed := []backup.CheckKey{
		backup.CheckAuditContinuity, backup.CheckRPO, backup.CheckSecrets, backup.CheckTenantIdentity,
	}
	if len(result.Verdict.Failed) != len(wantFailed) {
		t.Fatalf("failed = %v, want %v", result.Verdict.Failed, wantFailed)
	}
	for i := range wantFailed {
		if result.Verdict.Failed[i] != wantFailed[i] {
			t.Fatalf("failed[%d] = %q, want %q", i, result.Verdict.Failed[i], wantFailed[i])
		}
	}
	if len(result.Checks) != len(backup.AllCheckKeys) {
		t.Fatalf("restore reported %d checks, want %d", len(result.Checks), len(backup.AllCheckKeys))
	}
	if result.RestoredAt.IsZero() {
		t.Fatal("restore did not record restoredAt")
	}
}

func TestRestoreFailsWhenBytesChanged(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := os.OpenFile(filepath.Join(executor.cfg.Dir, art.BackupID+SnapshotSuffix), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.Write([]byte("x")); err != nil {
		_ = handle.Close()
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "drill", Isolated: true})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatal("restore passed with tampered bytes")
	}
	if len(result.Checks) != 1 || result.Checks[0].Key != backup.CheckDataIntegrity || result.Checks[0].Outcome != backup.OutcomeFailed {
		t.Fatalf("tampered restore checks = %+v, want a single failed data_integrity", result.Checks)
	}
}

func TestRestorePropagatesRestoreFailure(t *testing.T) {
	runner := &fakeRunner{restoreErr: errors.New("disk full")}
	executor := newTestExecutor(t, runner)
	art, err := executor.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "drill", Isolated: true}); err == nil {
		t.Fatal("Restore swallowed a failed etcdctl snapshot restore")
	}
}

func TestNewFailsClosedOnBadWiring(t *testing.T) {
	cases := map[string]Config{
		"no endpoints": {Dir: "d", KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"bad endpoint": {Endpoints: []string{"not a url"}, Dir: "d", KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"no dir":       {Endpoints: []string{"https://e:2379"}, KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"bare key":     {Endpoints: []string{"https://e:2379"}, Dir: "d", KeyRef: "secretvalue", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"no budget":    {Endpoints: []string{"https://e:2379"}, Dir: "d", KeyRef: "kms://k/v"},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Fatalf("New accepted %s", name)
			}
		})
	}
}

func TestRegistryRegistersEtcdExecutor(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	registry := backup.NewRegistry()
	if err := registry.Register(executor); err != nil {
		t.Fatalf("Register: %v", err)
	}
	found, err := registry.Lookup(backup.KindEtcd)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if found.Kind() != backup.KindEtcd {
		t.Fatalf("lookup returned %q", found.Kind())
	}
	if err := registry.Register(executor); err == nil {
		t.Fatal("registry accepted a second etcd executor")
	}
}
