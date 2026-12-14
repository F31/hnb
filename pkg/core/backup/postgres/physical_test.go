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
	physicalStartLSN = "0/16B3748"
	physicalStopLSN  = "0/2000028"
)

// physicalRunner fakes pg_basebackup and psql. The psql hook is query-aware
// because the physical path asks several different questions (archiving
// settings, current LSN, probe scalars) where the logical path asked one.
type physicalRunner struct {
	makeBaseBackup func(pgdata string) error
	psql           func(query string) (string, error)
	calls          []string
}

func (f *physicalRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	switch {
	case strings.Contains(name, "pg_basebackup"):
		pgdata := ""
		for i, arg := range args {
			if arg == "--pgdata" && i+1 < len(args) {
				pgdata = args[i+1]
			}
		}
		if pgdata == "" {
			return nil, errors.New("fake pg_basebackup: no --pgdata")
		}
		if f.makeBaseBackup != nil {
			if err := f.makeBaseBackup(pgdata); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case strings.Contains(name, "psql"):
		query := args[len(args)-1]
		if f.psql == nil {
			return nil, errors.New("fake psql: no handler")
		}
		out, err := f.psql(query)
		if err != nil {
			return nil, err
		}
		return []byte(out), nil
	default:
		return nil, errors.New("fake runner: unexpected command " + name)
	}
}

func writeFakeBaseBackup(t *testing.T, pgdata, startLSN string, timeline int) error {
	t.Helper()
	for _, dir := range []string{filepath.Join(pgdata, "global"), filepath.Join(pgdata, "pg_wal")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	files := map[string]string{
		"PG_VERSION":                              "16\n",
		filepath.Join("global", "pg_control"):     "fake-control",
		filepath.Join("pg_wal", "00000001000000"): "fake-wal",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(pgdata, name), []byte(content), 0o600); err != nil {
			return err
		}
	}
	label := "START WAL LOCATION: " + startLSN + " (file 000000010000000000000002)\n" +
		"CHECKPOINT LOCATION: 0/2000060\n" +
		"BACKUP METHOD: streamed\n" +
		"START TIME: 2026-12-14 00:00:00 UTC\n" +
		"LABEL: fake\n" +
		"START TIMELINE: " + itoa(timeline) + "\n"
	return os.WriteFile(filepath.Join(pgdata, backupLabelFile), []byte(label), 0o600)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func readyPhysicalRunner(t *testing.T) *physicalRunner {
	t.Helper()
	return &physicalRunner{
		makeBaseBackup: func(pgdata string) error {
			return writeFakeBaseBackup(t, pgdata, physicalStartLSN, 1)
		},
		psql: func(query string) (string, error) {
			switch {
			case strings.Contains(query, "current_setting('wal_level')"):
				return "replica|on|test ! -f /archive/%f && cp %p /archive/%f|f|" + physicalStartLSN + "\n", nil
			case strings.Contains(query, "pg_current_wal_lsn"):
				return physicalStopLSN + "\n", nil
			case strings.Contains(query, "pg_is_in_recovery"):
				return "f\n", nil
			case strings.Contains(query, "id > 2"):
				return "0\n", nil
			case strings.Contains(query, "count(*)"):
				return "2\n", nil
			}
			return "", errors.New("fake psql: unexpected query " + query)
		},
	}
}

func newPhysical(t *testing.T, runner *physicalRunner) *Physical {
	t.Helper()
	physical, err := NewPhysical(PhysicalConfig{
		SourceDSN:             "postgresql://repl:secret@pg-primary:5432/postgres",
		Dir:                   t.TempDir(),
		KeyRef:                "kms://hnb/backup/postgres",
		Budget:                backup.Budget{RTOSeconds: 900, RPOSeconds: 300},
		ArchiveRestoreCommand: "test ! -f /archive/%f && cp %p /archive/%f",
		WALArchiveRef:         "s3://hnb-wal/postgres",
		Runner:                runner,
		Now:                   func() time.Time { return time.Date(2026, 12, 14, 1, 2, 3, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("NewPhysical: %v", err)
	}
	return physical
}

func TestNewPhysicalFailsClosed(t *testing.T) {
	valid := PhysicalConfig{
		SourceDSN:             "postgresql://repl@pg:5432/postgres",
		Dir:                   t.TempDir(),
		KeyRef:                "kms://hnb/backup",
		Budget:                backup.Budget{RTOSeconds: 900, RPOSeconds: 300},
		ArchiveRestoreCommand: "cp /archive/%f %p",
		WALArchiveRef:         "s3://hnb-wal/postgres",
	}
	if _, err := NewPhysical(valid); err != nil {
		t.Fatalf("baseline config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*PhysicalConfig)
	}{
		{"no source", func(c *PhysicalConfig) { c.SourceDSN = "" }},
		{"no dir", func(c *PhysicalConfig) { c.Dir = "" }},
		{"plaintext key", func(c *PhysicalConfig) { c.KeyRef = "super-secret-key" }},
		{"no budget", func(c *PhysicalConfig) { c.Budget = backup.Budget{} }},
		{"archive command without %f", func(c *PhysicalConfig) { c.ArchiveRestoreCommand = "cp %p /nowhere" }},
		{"archive command without %p", func(c *PhysicalConfig) { c.ArchiveRestoreCommand = "cp /archive/%f /nowhere" }},
		{"archive ref is a local path", func(c *PhysicalConfig) { c.WALArchiveRef = "/var/lib/hnb/wal" }},
		{"archive ref with userinfo", func(c *PhysicalConfig) { c.WALArchiveRef = "s3://key:secret@bucket/wal" }},
		{"archive ref with credential parameter", func(c *PhysicalConfig) { c.WALArchiveRef = "nfs://nas/export?password=hunter2" }},
	}
	for _, testCase := range cases {
		cfg := valid
		testCase.mutate(&cfg)
		if _, err := NewPhysical(cfg); err == nil {
			t.Errorf("%s: expected rejection", testCase.name)
		}
	}
}

func TestParseBoolAcceptsBothPsqlShapes(t *testing.T) {
	cases := []struct {
		in   string
		want bool
		bad  bool
	}{
		{"t", true, false},
		{"true", true, false},
		{"f", false, false},
		{"false", false, false},
		{"  FALSE \n", false, false},
		{"maybe", false, true},
		{"", false, true},
	}
	for _, testCase := range cases {
		got, err := parseBool(testCase.in)
		if testCase.bad {
			if err == nil {
				t.Errorf("parseBool(%q) accepted an unusable value", testCase.in)
			}
			continue
		}
		if err != nil || got != testCase.want {
			t.Errorf("parseBool(%q) = %t, %v; want %t", testCase.in, got, err, testCase.want)
		}
	}
	// A ::text cast prints true/false; the bare boolean prints t/f. Both must
	// read as "in recovery" for the probe and the verifier.
	for _, spelling := range []string{"t", "true"} {
		status, err := parsePITRStatus("replica|on|cp %p /archive/%f|" + spelling + "|0/16B3748")
		if err != nil || !status.InRecovery || status.Ready {
			t.Errorf("probe %q: status=%+v err=%v", spelling, status, err)
		}
	}
}

func TestPhysicalBackupRecordsRecoveryAnchor(t *testing.T) {
	runner := readyPhysicalRunner(t)
	physical := newPhysical(t, runner)

	art, err := physical.Backup(context.Background(), backup.Request{RetainFor: 48 * time.Hour})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if art.Kind != backup.KindPostgresPhysical {
		t.Fatalf("kind = %q", art.Kind)
	}
	if art.Plane != "" {
		t.Fatalf("physical artifact must be cluster-wide, got plane %q", art.Plane)
	}
	if err := art.Validate(); err != nil {
		t.Fatalf("artifact invalid: %v", err)
	}
	record, err := physical.readManifest(art.BackupID)
	if err != nil {
		t.Fatalf("readManifest: %v", err)
	}
	if record.StartLSN != physicalStartLSN || record.StopLSN != physicalStopLSN || record.Timeline != 1 {
		t.Fatalf("anchor = %s/%s timeline %d", record.StartLSN, record.StopLSN, record.Timeline)
	}
	if record.WALArchiveRef != "s3://hnb-wal/postgres" {
		t.Fatalf("wal archive ref = %q", record.WALArchiveRef)
	}
	if record.RestoreCommand != "test ! -f /archive/%f && cp %p /archive/%f" {
		t.Fatalf("restore command = %q", record.RestoreCommand)
	}
	if !record.PITR.Ready {
		t.Fatal("manifest should record that archiving was ready")
	}
	if record.SourceHost != "pg-primary" {
		t.Fatalf("source host = %q", record.SourceHost)
	}
	if _, err := os.Stat(physical.baseDir(art.BackupID)); err != nil {
		t.Fatalf("base backup directory missing: %v", err)
	}
	if _, err := os.Stat(physical.manifestPath(art.BackupID)); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
}

func TestPhysicalBackupRefusesPlaneScope(t *testing.T) {
	physical := newPhysical(t, readyPhysicalRunner(t))
	_, err := physical.Backup(context.Background(), backup.Request{Scope: "platform"})
	if !errors.Is(err, ErrPhysicalScope) {
		t.Fatalf("err = %v, want ErrPhysicalScope", err)
	}
}

func TestPhysicalBackupRefusesUnarchivedInstance(t *testing.T) {
	runner := readyPhysicalRunner(t)
	runner.psql = func(query string) (string, error) {
		if strings.Contains(query, "current_setting('wal_level')") {
			return "replica|off||f|" + physicalStartLSN + "\n", nil
		}
		return "", errors.New("unexpected query " + query)
	}
	physical := newPhysical(t, runner)
	if _, err := physical.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrArchiveNotConfigured) {
		t.Fatalf("err = %v, want ErrArchiveNotConfigured", err)
	}
}

func TestPhysicalBackupRefusesUnstartableDirectory(t *testing.T) {
	runner := readyPhysicalRunner(t)
	// A pg_basebackup that "succeeds" while leaving nothing behind is the shape
	// of a truncated transfer; it must not become an artifact.
	runner.makeBaseBackup = func(string) error { return nil }
	physical := newPhysical(t, runner)
	if _, err := physical.Backup(context.Background(), backup.Request{}); !errors.Is(err, ErrBaseBackupIncomplete) {
		t.Fatalf("err = %v, want ErrBaseBackupIncomplete", err)
	}
}

func TestPhysicalVerifyDetectsTampering(t *testing.T) {
	physical := newPhysical(t, readyPhysicalRunner(t))
	art, err := physical.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if err := physical.Verify(context.Background(), art); err != nil {
		t.Fatalf("Verify clean artifact: %v", err)
	}

	if err := os.WriteFile(filepath.Join(physical.baseDir(art.BackupID), "PG_VERSION"), []byte("16\nextra"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := physical.Verify(context.Background(), art); !errors.Is(err, ErrBaseBackupIncomplete) {
		t.Fatalf("tampered bytes: err = %v, want ErrBaseBackupIncomplete", err)
	}
}

func TestPhysicalVerifyDetectsAnchorDrift(t *testing.T) {
	physical := newPhysical(t, readyPhysicalRunner(t))
	art, err := physical.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	labelPath := filepath.Join(physical.baseDir(art.BackupID), backupLabelFile)
	payload, err := os.ReadFile(labelPath)
	if err != nil {
		t.Fatal(err)
	}
	drifted := strings.Replace(string(payload), physicalStartLSN, "0/3000000", 1)
	// Rewriting the label changes the digest too, so rewrite the manifest digest
	// to keep the test focused on the anchor comparison.
	if err := os.WriteFile(labelPath, []byte(drifted), 0o600); err != nil {
		t.Fatal(err)
	}
	digest, size, err := dirDigest(physical.baseDir(art.BackupID))
	if err != nil {
		t.Fatal(err)
	}
	art.Digest, art.SizeBytes = digest, size
	if err := physical.Verify(context.Background(), art); err == nil {
		t.Fatal("label that disagrees with the manifest must fail verification")
	}
}

func TestPhysicalArtifactRejectsPlane(t *testing.T) {
	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      "pg-physical-1",
		Kind:          backup.KindPostgresPhysical,
		Plane:         backup.PlanePlatform,
		Digest:        "sha256:" + strings.Repeat("a", 64),
		SizeBytes:     1,
		KeyRef:        "kms://hnb/backup",
		RetainUntil:   time.Now().Add(time.Hour),
	}
	if err := art.Validate(); err == nil {
		t.Fatal("a physical artifact carrying a plane must be rejected")
	}
}

func TestRestorePITRStagesRecovery(t *testing.T) {
	physical := newPhysical(t, readyPhysicalRunner(t))
	art, err := physical.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	targetDir := filepath.Join(t.TempDir(), "recovered")

	plan, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir:      targetDir,
		Isolated: true,
		AtLSN:    "0/16B4000",
	})
	if err != nil {
		t.Fatalf("RestorePITR: %v", err)
	}
	if plan.TargetLSN != "0/16B4000" || plan.TargetAction != "promote" || plan.Signal != restoreSignal {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := os.Stat(filepath.Join(targetDir, restoreSignal)); err != nil {
		t.Fatalf("recovery.signal missing: %v", err)
	}
	settings, err := os.ReadFile(filepath.Join(targetDir, autoConfFile))
	if err != nil {
		t.Fatalf("postgresql.auto.conf missing: %v", err)
	}
	for _, want := range []string{"restore_command = '", "recovery_target_lsn = '0/16B4000'", "recovery_target_action = 'promote'"} {
		if !strings.Contains(string(settings), want) {
			t.Fatalf("auto.conf missing %q:\n%s", want, settings)
		}
	}
	// A base backup must not be "recovered" by being copied: the staged files
	// have to be present too.
	if _, err := os.Stat(filepath.Join(targetDir, backupLabelFile)); err != nil {
		t.Fatalf("staged data directory incomplete: %v", err)
	}
}

func TestRestorePITRRefusesUnsafeTargets(t *testing.T) {
	physical := newPhysical(t, readyPhysicalRunner(t))
	art, err := physical.Backup(context.Background(), backup.Request{})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if _, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir:   filepath.Join(t.TempDir(), "x"),
		AtLSN: "0/16B4000",
	}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("not isolated: err = %v", err)
	}

	occupied := filepath.Join(t.TempDir(), "occupied")
	if err := os.MkdirAll(occupied, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(occupied, "keep.txt"), []byte("live"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir: occupied, Isolated: true, AtLSN: "0/16B4000",
	}); !errors.Is(err, ErrTargetNotEmpty) {
		t.Fatalf("non-empty target: err = %v", err)
	}

	if _, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir: filepath.Join(t.TempDir(), "both"), Isolated: true, AtLSN: "0/16B4000", AtTime: time.Now(),
	}); !errors.Is(err, ErrPITRTargetRequired) {
		t.Fatalf("two targets: err = %v", err)
	}
	if _, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir: filepath.Join(t.TempDir(), "none"), Isolated: true,
	}); !errors.Is(err, ErrPITRTargetRequired) {
		t.Fatalf("no target: err = %v", err)
	}
	if _, err := physical.RestorePITR(context.Background(), art, PhysicalRestoreTarget{
		Dir: filepath.Join(t.TempDir(), "early"), Isolated: true, AtLSN: "0/1000000",
	}); !errors.Is(err, ErrPITRTargetBeforeBackup) {
		t.Fatalf("target before backup: err = %v", err)
	}
}

