//go:build natsdrill

package nats

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

// TestNATSStreamDrill is a real-server rehearsal, not a unit test. It only runs
// with `-tags natsdrill` AND a live JetStream (HNB_NATS_DRILL_URL) plus the nats
// CLI (HNB_NATS_CLI, default "nats") and a separate isolated target server
// (HNB_NATS_DRILL_RESTORE_URL). Without them it skips, so a plain `go test` can
// never be mistaken for an executed drill.
//
// This drill has NOT been executed in CI or on the project workstation. It is
// the harness an operator runs against a real cluster during acceptance; until
// that run is recorded, the NATS restore stays at "not verified" in the
// production-readiness register.
func TestNATSStreamDrill(t *testing.T) {
	source := os.Getenv("HNB_NATS_DRILL_URL")
	target := os.Getenv("HNB_NATS_DRILL_RESTORE_URL")
	stream := os.Getenv("HNB_NATS_DRILL_STREAM")
	cli := os.Getenv("HNB_NATS_CLI")
	if source == "" || target == "" || stream == "" {
		t.Skip("set HNB_NATS_DRILL_URL, HNB_NATS_DRILL_RESTORE_URL and HNB_NATS_DRILL_STREAM to run the NATS drill")
	}
	if cli == "" {
		cli = "nats"
	}

	e, err := New(Config{
		ServerURL: source,
		Dir:       t.TempDir(),
		KeyRef:    "vault://hnb/backup/nats",
		Budget:    backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		NatsCLI:   cli,
		Runner:    ExecRunner{Stderr: os.Stderr},
		Now:       time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	streams, err := e.Streams(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, name := range streams {
		if name == stream {
			found = true
		}
	}
	if !found {
		t.Fatalf("drill stream %q not present on source (have %v)", stream, streams)
	}

	art, err := e.Backup(ctx, backup.Request{Scope: stream, ClusterID: "drill", Trigger: "drill", Actor: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(ctx, art); err != nil {
		t.Fatalf("fresh backup did not verify: %v", err)
	}

	result, err := e.Restore(ctx, art, backup.RestoreRequest{
		Isolated: true,
		Target:   target,
		Actor:    "operator",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Until 3.8 semantic checks land, the restore is expected to stay failed.
	if result.Verdict.Passed {
		t.Fatal("restore graded passed before 3.8 semantic checks are implemented")
	}
	t.Logf("NATS drill restore observations: %+v", result.Checks)
}
