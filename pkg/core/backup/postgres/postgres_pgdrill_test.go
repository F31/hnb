//go:build pgdrill

// This file is the real-PostgreSQL rehearsal for the plane engine. It is behind
// the `pgdrill` build tag because it needs a live server, and it refuses to run
// without HNB_PG_DRILL_DSN so a green run in CI can never be mistaken for one.
//
// Build + run (WSL has psql/pg_dump but no Go, so cross-compile first):
//
//	cd pkg/core && GOOS=linux GOARCH=amd64 go test -c -tags pgdrill \
//	  -o ../../tmp/pgdrill.test ./backup/postgres
//	HNB_PG_DRILL_DSN='postgresql://postgres:test123@127.0.0.1:PORT/postgres' \
//	  ../../tmp/pgdrill.test -test.run TestDrill -test.v
package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

func drillDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("HNB_PG_DRILL_DSN")
	if dsn == "" {
		t.Skip("HNB_PG_DRILL_DSN is not set; the real PostgreSQL rehearsal was not run")
	}
	return dsn
}

func runSQL(t *testing.T, dsn, statement string) string {
	t.Helper()
	cmd := exec.Command("psql", "-X", "-v", "ON_ERROR_STOP=1", "-t", "-A", "-d", dsn, "-c", statement)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("psql %q: %v\n%s", statement, err, out)
	}
	return strings.TrimSpace(string(out))
}

func withDatabase(t *testing.T, dsn, database string) string {
	t.Helper()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("drill DSN is not a URL: %v", err)
	}
	parsed.Path = "/" + database
	return parsed.String()
}

func TestDrillPlaneBackupVerifyAndRestore(t *testing.T) {
	admin := drillDSN(t)
	ctx := context.Background()

	planes := map[backup.Plane]PlaneConfig{}
	for _, plane := range []backup.Plane{backup.PlanePlatform, backup.PlaneMarket, backup.PlaneArtifact} {
		database := string(plane)
		scratch := database + "_scratch"
		for _, name := range []string{database, scratch} {
			runSQL(t, admin, "DROP DATABASE IF EXISTS "+name)
			runSQL(t, admin, "CREATE DATABASE "+name)
		}
		source := withDatabase(t, admin, database)
		runSQL(t, source, "CREATE TABLE drill_rows(id integer PRIMARY KEY, note text NOT NULL)")
		runSQL(t, source, "INSERT INTO drill_rows SELECT g, 'row-'||g FROM generate_series(1,250) g")
		planes[plane] = PlaneConfig{
			SourceDSN:  source,
			Database:   database,
			ScratchDSN: withDatabase(t, admin, scratch),
		}
	}

	executor, err := New(Config{
		Planes: planes,
		Dir:    t.TempDir(),
		KeyRef: "kms://drill/backup/postgres",
		Budget: backup.Budget{RTOSeconds: 900, RPOSeconds: 3600},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	for _, plane := range executor.Planes() {
		art, err := executor.BackupPlane(ctx, plane, backup.Request{RetainFor: 24 * time.Hour})
		if err != nil {
			t.Fatalf("BackupPlane %s: %v", plane, err)
		}
		if err := executor.Verify(ctx, art); err != nil {
			t.Fatalf("Verify %s: %v", plane, err)
		}

		// Tamper with a copy: the engine must refuse the bytes.
		dumpPath := filepath.Join(executor.cfg.Dir, art.BackupID+DumpSuffix)
		original, err := os.ReadFile(dumpPath)
		if err != nil {
			t.Fatal(err)
		}
		tampered := append([]byte(nil), original...)
		tampered[len(tampered)-1] ^= 0xff
		if err := os.WriteFile(dumpPath, tampered, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := executor.Verify(ctx, art); !errors.Is(err, ErrDumpUnverified) {
			t.Fatalf("Verify %s accepted tampered bytes: %v", plane, err)
		}
		if err := os.WriteFile(dumpPath, original, 0o600); err != nil {
			t.Fatal(err)
		}

		result, err := executor.Restore(ctx, art, backup.RestoreRequest{Target: "hnb-drill", Isolated: true})
		if err != nil {
			t.Fatalf("Restore %s: %v", plane, err)
		}
		if result.Verdict.Passed {
			t.Fatalf("Restore %s graded passed before HARD-003 3.8: %+v", plane, result.Verdict)
		}
		rows := runSQL(t, planes[plane].ScratchDSN, "SELECT count(*) FROM drill_rows")
		if rows != "250" {
			t.Fatalf("Restore %s produced %q rows, want 250", plane, rows)
		}

		// A stock postgres:16 container archives nothing, so the engine must not
		// claim PITR. This is the honest half of "backup/PITR executor".
		status, err := executor.PITRAvailable(ctx, plane)
		if err != nil {
			t.Fatalf("PITRAvailable %s: %v", plane, err)
		}
		if status.Ready {
			t.Fatalf("PITR reported ready without archiving: %+v", status)
		}
		if status.WALLevel == "" || status.CurrentLSN == "" {
			t.Fatalf("PITR probe lost its observations: %+v", status)
		}
		if err := executor.RestorePITR(ctx, art, art.RetainUntil); !errors.Is(err, ErrPITRUnavailable) {
			t.Fatalf("RestorePITR %s err = %v, want ErrPITRUnavailable", plane, err)
		}
	}
}
