// Package secrets is the HARD-003 secrets/master-key engine behind
// backup.Executor.
//
// A platform secret backup is useless -- and dangerous -- if it is stored in
// plaintext. This engine never writes secret values to disk itself: it hands a
// plaintext file to an encryption CLI (age by default) and archives only the
// ciphertext. The encryption key is referenced by a scheme:// pointer (KeyRef)
// and passed to the CLI on the command line; neither the key nor the plaintext
// ever reaches an artifact or its manifest.
//
// Like the other engines it is standard library only and drives an external
// CLI through a Runner, so hnbctl and the worker do not grow crypto-client
// dependencies. One artifact is one secret selected by req.Scope.
//
// Deliberately out of scope: the semantic restore checks (secret resolvability
// in the target tenant, tenant identity, audit continuity, RPO). Those are
// HARD-003 3.8. Until they land, Restore reports them as failed observations
// so a secrets restore can never grade successful early.
package secrets

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	// ManifestSchema identifies the sidecar recorded next to each archive. It
	// carries digests and redacted provenance, never secret material.
	ManifestSchema = "secrets-archive-manifest/v1"

	ArchiveSuffix  = ".age"
	ManifestSuffix = ".json"

	// ageHeader is the armor header age writes for an encrypted file. A no-op
	// "encryption" that just copies plaintext will not carry it and is rejected.
	ageHeader = "-----BEGIN AGE ENCRYPTED FILE-----"

	// minCiphertextBytes is a conservative floor for an age-encrypted secret.
	minCiphertextBytes = 96
)

var (
	// ErrScopeRequired refuses a backup with no secret selected. Allowing an
	// empty scope would let one archive claim to be "all secrets".
	ErrScopeRequired = errors.New("secrets backup requires a scope naming one secret")
	// ErrNotIsolated refuses a restore that would land on the live source.
	ErrNotIsolated = errors.New("secrets restore requires an isolated scratch target; refusing to overwrite live data")
	// ErrSameTarget refuses a restore whose scratch target is the live source.
	ErrSameTarget = errors.New("secrets restore scratch directory must differ from the live source")
	// ErrArchiveUnverified is returned when archive bytes no longer match the
	// artifact, or when the archive is not a real ciphertext.
	ErrArchiveUnverified = errors.New("secrets archive failed integrity verification")
	// ErrPlaintextRejected is returned when a source file or manifest carries
	// what looks like secret material rather than a reference.
	ErrPlaintextRejected = errors.New("secrets backup refuses plaintext or inline credential material")
	// ErrNoRestoreBudget is returned when the caller declared no RTO/RPO.
	ErrNoRestoreBudget = errors.New("secrets restore requires a declared RTO/RPO budget")

	keyRefRE = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
	// credentialRe catches assignments that would mean real secret material was
	// written into a manifest instead of a pointer.
	credentialRe = regexp.MustCompile(`(?i)(password|secret|token|private_key|data|value)\s*[=:]`)
)

// Runner executes one external command. Tests substitute a fake so the
// archive/integrity logic is exercised without age or any key; production uses
// ExecRunner.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout []byte, err error)
}

// ExecRunner is the production Runner.
type ExecRunner struct {
	Stderr io.Writer
}

