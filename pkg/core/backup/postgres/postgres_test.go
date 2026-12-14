package postgres

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	readyProbe   = "replica|on|cp %p /archive/%f|f|0/16B3748\n"
	notReadyPITR = "replica|off||f|0/16B3748\n"
)

// fakeRunner stands in for pg_dump/psql/pg_restore.
type fakeRunner struct {
	dumpContent []byte
	dumpErr     error
	psqlOut     string
	psqlErr     error
	restoreErr  error
	calls       []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	switch {
	case strings.Contains(name, "pg_dump"):
		if f.dumpErr != nil {
			return nil, f.dumpErr
		}
		target := ""
		for i, arg := range args {
			if arg == "--file" && i+1 < len(args) {
				target = args[i+1]
			}
		}
		if target == "" {
			return nil, errors.New("fake pg_dump: no --file")
		}
		if err := os.WriteFile(target, f.dumpContent, 0o600); err != nil {
			return nil, err
		}
		return nil, nil
	case strings.Contains(name, "psql"):
		if f.psqlErr != nil {
			return nil, f.psqlErr
		}
		return []byte(f.psqlOut), nil
	case strings.Contains(name, "pg_restore"):
		if f.restoreErr != nil {
			return nil, f.restoreErr
		}
		return nil, nil
	default:
		return nil, errors.New("fake runner: unexpected command " + name)
	}
}

func newTestExecutor(t *testing.T, runner *fakeRunner) *Executor {
	t.Helper()
	if runner.dumpContent == nil {
		runner.dumpContent = []byte("PGDMP\x01\x0e\x00fake-custom-archive")
	}
	if runner.psqlOut == "" {
		runner.psqlOut = readyProbe
	}
	executor, err := New(Config{
		Planes: map[backup.Plane]PlaneConfig{
			backup.PlanePlatform: {SourceDSN: "postgresql://app:secret@pg-platform:5432/platform", Database: "platform", ScratchDSN: "postgresql://app:secret@pg-restore:5432/platform_scratch"},
			backup.PlaneMarket:   {SourceDSN: "postgresql://app:secret@pg-market:5432/market", Database: "market", ScratchDSN: "postgresql://app:secret@pg-restore:5432/market_scratch"},
			backup.PlaneArtifact: {SourceDSN: "postgresql://app:secret@pg-artifact:5432/artifact", Database: "artifact", ScratchDSN: "postgresql://app:secret@pg-restore:5432/artifact_scratch"},
		},
		Dir:    t.TempDir(),
		KeyRef: "kms://hnb/backup/postgres",
		Budget: backup.Budget{RTOSeconds: 900, RPOSeconds: 3600},
		Runner: runner,
		Now:    func() time.Time { return time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return executor
}

func TestBackupPlaneProducesVerifiedArtifact(t *testing.T) {
	runner := &fakeRunner{}
	executor := newTestExecutor(t, runner)

	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform", RetainFor: 48 * time.Hour})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if art.Kind != backup.KindPostgres || art.Plane != backup.PlanePlatform {
		t.Fatalf("artifact = kind %q plane %q", art.Kind, art.Plane)
	}
	if err := art.Validate(); err != nil {
		t.Fatalf("artifact invalid: %v", err)
	}
	if !strings.HasPrefix(art.BackupID, "pg-platform-20261214T093000Z-") {
		t.Fatalf("backupId = %q", art.BackupID)
	}
	record, err := executor.readManifest(art.BackupID)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if !record.PITR.Ready {
		t.Fatalf("PITR should be ready from the probe: %+v", record.PITR)
	}
	if record.PITR.CurrentLSN != "0/16B3748" {
		t.Fatalf("manifest did not record the LSN: %+v", record.PITR)
	}
	if record.SourceHost != "pg-platform" {
		t.Fatalf("sourceHost = %q, want pg-platform", record.SourceHost)
	}
	// The DSN carries a password; the sidecar must never carry it.
	payload, err := os.ReadFile(filepath.Join(executor.cfg.Dir, art.BackupID+ManifestSuffix))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "secret") {
		t.Fatalf("manifest leaked the DSN password:\n%s", payload)
	}
	if err := executor.Verify(context.Background(), art); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestBackupRequiresExplicitPlane(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	if _, err := executor.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrPlaneRequired) {
		t.Fatalf("err = %v, want ErrPlaneRequired", err)
	}
	if _, err := executor.Backup(context.Background(), backup.Request{Scope: "all"}); !errors.Is(err, ErrPlaneUnknown) {
		t.Fatalf("err = %v, want ErrPlaneUnknown for scope=all", err)
	}
}

func TestBackupRejectsNonPGDMPFile(t *testing.T) {
	runner := &fakeRunner{dumpContent: []byte("<html>502 Bad Gateway</html>")}
	executor := newTestExecutor(t, runner)
	_, err := executor.Backup(context.Background(), backup.Request{Scope: "market"})
	if !errors.Is(err, ErrDumpUnverified) {
		t.Fatalf("err = %v, want ErrDumpUnverified", err)
	}
	entries, _ := os.ReadDir(executor.cfg.Dir)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), DumpSuffix) || strings.HasSuffix(entry.Name(), ManifestSuffix) {
			t.Fatalf("rejected dump left %q behind", entry.Name())
		}
	}
}