func TestVerifyPITRGradesRecovery(t *testing.T) {
	runner := readyPhysicalRunner(t)
	physical := newPhysical(t, runner)
	probes := []PITRProbe{
		{Name: "rows_at_target", SQL: "SELECT count(*) FROM pitr_probe", Expect: 2},
		{Name: "rows_after_target", SQL: "SELECT count(*) FROM pitr_probe WHERE id > 2", Expect: 0},
	}
	if err := physical.VerifyPITR(context.Background(), "postgresql://postgres@target:5432/postgres", probes); err != nil {
		t.Fatalf("VerifyPITR clean: %v", err)
	}

	if err := physical.VerifyPITR(context.Background(), "", probes); err == nil {
		t.Fatal("empty DSN must be rejected")
	}
	if err := physical.VerifyPITR(context.Background(), "dsn", nil); err == nil {
		t.Fatal("no probes must be rejected")
	}
	duplicated := []PITRProbe{{Name: "same", SQL: "SELECT 1"}, {Name: "same", SQL: "SELECT 2"}}
	if err := physical.VerifyPITR(context.Background(), "dsn", duplicated); err == nil {
		t.Fatal("duplicate probe names must be rejected")
	}
}

func TestVerifyPITRDetectsStillReplaying(t *testing.T) {
	runner := readyPhysicalRunner(t)
	runner.psql = func(query string) (string, error) {
		if strings.Contains(query, "pg_is_in_recovery") {
			return "t\n", nil
		}
		return "", errors.New("unexpected query " + query)
	}
	physical := newPhysical(t, runner)
	err := physical.VerifyPITR(context.Background(), "dsn", []PITRProbe{{Name: "rows", SQL: "SELECT 1", Expect: 1}})
	if !errors.Is(err, ErrStillInRecovery) {
		t.Fatalf("err = %v, want ErrStillInRecovery", err)
	}
}

