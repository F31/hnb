//go:build harbordrill

package harbor

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

// TestHarborDrill is a real-server rehearsal, not a unit test. It only runs
// with `-tags harbordrill` AND a live Harbor core DSN (HNB_HARBOR_DRILL_DSN),
// a filesystem-backed registry source (HNB_HARBOR_DRILL_OBJECTS) and isolated
// scratch targets (HNB_HARBOR_DRILL_SCRATCH_DSN + HNB_HARBOR_DRILL_SCRATCH_DIR).
// Without them it skips, so a plain `go test` can never claim a drill ran.
//
// This drill has NOT been executed in CI or on the project workstation. It is
// the harness an operator runs against a real Harbor during acceptance; until
// that run is recorded, Harbor restore stays "not verified" in the readiness
// register.
func TestHarborDrill(t *testing.T) {
	dsn := os.Getenv("HNB_HARBOR_DRILL_DSN")
	objects := os.Getenv("HNB_HARBOR_DRILL_OBJECTS")
	scratchDSN := os.Getenv("HNB_HARBOR_DRILL_SCRATCH_DSN")
	scratchDir := os.Getenv("HNB_HARBOR_DRILL_SCRATCH_DIR")
	if dsn == "" || objects == "" || scratchDSN == "" || scratchDir == "" {
		t.Skip("set HNB_HARBOR_DRILL_DSN, HNB_HARBOR_DRILL_OBJECTS, HNB_HARBOR_DRILL_SCRATCH_DSN and HNB_HARBOR_DRILL_SCRATCH_DIR to run the Harbor drill")
	}

	e, err := New(Config{
		MetadataDSN:        dsn,
		ObjectSource:       objects,
		ScratchMetadataDSN: scratchDSN,
		ScratchObjectDir:   scratchDir,
		Dir:                t.TempDir(),
		KeyRef:             "vault://hnb/backup/harbor",
		Budget:             backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		Runner:             ExecRunner{Stderr: os.Stderr},
		Now:                time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	art, err := e.Backup(ctx, backup.Request{ClusterID: "drill", Trigger: "drill", Actor: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(ctx, art); err != nil {
		t.Fatalf("fresh bundle did not verify: %v", err)
	}
	result, err := e.Restore(ctx, art, backup.RestoreRequest{Isolated: true, Target: "harbor-scratch", Actor: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	// Until 3.8 semantic checks land, the restore is expected to stay failed.
	if result.Verdict.Passed {
		t.Fatal("restore graded passed before 3.8 semantic checks are implemented")
	}
	t.Logf("Harbor drill restore observations: %+v", result.Checks)
}