func TestBackupFailsWhenPITRProbeIsUnreadable(t *testing.T) {
	// An unreadable probe must abort the backup: recording "PITR ready" without
	// evidence would be a false claim in the artifact.
	runner := &fakeRunner{psqlOut: "replica|on\n"}
	executor := newTestExecutor(t, runner)
	if _, err := executor.Backup(context.Background(), backup.Request{Scope: "artifact"}); err == nil {
		t.Fatal("Backup accepted a 2-field PITR probe")
	}
}

func TestBackupRecordsNotReadyPITRWithoutFailing(t *testing.T) {
	// A logical dump is valid even when archiving is off; it just cannot be
	// replayed. Ready=false must be recorded, not hidden.
	runner := &fakeRunner{psqlOut: notReadyPITR}
	executor := newTestExecutor(t, runner)
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	record, err := executor.readManifest(art.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	if record.PITR.Ready {
		t.Fatalf("PITR reported ready with archive_mode=off: %+v", record.PITR)
	}
	if record.PITR.ArchiveMode != "off" {
		t.Fatalf("manifest lost the archive_mode observation: %+v", record.PITR)
	}
}

func TestBackupPropagatesDumpFailure(t *testing.T) {
	runner := &fakeRunner{dumpErr: errors.New("could not connect")}
	executor := newTestExecutor(t, runner)
	if _, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"}); err == nil {
		t.Fatal("Backup returned an artifact despite a failed pg_dump")
	}
}

func TestVerifyDetectsTamperedDump(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := os.OpenFile(filepath.Join(executor.cfg.Dir, art.BackupID+DumpSuffix), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrDumpUnverified) {
		t.Fatalf("err = %v, want ErrDumpUnverified", err)
	}
}

func TestVerifyDetectsPlaneSwap(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	art.Plane = backup.PlaneMarket
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrDumpUnverified) {
		t.Fatalf("err = %v, want ErrDumpUnverified for a plane swap", err)
	}
}

func TestVerifyRejectsNonPostgresKind(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	art.Kind = backup.KindEtcd
	art.Plane = ""
	if err := executor.Verify(context.Background(), art); !errors.Is(err, ErrDumpUnverified) {
		t.Fatalf("err = %v, want ErrDumpUnverified", err)
	}
}

func TestRestoreRefusesLiveTarget(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "live"}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("err = %v, want ErrNotIsolated", err)
	}
}

func TestRestoreRequiresScratchDSN(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	executor.cfg.Planes[backup.PlanePlatform] = PlaneConfig{
		SourceDSN: "postgresql://app:secret@pg-platform:5432/platform",
		Database:  "platform",
	}
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "drill", Isolated: true}); err == nil {
		t.Fatal("Restore ran without an isolated scratch DSN")
	}
}

func TestRestoreNeverGradesPassedBeforeSemanticChecks(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "artifact"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "hnb-restore-drill", Isolated: true})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatalf("postgres restore graded passed before HARD-003 3.8: %+v", result.Verdict)
	}
	if result.Verdict.Reason != backup.VerdictCheckFailed {
		t.Fatalf("verdict = %q, want %q", result.Verdict.Reason, backup.VerdictCheckFailed)
	}
	wantFailed := []backup.CheckKey{backup.CheckAuditContinuity, backup.CheckRPO, backup.CheckSecrets, backup.CheckTenantIdentity}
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
}

