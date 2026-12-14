package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

// fakeRunner emulates age --armor by writing a valid-looking armored ciphertext
// to the --output path, and --decrypt by writing the plaintext to --output.
type fakeRunner struct {
	failEncrypt bool
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	out := ""
	for i, a := range args {
		if a == "--output" && i+1 < len(args) {
			out = args[i+1]
		}
	}
	if name == "age" && len(args) > 0 && args[0] == "--decrypt" {
		// The ciphertext input is the last arg; write a deterministic plaintext.
		if out == "" {
			return nil, errors.New("decrypt: no --output")
		}
		return nil, os.WriteFile(out, []byte("decrypted-value"), 0o600)
	}
	if f.failEncrypt {
		return nil, errors.New("encryption failed")
	}
	if out == "" {
		return nil, errors.New("encrypt: no --output")
	}
	body := ageHeader + "\n" + strings.Repeat("AGE-ENCRYPTED-BODY-", 8) + "\n-----END AGE ENCRYPTED FILE-----\n"
	return nil, os.WriteFile(out, []byte(body), 0o600)
}

type fixture struct {
	dir        string
	sourceDir  string
	scratchDir string
	exec       *Executor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{
		dir:        filepath.Join(base, "archives"),
		sourceDir:  filepath.Join(base, "source"),
		scratchDir: filepath.Join(base, "scratch"),
	}
	if err := os.MkdirAll(f.sourceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		SourceDir: f.sourceDir,
		ScratchDir: f.scratchDir,
		Dir:        f.dir,
		KeyRef:     "kms://platform/secrets-key",
		Recipient:  "age1publickey",
		Identity:   "age1identity",
		Budget:     backup.Budget{RTOSeconds: 3600, RPOSeconds: 86400},
		Runner:     &fakeRunner{},
		Now:        func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) },
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	f.exec = e
	return f
}

func (f *fixture) writeSecret(t *testing.T, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.sourceDir, name), []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func makeBackup(t *testing.T, f *fixture, name string) backup.Artifact {
	t.Helper()
	f.writeSecret(t, name, "super-secret-value")
	art, err := f.exec.Backup(context.Background(), backup.Request{Scope: name})
	if err != nil {
		t.Fatal(err)
	}
	return art
}

func TestKindIsSecrets(t *testing.T) {
	if got := newFixture(t).exec.Kind(); got != backup.KindSecrets {
		t.Fatalf("Kind() = %q", got)
	}
}

func TestBackupEncryptsAndPromotesArtifact(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "db-password")
	if art.Kind != backup.KindSecrets || !strings.HasPrefix(art.BackupID, "secrets-db-password-") {
		t.Fatalf("unexpected artifact: %+v", art)
	}
	// The archive on disk is ciphertext, never the plaintext value.
	payload, err := os.ReadFile(filepath.Join(f.dir, art.BackupID+ArchiveSuffix))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "super-secret-value") {
		t.Fatal("archive contains plaintext secret")
	}
	if !strings.HasPrefix(string(payload), ageHeader) {
		t.Fatal("archive is not armored ciphertext")
	}
	// No plaintext file remains in the archive directory.
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "plain") {
			t.Fatalf("plaintext leftover: %s", entry.Name())
		}
	}
}

func TestBackupRejectsEmptyScopeAndUnsafeName(t *testing.T) {
	f := newFixture(t)
	if _, err := f.exec.Backup(context.Background(), backup.Request{Scope: ""}); !errors.Is(err, ErrScopeRequired) {
		t.Fatalf("empty scope err = %v", err)
	}
	for _, bad := range []string{"../etc/passwd", "a/b", ".."} {
		if _, err := f.exec.Backup(context.Background(), backup.Request{Scope: bad}); !errors.Is(err, ErrScopeRequired) {
			t.Fatalf("scope %q err = %v", bad, err)
		}
	}
}

func TestBackupRejectsInlineCredentialAndEmptySource(t *testing.T) {
	f := newFixture(t)
	f.writeSecret(t, "inline", "password=hunter2")
	if _, err := f.exec.Backup(context.Background(), backup.Request{Scope: "inline"}); !errors.Is(err, ErrPlaintextRejected) {
		t.Fatalf("inline credential err = %v", err)
	}
	f.writeSecret(t, "empty", "")
	if _, err := f.exec.Backup(context.Background(), backup.Request{Scope: "empty"}); !errors.Is(err, ErrArchiveUnverified) {
		t.Fatalf("empty source err = %v", err)
	}
}