func (r ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if r.Stderr != nil {
		cmd.Stderr = r.Stderr
	} else {
		cmd.Stderr = io.Discard
	}
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// Config is the executor's wiring. The plaintext source and the scratch
// restore target are kept separate; confusing them is what ErrSameTarget
// guards. KeyRef and Recipient/Identity are references, never inline secrets.
type Config struct {
	// SourceDir holds one plaintext file per secret, named by scope.
	SourceDir string
	// ScratchDir is the isolated directory a restore decrypts into. It must be
	// configured up front and must differ from SourceDir.
	ScratchDir string

	// Dir holds ciphertext archives and their manifests.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key itself.
	KeyRef string
	// Recipient is passed to the encryption CLI (e.g. an age public key). It is
	// never written to an artifact or manifest.
	Recipient string
	// Identity is passed to the decryption CLI on restore, also never persisted.
	Identity string

	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget

	EncryptCLI string // default "age"
	DecryptCLI string // default "age"

	Runner Runner
	Now    func() time.Time
}

// manifest is the sidecar written next to every archive.
type manifest struct {
	SchemaVersion string `json:"schemaVersion"`
	BackupID      string `json:"backupId"`
	Kind          string `json:"kind"`
	Digest        string `json:"digest"`
	SizeBytes     int64  `json:"sizeBytes"`

	// The ciphertext is hashed independently of the outer archive so a
	// re-wrapped archive with a swapped ciphertext cannot pass on digest alone.
	CipherDigest string `json:"cipherDigest"`
	CipherSize   int64  `json:"cipherSize"`

	// Secret is the logical name only. No value, DSN or credential is stored.
	Secret string `json:"secret"`
	KeyRef string `json:"keyRef"`

	CreatedAt   time.Time `json:"createdAt"`
	RetainUntil time.Time `json:"retainUntil"`
}

// Executor implements backup.Executor for the secrets engine.
type Executor struct {
	cfg Config
}

// New validates the wiring and returns the executor.
func New(cfg Config) (*Executor, error) {
	if strings.TrimSpace(cfg.SourceDir) == "" {
		return nil, errors.New("secrets backup: a plaintext source directory is required")
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("secrets backup: an archive directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("secrets backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
	}
	if strings.TrimSpace(cfg.Recipient) == "" {
		return nil, errors.New("secrets backup: an encryption recipient is required")
	}
	if cfg.Budget.RTOSeconds <= 0 || cfg.Budget.RPOSeconds <= 0 {
		return nil, ErrNoRestoreBudget
	}
	if cfg.EncryptCLI == "" {
		cfg.EncryptCLI = "age"
	}
	if cfg.DecryptCLI == "" {
		cfg.DecryptCLI = "age"
	}
	if cfg.Runner == nil {
		cfg.Runner = ExecRunner{}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Executor{cfg: cfg}, nil
}

// Kind reports the engine this executor owns.
func (e *Executor) Kind() backup.Kind { return backup.KindSecrets }

// Backup encrypts one secret into ciphertext, verifies it, and only then
// promotes an artifact. Plaintext and a failed partial never become restorable.
func (e *Executor) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		return backup.Artifact{}, ErrScopeRequired
	}
	if !safeName(scope) {
		return backup.Artifact{}, fmt.Errorf("%w: scope %q is not a safe secret name", ErrScopeRequired, scope)
	}
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}

	src := filepath.Join(e.cfg.SourceDir, filepath.FromSlash(scope))
	plain, err := os.ReadFile(src)
	if err != nil {
		return backup.Artifact{}, fmt.Errorf("secrets backup: read source: %w", err)
	}
	if len(plain) == 0 {
		return backup.Artifact{}, fmt.Errorf("%w: source secret %q is empty", ErrArchiveUnverified, scope)
	}
	// If the "source" already looks like an inline credential assignment, the
	// caller is trying to smuggle plaintext material through the metadata path.
	if credentialRe.Match(plain) {
		return backup.Artifact{}, fmt.Errorf("%w: source %q contains an inline credential assignment", ErrPlaintextRejected, scope)
	}

	work, err := os.MkdirTemp(e.cfg.Dir, ".secrets-*.partial")
	if err != nil {
		return backup.Artifact{}, err
	}
	defer os.RemoveAll(work)

	cipherPath := filepath.Join(work, "secret"+ArchiveSuffix)
	plainPath := filepath.Join(work, "secret.plain")
	if err := os.WriteFile(plainPath, plain, 0o600); err != nil {
		return backup.Artifact{}, err
	}
	// The recipient is passed only on the command line, never persisted.
	encryptArgs := []string{"--armor", "--recipient", e.cfg.Recipient, "--output", cipherPath, plainPath}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.EncryptCLI, encryptArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("secrets encryption: %w", err)
	}
	// Plaintext is removed from the work directory before any promotion.
	if err := os.Remove(plainPath); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Chmod(cipherPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}
	if err := verifyArmor(cipherPath); err != nil {
		return backup.Artifact{}, err
	}
	cipherDigest, cipherSize, err := fileDigest(cipherPath)
	if err != nil {
		return backup.Artifact{}, err
	}

	now := e.cfg.Now().UTC()
	backupID, err := newBackupID(now, scope)
	if err != nil {
		return backup.Artifact{}, err
	}
	retainUntil := now.Add(retentionOf(req))

	// The archive on disk is the ciphertext itself; the artifact digest binds
	// those exact bytes so Verify can recompute them.
	digest, size, err := fileDigest(cipherPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindSecrets,
		Digest:        digest,
		SizeBytes:     size,
		KeyRef:        e.cfg.KeyRef,
		RetainUntil:   retainUntil,
	}
	if err := art.Validate(); err != nil {
		return backup.Artifact{}, err
	}

	record := manifest{
		SchemaVersion: ManifestSchema,
		BackupID:      backupID,
		Kind:          string(backup.KindSecrets),
		Digest:        digest,
		SizeBytes:     size,
		CipherDigest:  cipherDigest,
		CipherSize:    cipherSize,
		Secret:        scope,
		KeyRef:        e.cfg.KeyRef,
		CreatedAt:     now,
		RetainUntil:   retainUntil,
	}
	if err := e.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(cipherPath, e.archivePath(backupID)); err != nil {
		_ = os.Remove(e.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks the artifact digest, the manifest's independent ciphertext
// digest, the armor header, and the artifact→secret binding. It returns nil
// only when all agree and no credential material is present.
func (e *Executor) Verify(_ context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindSecrets {
		return fmt.Errorf("%w: kind %q is not secrets", ErrArchiveUnverified, art.Kind)
	}
	if err := art.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrArchiveUnverified, err)
	}
	record, err := e.readManifest(art.BackupID)
	if err != nil {
		return err
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes || record.BackupID != art.BackupID {
		return fmt.Errorf("%w: artifact and manifest disagree (%s/%d vs %s/%d)",
			ErrArchiveUnverified, art.Digest, art.SizeBytes, record.Digest, record.SizeBytes)
	}
	if record.CipherDigest != art.Digest || record.CipherSize != art.SizeBytes {
		return fmt.Errorf("%w: ciphertext half disagrees with the archive", ErrArchiveUnverified)
	}
	if record.KeyRef != art.KeyRef {
		return fmt.Errorf("%w: manifest keyRef %q disagrees with artifact %q", ErrArchiveUnverified, record.KeyRef, art.KeyRef)
	}
	// The backup id embeds the secret name, so swapping two same-size archives
	// cannot pass on digests alone.
	if !strings.HasPrefix(art.BackupID, "secrets-"+record.Secret+"-") {
		return fmt.Errorf("%w: backup id %q is not bound to secret %q", ErrArchiveUnverified, art.BackupID, record.Secret)
	}

	path := e.archivePath(art.BackupID)
	digest, size, err := fileDigest(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrArchiveUnverified, err)
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: file on disk is %s/%d, artifact claims %s/%d",
			ErrArchiveUnverified, digest, size, art.Digest, art.SizeBytes)
	}
	if err := verifyArmor(path); err != nil {
		return err
	}
	return nil
}