func TestVerifyPITRDetectsWrongTarget(t *testing.T) {
	runner := readyPhysicalRunner(t)
	runner.psql = func(query string) (string, error) {
		switch {
		case strings.Contains(query, "pg_is_in_recovery"):
			return "f\n", nil
		default:
			return "3\n", nil // the replay went past the target
		}
	}
	physical := newPhysical(t, runner)
	err := physical.VerifyPITR(context.Background(), "dsn", []PITRProbe{{Name: "rows_at_target", SQL: "SELECT count(*)", Expect: 2}})
	if !errors.Is(err, ErrPITRProbeFailed) {
		t.Fatalf("err = %v, want ErrPITRProbeFailed", err)
	}
}

func TestDirDigestIsNameSensitive(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	for _, dir := range []string{left, right} {
		if err := os.WriteFile(filepath.Join(dir, "file"), []byte("same-bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(filepath.Join(right, "file"), filepath.Join(right, "renamed")); err != nil {
		t.Fatal(err)
	}
	leftDigest, leftSize, err := dirDigest(left)
	if err != nil {
		t.Fatal(err)
	}
	rightDigest, rightSize, err := dirDigest(right)
	if err != nil {
		t.Fatal(err)
	}
	if leftSize != rightSize {
		t.Fatalf("sizes differ: %d vs %d", leftSize, rightSize)
	}
	if leftDigest == rightDigest {
		t.Fatal("identical bytes under different names produced one digest")
	}
}

func TestCompareLSN(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"0/16B3748", "0/2000028", -1},
		{"0/16B4000", "0/16B4000", 0},
		{"1/0", "0/FFFFFFFF", 1},
	}
	for _, testCase := range cases {
		got, err := compareLSN(testCase.left, testCase.right)
		if err != nil {
			t.Fatalf("compareLSN(%s,%s): %v", testCase.left, testCase.right, err)
		}
		if got != testCase.want {
			t.Errorf("compareLSN(%s,%s) = %d, want %d", testCase.left, testCase.right, got, testCase.want)
		}
	}
	if _, err := parseLSN("not-an-lsn"); err == nil {
		t.Fatal("garbage LSN must be rejected")
	}
}