func TestRestoreFailsWhenDumpChanged(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "market"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(executor.cfg.Dir, art.BackupID+DumpSuffix)); err != nil {
		t.Fatal(err)
	}
	result, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "drill", Isolated: true})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.Verdict.Passed {
		t.Fatal("restore passed with a missing dump")
	}
	if len(result.Checks) != 1 || result.Checks[0].Outcome != backup.OutcomeFailed {
		t.Fatalf("checks = %+v, want one failed data_integrity", result.Checks)
	}
}

func TestRestorePropagatesPgRestoreFailure(t *testing.T) {
	runner := &fakeRunner{restoreErr: errors.New("role does not exist")}
	executor := newTestExecutor(t, runner)
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Restore(context.Background(), art, backup.RestoreRequest{Target: "drill", Isolated: true}); err == nil {
		t.Fatal("Restore swallowed a failed pg_restore")
	}
}

func TestRestorePITRRefusesLogicalArtifact(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	art, err := executor.Backup(context.Background(), backup.Request{Scope: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	err = executor.RestorePITR(context.Background(), art, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC))
	if !errors.Is(err, ErrPITRUnavailable) {
		t.Fatalf("err = %v, want ErrPITRUnavailable", err)
	}
}

func TestPITRAvailableReportsProbe(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{psqlOut: notReadyPITR})
	status, err := executor.PITRAvailable(context.Background(), backup.PlanePlatform)
	if err != nil {
		t.Fatalf("PITRAvailable: %v", err)
	}
	if status.Ready || status.WALLevel != "replica" || status.ArchiveMode != "off" {
		t.Fatalf("status = %+v", status)
	}
	if _, err := executor.PITRAvailable(context.Background(), backup.Plane("tenant")); !errors.Is(err, ErrPlaneUnknown) {
		t.Fatalf("err = %v, want ErrPlaneUnknown", err)
	}
}

func TestNewFailsClosedOnBadWiring(t *testing.T) {
	valid := PlaneConfig{SourceDSN: "postgresql://app@pg:5432/platform", Database: "platform"}
	cases := map[string]Config{
		"no planes":     {Dir: "d", KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"unknown plane": {Planes: map[backup.Plane]PlaneConfig{backup.Plane("tenant"): valid}, Dir: "d", KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"no dsn":        {Planes: map[backup.Plane]PlaneConfig{backup.PlanePlatform: {Database: "platform"}}, Dir: "d", KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"no dir":        {Planes: map[backup.Plane]PlaneConfig{backup.PlanePlatform: valid}, KeyRef: "kms://k/v", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"bare key":      {Planes: map[backup.Plane]PlaneConfig{backup.PlanePlatform: valid}, Dir: "d", KeyRef: "secretvalue", Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1}},
		"no budget":     {Planes: map[backup.Plane]PlaneConfig{backup.PlanePlatform: valid}, Dir: "d", KeyRef: "kms://k/v"},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Fatalf("New accepted %s", name)
			}
		})
	}
}

func TestPlanesAreSortedAndRegistryAccepts(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	planes := executor.Planes()
	want := []backup.Plane{backup.PlaneArtifact, backup.PlaneMarket, backup.PlanePlatform}
	if len(planes) != len(want) {
		t.Fatalf("planes = %v", planes)
	}
	for i := range want {
		if planes[i] != want[i] {
			t.Fatalf("planes[%d] = %q, want %q", i, planes[i], want[i])
		}
	}
	registry := backup.NewRegistry()
	if err := registry.Register(executor); err != nil {
		t.Fatalf("Register: %v", err)
	}
	found, err := registry.Lookup(backup.KindPostgres)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if found.Kind() != backup.KindPostgres {
		t.Fatalf("lookup returned %q", found.Kind())
	}
	if err := registry.Register(executor); err == nil {
		t.Fatal("registry accepted a second postgres executor")
	}
}

func TestBackupPerPlaneKeepsArtifactsDistinct(t *testing.T) {
	executor := newTestExecutor(t, &fakeRunner{})
	ids := map[string]bool{}
	for _, plane := range []backup.Plane{backup.PlanePlatform, backup.PlaneMarket, backup.PlaneArtifact} {
		art, err := executor.Backup(context.Background(), backup.Request{Scope: string(plane)})
		if err != nil {
			t.Fatalf("Backup %s: %v", plane, err)
		}
		if art.Plane != plane {
			t.Fatalf("artifact plane = %q, want %q", art.Plane, plane)
		}
		if ids[art.BackupID] {
			t.Fatalf("duplicate backupId %q", art.BackupID)
		}
		ids[art.BackupID] = true
	}
}
