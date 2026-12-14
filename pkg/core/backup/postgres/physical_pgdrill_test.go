//go:build pgdrill

package postgres

// Physical base backup + PITR rehearsal against a real PostgreSQL 16.
//
// This is a *drill*, not a unit test: it starts two throwaway containers (a
// primary with WAL archiving enabled and a recovery target), takes a real
// pg_basebackup, replays to a target LSN captured between two writes and then
// asserts -- by querying the recovered database -- that the first write is
// there and the second is not.
//
// It is skipped unless HNB_PG_PHYSICAL_DRILL=1 and docker is reachable, so a
// plain `go test ./...` neither runs it nor pretends it ran.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	drillPrimary   = "hnb-pitr-drill-primary"
	drillRecovered = "hnb-pitr-drill-recovered"
	drillArchive   = "/archive"
)

func TestPhysicalPITRDrill(t *testing.T) {
	if os.Getenv("HNB_PG_PHYSICAL_DRILL") != "1" {
		t.Skip("set HNB_PG_PHYSICAL_DRILL=1 with docker available to run the physical base backup + PITR drill")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not available; the drill needs a real PostgreSQL")
	}
	if out, err := pitrDrillRun("docker", "info"); err != nil {
		t.Skipf("docker is not usable: %v (%s)", err, firstLine(out))
	}

	root, err := os.MkdirTemp("", "hnb-pitr-drill-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	// The containers run as postgres (uid 999); a 0700 temp dir they cannot
	// write to would make the drill fail for the wrong reason.
	for _, dir := range []string{root, filepath.Join(root, "wal")} {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	archiveDir := filepath.Join(root, "wal")
	baseDir := filepath.Join(root, "backups")
	restoreDir := filepath.Join(root, "recovered")
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		t.Fatal(err)
	}

	pitrDrillCleanup()
	t.Cleanup(pitrDrillCleanup)

	// ---- primary with WAL archiving on -----------------------------------
	pitrDrillMustRun(t, "docker", "run", "--detach", "--name", drillPrimary,
		"--env", "POSTGRES_USER=postgres",
		"--env", "POSTGRES_PASSWORD=test123",
		"--volume", archiveDir+":"+drillArchive,
		"--publish", "127.0.0.1::5432",
		"postgres:16",
		"-c", "wal_level=replica",
		"-c", "archive_mode=on",
		"-c", "archive_command=test ! -f "+drillArchive+"/%f && cp %p "+drillArchive+"/%f",
	)
	primaryDSN := pitrDrillDSN(t, drillPrimary)
	pitrDrillWaitReady(t, primaryDSN, 90*time.Second)
	// The stock postgres image only allows replication from loopback, and a
	// docker-published port arrives from the bridge address, so pg_basebackup
	// would be rejected with "no pg_hba.conf entry for replication connection".
	// The container is throwaway; widening the rule here is what makes the drill
	// exercise the executor instead of the image's default ACL.
	pitrDrillMustRun(t, "docker", "exec", drillPrimary, "bash", "-c",
		`echo 'host replication all all scram-sha-256' >> /var/lib/postgresql/data/pg_hba.conf`)
	pitrDrillMustRun(t, "docker", "exec", drillPrimary, "psql", "-U", "postgres", "-d", "postgres",
		"-c", "SELECT pg_reload_conf()")
	pitrDrillMustRun(t, "psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", primaryDSN,
		"-c", "CREATE TABLE pitr_probe (id integer PRIMARY KEY)")
	pitrDrillMustRun(t, "psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", primaryDSN,
		"-c", "INSERT INTO pitr_probe VALUES (1)")

	executor, err := NewPhysical(PhysicalConfig{
		SourceDSN: primaryDSN,
		Dir:       baseDir,
		KeyRef:    "kms://drill/physical",
		Budget:    backup.Budget{RTOSeconds: 900, RPOSeconds: 300},
		// restore_command semantics: copy the archived segment *to* %p. The
		// "test ! -f" guard belongs to archive_command (never overwrite); with it
		// here every fetch fails because the file already exists, and recovery
		// ends before the target with a confusing message.
		ArchiveRestoreCommand: "cp " + drillArchive + "/%f %p",
		WALArchiveRef:         "file://" + drillArchive,
		Now:                   time.Now,
	})
	if err != nil {
		t.Fatalf("NewPhysical: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	art, err := executor.Backup(ctx, backup.Request{RetainFor: 2 * time.Hour})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	t.Logf("base backup %s digest %s size %d", art.BackupID, art.Digest, art.SizeBytes)

	// ---- two writes, one target in between -------------------------------
	pitrDrillMustRun(t, "psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", primaryDSN,
		"-c", "INSERT INTO pitr_probe VALUES (2)")
	targetLSN := strings.TrimSpace(pitrDrillMustRun(t, "psql", "-X", "-t", "-A", "-d", primaryDSN,
		"-c", "SELECT pg_current_wal_lsn()::text"))
	pitrDrillMustRun(t, "psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", primaryDSN,
		"-c", "INSERT INTO pitr_probe VALUES (3)")
	pitrDrillMustRun(t, "psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", primaryDSN,
		"-c", "SELECT pg_switch_wal()")

	// ---- the segment holding the target must reach the archive -----------
	segment := pitrDrillSegmentName(t, targetLSN)
	pitrDrillWaitFile(t, filepath.Join(archiveDir, segment), 90*time.Second)

	// ---- stage the recovery ---------------------------------------------
	plan, err := executor.RestorePITR(ctx, art, PhysicalRestoreTarget{
		Dir:      restoreDir,
		Isolated: true,
		AtLSN:    targetLSN,
	})
	if err != nil {
		t.Fatalf("RestorePITR: %v", err)
	}
	if plan.TargetLSN != targetLSN {
		t.Fatalf("plan target = %q, want %q", plan.TargetLSN, targetLSN)
	}

	pitrDrillMustRun(t, "docker", "run", "--rm", "--user", "0", "--entrypoint", "chown",
		"--volume", restoreDir+":/d", "postgres:16", "-R", "999:999", "/d")

	pitrDrillMustRun(t, "docker", "run", "--detach", "--name", drillRecovered,
		"--env", "POSTGRES_USER=postgres",
		"--env", "POSTGRES_PASSWORD=test123",
		"--volume", restoreDir+":/var/lib/postgresql/data",
		"--volume", archiveDir+":"+drillArchive,
		"--publish", "127.0.0.1::5432",
		"postgres:16",
	)
	recoveredDSN := pitrDrillDSN(t, drillRecovered)
	pitrDrillWaitRecovered(t, recoveredDSN, 60*time.Second)

	// ---- the replay stopped exactly at the target -----------------------
	probes := []PITRProbe{
		{Name: "rows_at_target", SQL: "SELECT count(*) FROM pitr_probe", Expect: 2},
		{Name: "rows_after_target", SQL: "SELECT count(*) FROM pitr_probe WHERE id > 2", Expect: 0},
	}
	if err := executor.VerifyPITR(ctx, recoveredDSN, probes); err != nil {
		t.Fatalf("VerifyPITR: %v", err)
	}
	// A verifier that passes everything passes nothing: the same probe with the
	// primary's answer must fail.
	wrong := []PITRProbe{{Name: "rows_at_target", SQL: "SELECT count(*) FROM pitr_probe", Expect: 3}}
	if err := executor.VerifyPITR(ctx, recoveredDSN, wrong); err == nil {
		t.Fatal("VerifyPITR accepted a target that replayed past the recovery point")
	}
	t.Logf("PITR drill replayed to %s: 2 of 3 writes present, third withheld", targetLSN)
}

func pitrDrillCleanup() {
	for _, name := range []string{drillRecovered, drillPrimary} {
		_ = exec.Command("docker", "rm", "-f", name).Run()
	}
}

func pitrDrillRun(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

func pitrDrillMustRun(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := pitrDrillRun(name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

func pitrDrillDSN(t *testing.T, container string) string {
	t.Helper()
	out := strings.TrimSpace(pitrDrillMustRun(t, "docker", "port", container, "5432/tcp"))
	line := strings.Split(out, "\n")[0]
	port := line[strings.LastIndex(line, ":")+1:]
	if port == "" {
		t.Fatalf("could not read the mapped port from %q", out)
	}
	return fmt.Sprintf("postgresql://postgres:test123@127.0.0.1:%s/postgres", port)
}

func pitrDrillWaitReady(t *testing.T, dsn string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := pitrDrillRun("psql", "-X", "-t", "-A", "-d", dsn, "-c", "SELECT 1"); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	logs, _ := pitrDrillRun("docker", "logs", drillPrimary)
	t.Fatalf("primary did not accept connections in %s\n%s", timeout, logs)
}

func pitrDrillWaitRecovered(t *testing.T, dsn string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	lastProbe := "no probe executed"
	for time.Now().Before(deadline) {
		out, err := pitrDrillRun("psql", "-X", "-t", "-A", "-d", dsn, "-c", "SELECT pg_is_in_recovery()")
		if err != nil {
			lastProbe = fmt.Sprintf("psql error: %v (%s)", err, firstLine(out))
		} else if strings.TrimSpace(out) == "f" || strings.TrimSpace(out) == "false" {
			return
		} else {
			lastProbe = "still in recovery: " + strings.TrimSpace(out)
		}
		time.Sleep(time.Second)
	}
	logs, _ := pitrDrillRun("docker", "logs", drillRecovered)
	t.Fatalf("recovery target did not finish replaying in %s (%s)\n%s", timeout, lastProbe, logs)
}

func pitrDrillWaitFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("WAL segment %s never reached the archive", path)
}

// pitrDrillSegmentName derives the WAL file name that contains an LSN, so the drill
// waits for the exact segment instead of sleeping.
func pitrDrillSegmentName(t *testing.T, lsn string) string {
	t.Helper()
	hi, lo, found := strings.Cut(lsn, "/")
	if !found {
		t.Fatalf("LSN %q is not <hi>/<lo>", lsn)
	}
	var hiValue, loValue uint64
	if _, err := fmt.Sscanf(hi, "%X", &hiValue); err != nil {
		t.Fatalf("LSN %q high word: %v", lsn, err)
	}
	if _, err := fmt.Sscanf(lo, "%X", &loValue); err != nil {
		t.Fatalf("LSN %q low word: %v", lsn, err)
	}
	const segmentSize = 16 * 1024 * 1024
	return fmt.Sprintf("%08X%08X%08X", 1, hiValue, loValue/segmentSize)
}

func firstLine(text string) string {
	line := strings.SplitN(strings.TrimSpace(text), "\n", 2)[0]
	return strings.TrimSpace(line)
}
