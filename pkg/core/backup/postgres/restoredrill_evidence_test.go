//go:build restoredrill

// This file is the evidence harness for HARD-003 / task 3.10. It performs a
// real clean-target restore against a live PostgreSQL instance and writes a
// structured observation bundle to HNB_DRILL_EVIDENCE_OUT.
//
// It is behind the `restoredrill` build tag and refuses to run without
// HNB_PG_DRILL_DSN, so a plain `go test` can never be mistaken for an executed
// drill. The clean target is a distinct database from the source; the harness
// confirms the target holds no restored table before the replay.
//
// Crucially the harness does NOT declare the restore "passed": the four
// semantic checks (tenant identity, secrets, audit continuity, RPO) still have
// no production observations, so EvaluateRestore keeps the verdict failed.
// The drill's own assertions (data recovered, tamper rejected, verdict
// fail-closed) are what this bundle certifies -- not a production SLO.
//
//   cd pkg/core && GOOS=linux GOARCH=amd64 go test -c -tags restoredrill \
//     -o ../../tmp/restoredrill.test ./backup/postgres
//   HNB_PG_DRILL_DSN='postgresql://postgres:test123@127.0.0.1:55433/postgres' \
//     HNB_DRILL_EVIDENCE_OUT=/mnt/e/projects/hnb/docs/acceptance/restore-drill-evidence.json \
//     ../../tmp/restoredrill.test -test.run TestCleanTargetRestoreDrillEvidence -test.v
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

type drillBudget struct {
	RTOSeconds int `json:"rtoSeconds"`
	RPOSeconds int `json:"rpoSeconds"`
}

type drillCheck struct {
	Key             string `json:"key"`
	Outcome         string `json:"outcome"`
	ObservedSeconds int    `json:"observedSeconds,omitempty"`
	Detail          string `json:"detail"`
}

type drillVerdict struct {
	Passed  bool     `json:"passed"`
	Reason  string   `json:"reason"`
	Missing []string `json:"missing,omitempty"`
	Failed  []string `json:"failed,omitempty"`
}

type drillPlane struct {
	Plane         string `json:"plane"`
	BackupID      string `json:"backupId"`
	Digest        string `json:"digest"`
	SizeBytes     int64  `json:"sizeBytes"`
	RetainUntil   string `json:"retainUntil"`
	TamperRejected bool  `json:"tamperRejected"`
	Restore       struct {
		RowsExpected           int          `json:"rowsExpected"`
		RowsBeforeRestore      int          `json:"rowsBeforeRestore"`
		RowsObserved           int          `json:"rowsObserved"`
		DurationSeconds        int          `json:"durationSeconds"`
		Checks                 []drillCheck `json:"checks"`
		Verdict                drillVerdict `json:"verdict"`
	} `json:"restore"`
}

type restoreDrillEvidence struct {
	SchemaVersion string `json:"schemaVersion"`
	Status        string `json:"status"`
	Environment   struct {
		Level                string      `json:"level"`
		ProductionAuthorized bool        `json:"productionAuthorized"`
		Engine               string      `json:"engine"`
		PostgresVersion      string      `json:"postgresVersion"`
		Budget               drillBudget `json:"budget"`
	} `json:"environment"`
	Isolation struct {
		Mode                   string `json:"mode"`
		SourceDatabase         string `json:"sourceDatabase"`
		CleanTargetDatabase    string `json:"cleanTargetDatabase"`
		DistinctDatabase       bool   `json:"distinctDatabase"`
		TargetTableBeforeRestore int  `json:"targetTableBeforeRestore"`
	} `json:"isolation"`
	Planes    []drillPlane `json:"planes"`
	Overall   struct {
		PlanesRecovered       int  `json:"planesRecovered"`
		PlanesExpected        int  `json:"planesExpected"`
		TamperRejected        bool `json:"tamperRejected"`
		VerdictsFailClosed    bool `json:"verdictsFailClosed"`
		DrillAssertionsPassed bool `json:"drillAssertionsPassed"`
	} `json:"overall"`
	ExecutedAt string `json:"executedAt"`
}

func drillDB(t *testing.T, dsn, database string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	u.Path = "/" + database
	return u.String()
}