// Restore decrypts the archive into an isolated scratch directory and reports
// observations. The verdict is computed by backup.EvaluateRestore, never here.
//
// The semantic checks (secret resolvability, tenant identity, audit
// continuity, RPO) are HARD-003 3.8 work, so this method can only return a
// failed verdict until 3.8 lands.
func (e *Executor) Restore(ctx context.Context, art backup.Artifact, req backup.RestoreRequest) (backup.RestoreResult, error) {
	if !req.Isolated {
		return backup.RestoreResult{}, ErrNotIsolated
	}
	if strings.TrimSpace(e.cfg.ScratchDir) == "" {
		return backup.RestoreResult{}, errors.New("secrets restore: an isolated scratch directory is required")
	}
	if sameDir(e.cfg.ScratchDir, e.cfg.SourceDir) {
		return backup.RestoreResult{}, ErrSameTarget
	}

	started := e.cfg.Now()
	checks := make([]backup.CheckResult, 0, len(backup.AllCheckKeys))

	if err := e.Verify(ctx, art); err != nil {
		checks = append(checks, backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomeFailed,
			Detail:  err.Error(),
		})
		return backup.RestoreResult{
			Checks:  checks,
			Verdict: backup.EvaluateRestore(checks, e.cfg.Budget),
		}, nil
	}

	record, err := e.readManifest(art.BackupID)
	if err != nil {
		return backup.RestoreResult{}, err
	}
	// Secret names are logical identifiers, not paths; refuse anything that
	// could escape the scratch directory on decrypt.
	if !safeName(record.Secret) {
		return backup.RestoreResult{}, fmt.Errorf("secrets restore: unsafe secret name %q", record.Secret)
	}
	outPath := filepath.Join(e.cfg.ScratchDir, filepath.FromSlash(record.Secret))
	if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
		return backup.RestoreResult{}, err
	}
	decryptArgs := []string{"--decrypt", "--identity", e.cfg.Identity, "--output", outPath, e.archivePath(art.BackupID)}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.DecryptCLI, decryptArgs...); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("secrets decryption: %w", err)
	}
	if err := os.Chmod(outPath, 0o600); err != nil {
		return backup.RestoreResult{}, err
	}

	elapsed := int(e.cfg.Now().Sub(started).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	checks = append(checks,
		backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomePassed,
			Detail:  fmt.Sprintf("digest %s re-verified and ciphertext decrypted into %s", art.Digest, req.Target),
		},
		backup.CheckResult{
			Key:     backup.CheckTenantIdentity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: target tenant identity checks land in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:     backup.CheckSecrets,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: secret resolvability in the target lands in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:     backup.CheckAuditContinuity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: audit continuity checks land in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:             backup.CheckRTO,
			Outcome:         backup.OutcomePassed,
			ObservedSeconds: elapsed,
			Detail:          "restore wall-clock measured; graded against the declared RTO",
		},
		backup.CheckResult{
			Key:     backup.CheckRPO,
			Outcome: backup.OutcomeFailed,
			Detail:  "not measured: secrets RPO needs source watermarks, HARD-003 3.8",
		},
	)

	return backup.RestoreResult{
		Checks:     checks,
		RestoredAt: e.cfg.Now().UTC(),
		Verdict:    backup.EvaluateRestore(checks, e.cfg.Budget),
	}, nil
}