func TestFailedEncryptionLeavesNoArtifact(t *testing.T) {
	f := newFixture(t)
	f.writeSecret(t, "db-password", "value")
	f.exec.cfg.Runner = &fakeRunner{failEncrypt: true}
	if _, err := f.exec.Backup(context.Background(), backup.Request{Scope: "db-password"}); err == nil {
		t.Fatal("expected encryption failure")
	}
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ArchiveSuffix) {
			t.Fatalf("failed backup left an archive: %s", entry.Name())
		}
	}
}

func TestVerifyRecomputesDigestAndDetectsTamper(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "db-password")
	if err := f.exec.Verify(context.Background(), art); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	// Tamper the archive without touching the artifact digest.
	path := filepath.Join(f.dir, art.BackupID+ArchiveSuffix)
	if err := os.WriteFile(path, []byte(strings.Repeat("X", int(art.SizeBytes))), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.exec.Verify(context.Background(), art); !errors.Is(err, ErrArchiveUnverified) {
		t.Fatalf("tampered archive verify err = %v", err)
	}
}

func TestVerifyDetectsSecretNameMismatch(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "first")
	mpath := filepath.Join(f.dir, art.BackupID+ManifestSuffix)
	payload, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(payload, &m); err != nil {
		t.Fatal(err)
	}
	// Rebind the manifest to a different secret while leaving digests intact;
	// the backup-id→secret binding must reject it.
	m["secret"] = "second"
	rebound, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mpath, rebound, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.exec.Verify(context.Background(), art); !errors.Is(err, ErrArchiveUnverified) {
		t.Fatalf("rebound manifest verify err = %v", err)
	}
}

func TestVerifyRejectsManifestWithInlineSecret(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "db-password")
	mpath := filepath.Join(f.dir, art.BackupID+ManifestSuffix)
	payload, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(payload, &m); err != nil {
		t.Fatal(err)
	}
	m["data"] = "value=leaked"
	leaked, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mpath, leaked, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.exec.Verify(context.Background(), art); !errors.Is(err, ErrArchiveUnverified) {
		t.Fatalf("leaky manifest verify err = %v", err)
	}
}

func TestRestoreRequiresIsolationAndDistinctTarget(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "db-password")
	if _, err := f.exec.Restore(context.Background(), art, backup.RestoreRequest{Isolated: false}); !errors.Is(err, ErrNotIsolated) {
		t.Fatalf("not isolated err = %v", err)
	}
	f.exec.cfg.ScratchDir = f.sourceDir
	if _, err := f.exec.Restore(context.Background(), art, backup.RestoreRequest{Isolated: true}); !errors.Is(err, ErrSameTarget) {
		t.Fatalf("same target err = %v", err)
	}
}

func TestRestoreSemanticChecksFailClosed(t *testing.T) {
	f := newFixture(t)
	art := makeBackup(t, f, "db-password")
	result, err := f.exec.Restore(context.Background(), art, backup.RestoreRequest{Isolated: true, Target: "scratch"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict.Passed {
		t.Fatal("restore must not pass before 3.8 semantic checks land")
	}
	out := map[backup.CheckKey]backup.Outcome{}
	for _, c := range result.Checks {
		out[c.Key] = c.Outcome
	}
	for _, key := range []backup.CheckKey{backup.CheckTenantIdentity, backup.CheckSecrets, backup.CheckAuditContinuity, backup.CheckRPO} {
		if out[key] != backup.OutcomeFailed {
			t.Fatalf("check %s = %s, want failed", key, out[key])
		}
	}
	if out[backup.CheckDataIntegrity] != backup.OutcomePassed || out[backup.CheckRTO] != backup.OutcomePassed {
		t.Fatalf("integrity/RTO should pass: %v", out)
	}
}

func TestNewRejectsPlaintextKeyRef(t *testing.T) {
	cfg := Config{
		SourceDir: "src", Dir: "dir", KeyRef: "plaintext-key-material", Recipient: "r",
		Budget: backup.Budget{RTOSeconds: 1, RPOSeconds: 1},
	}
	if _, err := New(cfg); err == nil {
		t.Fatal("expected plaintext keyRef rejection")
	}
}
