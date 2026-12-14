//go:build secretsdrill

package secrets

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

// TestSecretsDrill is a real-server drill. It is skipped unless all three
// variables are set, because the default tree never has a live age key or KMS.
//
//   HNB_SECRETS_DRILL_SOURCE_DIR  directory holding a plaintext secret file
//   HNB_SECRETS_DRILL_RECIPIENT   age public key (recipient)
//   HNB_SECRETS_DRILL_IDENTITY    age private key path (identity)
func TestSecretsDrill(t *testing.T) {
	source := os.Getenv("HNB_SECRETS_DRILL_SOURCE_DIR")
	recipient := os.Getenv("HNB_SECRETS_DRILL_RECIPIENT")
	identity := os.Getenv("HNB_SECRETS_DRILL_IDENTITY")
	if source == "" || recipient == "" || identity == "" {
		t.Skip("secrets drill needs SOURCE_DIR, RECIPIENT and IDENTITY")
	}
	base := t.TempDir()
	e, err := New(Config{
		SourceDir:  source,
		ScratchDir: filepath.Join(base, "scratch"),
		Dir:        filepath.Join(base, "archives"),
		KeyRef:     "kms://drill/secrets-key",
		Recipient:  recipient,
		Identity:   identity,
		Budget:     backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		Runner:     ExecRunner{},
		Now:        time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(source)
	if err != nil || len(entries) == 0 {
		t.Fatalf("drill source has no secrets: %v", err)
	}
	art, err := e.Backup(context.Background(), backup.Request{Scope: entries[0].Name()})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Verify(context.Background(), art); err != nil {
		t.Fatal(err)
	}
	result, err := e.Restore(context.Background(), art, backup.RestoreRequest{Isolated: true, Target: "scratch"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("secrets drill verdict passed=%v reason=%s", result.Verdict.Passed, result.Verdict.Reason)
	// Semantic checks still fail until 3.8; the drill only proves the crypto
	// path (encrypt → verify → decrypt) works against a real key.
}