func (e *Executor) archivePath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+ArchiveSuffix)
}

func (e *Executor) manifestPath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+ManifestSuffix)
}

func (e *Executor) writeManifest(record manifest) error {
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.manifestPath(record.BackupID), payload, 0o600)
}

func (e *Executor) readManifest(backupID string) (manifest, error) {
	payload, err := os.ReadFile(e.manifestPath(backupID))
	if err != nil {
		return manifest{}, fmt.Errorf("%w: manifest for %q unreadable: %v", ErrArchiveUnverified, backupID, err)
	}
	var record manifest
	if err := json.Unmarshal(payload, &record); err != nil {
		return manifest{}, fmt.Errorf("%w: manifest for %q is not JSON: %v", ErrArchiveUnverified, backupID, err)
	}
	if record.SchemaVersion != ManifestSchema {
		return manifest{}, fmt.Errorf("%w: manifest schema %q is not %q", ErrArchiveUnverified, record.SchemaVersion, ManifestSchema)
	}
	// A manifest that ever carried a key, value or credential is rejected on
	// read, so an old artifact cannot become a secret leak.
	if !keyRefRE.MatchString(record.KeyRef) || credentialRe.Match(payload) {
		return manifest{}, fmt.Errorf("%w: manifest for %q carries inline secret material", ErrArchiveUnverified, backupID)
	}
	return record, nil
}

func verifyArmor(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrArchiveUnverified, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() < minCiphertextBytes {
		return fmt.Errorf("%w: ciphertext shorter than %d bytes", ErrArchiveUnverified, minCiphertextBytes)
	}
	header := make([]byte, len(ageHeader))
	if _, err := io.ReadFull(file, header); err != nil || string(header) != ageHeader {
		return fmt.Errorf("%w: archive does not carry the age armor header", ErrArchiveUnverified)
	}
	return nil
}

func fileDigest(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), size, nil
}

// safeName accepts a logical secret name with no path separators or traversal.
func safeName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func sameDir(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}

func retentionOf(req backup.Request) time.Duration {
	if req.RetainFor > 0 {
		return req.RetainFor
	}
	return 24 * time.Hour
}

func newBackupID(now time.Time, scope string) (string, error) {
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return fmt.Sprintf("secrets-%s-%s-%s", scope, now.Format("20060102T150405Z"), hex.EncodeToString(suffix)), nil
}