func drillSQL(t *testing.T, dsn, statement string) string {
	t.Helper()
	cmd := exec.Command("psql", "-X", "-v", "ON_ERROR_STOP=1", "-t", "-A", "-d", dsn, "-c", statement)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("psql %q: %v\n%s", statement, err, out)
	}
	return strings.TrimSpace(string(out))
}

func toDrillVerdict(v backup.Verdict) drillVerdict {
	keys := func(in []backup.CheckKey) []string {
		out := make([]string, 0, len(in))
		for _, k := range in {
			out = append(out, string(k))
		}
		return out
	}
	return drillVerdict{Passed: v.Passed, Reason: string(v.Reason), Missing: keys(v.Missing), Failed: keys(v.Failed)}
}

func toDrillChecks(in []backup.CheckResult) []drillCheck {
	out := make([]drillCheck, 0, len(in))
	for _, c := range in {
		out = append(out, drillCheck{
			Key:             string(c.Key),
			Outcome:         string(c.Outcome),
			ObservedSeconds: c.ObservedSeconds,
			Detail:          c.Detail,
		})
	}
	return out
}

func TestCleanTargetRestoreDrillEvidence(t *testing.T) {
	admin := os.Getenv("HNB_PG_DRILL_DSN")
	if admin == "" {
		t.Skip("HNB_PG_DRILL_DSN is not set; the clean-target drill was not run")
	}
	ctx := context.Background()
	const rowsExpected = 250
	budget := backup.Budget{RTOSeconds: 900, RPOSeconds: 3600}

	version := drillSQL(t, admin, "select version();")
	evidence := restoreDrillEvidence{
		SchemaVersion: "hnb.restore-drill-evidence/v1",
		Status:        "executed",
		ExecutedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	evidence.Environment.Level = "functional"
	evidence.Environment.ProductionAuthorized = false
	evidence.Environment.Engine = string(backup.KindPostgres)
	evidence.Environment.PostgresVersion = version
	evidence.Environment.Budget = drillBudget{RTOSeconds: budget.RTOSeconds, RPOSeconds: budget.RPOSeconds}
	evidence.Isolation.Mode = "distinct-database"
	evidence.Overall.PlanesExpected = len(backup.AllPlanes)

	planes := make(map[backup.Plane]PlaneConfig, len(backup.AllPlanes))
	for _, plane := range backup.AllPlanes {
		src := string(plane)
		tgt := src + "_scratch"
		srcDSN, tgtDSN := drillDB(t, admin, src), drillDB(t, admin, tgt)
		// Source and clean target are separate databases. Both are recreated so
		// the target starts empty; the source holds the rows we expect back.
		drillSQL(t, admin, "DROP DATABASE IF EXISTS "+src)
		drillSQL(t, admin, "DROP DATABASE IF EXISTS "+tgt)
		drillSQL(t, admin, "CREATE DATABASE "+src)
		drillSQL(t, admin, "CREATE DATABASE "+tgt)
		drillSQL(t, srcDSN, "CREATE TABLE drill_rows(id int primary key, tenant text not null, payload text not null)")
		values := make([]string, 0, rowsExpected)
		for i := 1; i <= rowsExpected; i++ {
			values = append(values, fmt.Sprintf("(%d,'tenant-%d','payload-%d')", i, i%5, i))
		}
		drillSQL(t, srcDSN, "INSERT INTO drill_rows(id,tenant,payload) VALUES "+strings.Join(values, ","))

		if plane == backup.PlanePlatform {
			evidence.Isolation.SourceDatabase = src
			evidence.Isolation.CleanTargetDatabase = tgt
		}

		before := drillSQL(t, tgtDSN, "SELECT count(*) FROM information_schema.tables WHERE table_name='drill_rows'")
		n, err := strconv.Atoi(before)
		if err != nil {
			t.Fatalf("target table probe: %v (%q)", err, before)
		}
		evidence.Isolation.TargetTableBeforeRestore += n

		planes[plane] = PlaneConfig{SourceDSN: srcDSN, Database: src, ScratchDSN: tgtDSN}
	}
	evidence.Isolation.DistinctDatabase = evidence.Isolation.SourceDatabase != evidence.Isolation.CleanTargetDatabase
	if !evidence.Isolation.DistinctDatabase || evidence.Isolation.TargetTableBeforeRestore != 0 {
		t.Fatalf("clean target not isolated: %+v", evidence.Isolation)
	}

	executor, err := New(Config{
		Planes: planes,
		Dir:    t.TempDir(),
		KeyRef: "kms://drill/backup/postgres",
		Budget: budget,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tamperOK := true
	for _, plane := range executor.Planes() {
		art, err := executor.BackupPlane(ctx, plane, backup.Request{RetainFor: 24 * time.Hour})
		if err != nil {
			t.Fatalf("BackupPlane %s: %v", plane, err)
		}
		if err := executor.Verify(ctx, art); err != nil {
			t.Fatalf("Verify %s: %v", plane, err)
		}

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
		rejected := errors.Is(executor.Verify(ctx, art), ErrDumpUnverified)
		if !rejected {
			tamperOK = false
		}
		if err := os.WriteFile(dumpPath, original, 0o600); err != nil {
			t.Fatal(err)
		}

		started := time.Now()
		result, err := executor.Restore(ctx, art, backup.RestoreRequest{Target: "clean-target", Isolated: true})
		if err != nil {
			t.Fatalf("Restore %s: %v", plane, err)
		}
		duration := int(time.Since(started).Seconds())

		rows := drillSQL(t, planes[plane].ScratchDSN, "SELECT count(*) FROM drill_rows")
		observed, err := strconv.Atoi(rows)
		if err != nil {
			t.Fatalf("row count %s: %v (%q)", plane, err, rows)
		}
		if observed != rowsExpected {
			t.Fatalf("Restore %s produced %d rows, want %d", plane, observed, rowsExpected)
		}
		// The contract forbids a passed verdict until the semantic checks carry
		// real production observations. A green verdict here would be a false
		// certification, so the drill requires it to stay failed.
		if result.Verdict.Passed {
			t.Fatalf("Restore %s graded passed without semantic observations: %+v", plane, result.Verdict)
		}
		if result.Verdict.Reason != backup.VerdictCheckFailed {
			t.Fatalf("Restore %s reason = %s, want check_failed", plane, result.Verdict.Reason)
		}

		var pe drillPlane
		pe.Plane = string(plane)
		pe.BackupID = art.BackupID
		pe.Digest = art.Digest
		pe.SizeBytes = art.SizeBytes
		pe.RetainUntil = art.RetainUntil.UTC().Format(time.RFC3339)
		pe.TamperRejected = rejected
		pe.Restore.RowsExpected = rowsExpected
		pe.Restore.RowsBeforeRestore = evidence.Isolation.TargetTableBeforeRestore
		pe.Restore.RowsObserved = observed
		pe.Restore.DurationSeconds = duration
		pe.Restore.Checks = toDrillChecks(result.Checks)
		pe.Restore.Verdict = toDrillVerdict(result.Verdict)
		evidence.Planes = append(evidence.Planes, pe)
		evidence.Overall.PlanesRecovered++
	}

	evidence.Overall.TamperRejected = tamperOK
	evidence.Overall.VerdictsFailClosed = len(evidence.Planes) == evidence.Overall.PlanesExpected
	for _, p := range evidence.Planes {
		if !p.Restore.Verdict.Passed && p.Restore.Verdict.Reason == string(backup.VerdictCheckFailed) {
			continue
		}
		evidence.Overall.VerdictsFailClosed = false
	}
	evidence.Overall.DrillAssertionsPassed =
		evidence.Overall.PlanesRecovered == evidence.Overall.PlanesExpected &&
			evidence.Isolation.DistinctDatabase &&
			evidence.Isolation.TargetTableBeforeRestore == 0 &&
			evidence.Overall.TamperRejected &&
			evidence.Overall.VerdictsFailClosed
	if !evidence.Overall.DrillAssertionsPassed {
		t.Fatalf("drill assertions failed: %+v", evidence.Overall)
	}

	out := os.Getenv("HNB_DRILL_EVIDENCE_OUT")
	if out == "" {
		t.Log("HNB_DRILL_EVIDENCE_OUT not set; observations were collected but not written")
		return
	}
	payload, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(payload, '\n'), 0o644); err != nil {
		t.Fatalf("write evidence: %v", err)
	}
	t.Logf("wrote clean-target restore evidence to %s", out)
}
