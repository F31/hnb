// Package etcd is the HARD-003 etcd backup engine behind backup.Executor.
//
// It drives `etcdctl` instead of linking the etcd client, because neither
// hnbctl nor the backup worker should grow a gRPC dependency to take a
// snapshot. The snapshot file is treated as evidence, not as output: a file
// that cannot be re-hashed and cross-checked against its own status record is
// not an artifact, it is just bytes.
//
// Deliberately out of scope: the etcd *semantic* restore checks (tenant
// identity, secret resolvability, audit continuity, RPO). Those belong to
// HARD-003 3.8. This engine reports them as failed observations rather than
// optimistically passing them, so a restore of an etcd snapshot can never grade
// as successful before 3.8 lands.
package etcd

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
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	// ManifestSchema identifies the sidecar that records what backup.Artifact
	// cannot carry: the etcd-internal hash and revision. Without them a swapped
	// snapshot from the same cluster would still re-hash cleanly.
	ManifestSchema = "etcd-snapshot-manifest/v1"

	SnapshotSuffix = ".snapshot"
	ManifestSuffix = ".json"
)

var (
	// ErrNotIsolated refuses a restore that would land on live data.
	ErrNotIsolated = errors.New("etcd restore requires an isolated target; refusing to overwrite live data")
	// ErrSnapshotUnverified is returned when the bytes on disk no longer match
	// the artifact that was recorded for them.
	ErrSnapshotUnverified = errors.New("etcd snapshot failed integrity verification")
	// ErrNoRestoreBudget is returned when the caller declared no RTO/RPO.
	ErrNoRestoreBudget = errors.New("etcd restore requires a declared RTO/RPO budget")

	endpointRE = regexp.MustCompile(`^(?:https?|unix)://\S+$|^\S+:\d+$`)
	keyRefRE   = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
)

// Runner executes one etcdctl invocation and returns stdout. Tests substitute a
// fake so the integrity logic is exercised without a cluster; production uses
// ExecRunner.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout []byte, err error)
}

// ExecRunner is the production Runner.
type ExecRunner struct {
	// Stderr receives etcdctl diagnostics. Nil discards them.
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

// Config is the executor's wiring. Every field that could silently default to
// something unsafe (endpoints, directory, key reference) is required.
type Config struct {
	// Endpoints are the etcd client URLs the snapshot is taken from.
	Endpoints []string
	// Etcdctl is the binary name or absolute path. Defaults to "etcdctl".
	Etcdctl string
	// Dir holds snapshots and their manifests.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key.
	KeyRef string
	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget

	DialTimeout    time.Duration
	CommandTimeout time.Duration

	Runner Runner
	Now    func() time.Time
}

// Status is the subset of `etcdctl snapshot status --write-out=json` this
// engine depends on.
type Status struct {
	Hash      uint64
	Revision  int64
	TotalKeys int64
	TotalSize int64
}

// manifest is the sidecar written next to every snapshot.
type manifest struct {
	SchemaVersion string    `json:"schemaVersion"`
	BackupID      string    `json:"backupId"`
	Kind          string    `json:"kind"`
	Digest        string    `json:"digest"`
	SizeBytes     int64     `json:"sizeBytes"`
	Hash          uint64    `json:"hash"`
	Revision      int64     `json:"revision"`
	TotalKeys     int64     `json:"totalKeys"`
	TotalSize     int64     `json:"totalSize"`
	Endpoints     []string  `json:"endpoints"`
	KeyRef        string    `json:"keyRef"`
	CreatedAt     time.Time `json:"createdAt"`
	RetainUntil   time.Time `json:"retainUntil"`
}

// Executor implements backup.Executor for the etcd engine.
type Executor struct {
	cfg Config
}

// New validates the wiring and returns the executor.
func New(cfg Config) (*Executor, error) {
	if len(cfg.Endpoints) == 0 {
		return nil, errors.New("etcd backup: at least one endpoint is required")
	}
	for _, endpoint := range cfg.Endpoints {
		if !endpointRE.MatchString(endpoint) {
			return nil, fmt.Errorf("etcd backup: endpoint %q is not a URL or host:port", endpoint)
		}
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("etcd backup: a snapshot directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("etcd backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
	}
	if cfg.Budget.RTOSeconds <= 0 || cfg.Budget.RPOSeconds <= 0 {
		return nil, ErrNoRestoreBudget
	}
	if cfg.Etcdctl == "" {
		cfg.Etcdctl = "etcdctl"
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 5 * time.Second
	}
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = 10 * time.Minute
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
func (e *Executor) Kind() backup.Kind { return backup.KindEtcd }

// Backup takes a snapshot, verifies it immediately, and only then promotes it to
// an artifact. A snapshot that fails verification is deleted, never returned.
func (e *Executor) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}
	tmp, err := os.CreateTemp(e.cfg.Dir, ".etcd-*.partial")
	if err != nil {
		return backup.Artifact{}, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	// etcdctl refuses to write over an existing file, so drop the placeholder.
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	saveArgs := append(e.commonArgs(), "snapshot", "save", tmpPath)
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.Etcdctl, saveArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("etcdctl snapshot save: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}

	digest, size, err := fileDigest(tmpPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	status, err := e.snapshotStatus(ctx, tmpPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	if err := status.verify(); err != nil {
		return backup.Artifact{}, fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}

	now := e.cfg.Now().UTC()
	backupID, err := newBackupID(now)
	if err != nil {
		return backup.Artifact{}, err
	}
	retainUntil := now.Add(retentionOf(req))

	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindEtcd,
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
		Kind:          string(backup.KindEtcd),
		Digest:        digest,
		SizeBytes:     size,
		Hash:          status.Hash,
		Revision:      status.Revision,
		TotalKeys:     status.TotalKeys,
		TotalSize:     status.TotalSize,
		Endpoints:     append([]string(nil), e.cfg.Endpoints...),
		KeyRef:        e.cfg.KeyRef,
		CreatedAt:     now,
		RetainUntil:   retainUntil,
	}
	if err := e.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(tmpPath, e.snapshotPath(backupID)); err != nil {
		_ = os.Remove(e.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks an artifact against the bytes on disk and the status recorded
// when it was taken. It returns nil only when all four agree.
func (e *Executor) Verify(ctx context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindEtcd {
		return fmt.Errorf("%w: kind %q is not etcd", ErrSnapshotUnverified, art.Kind)
	}
	if err := art.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	record, err := e.readManifest(art.BackupID)
	if err != nil {
		return err
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes || record.BackupID != art.BackupID {
		return fmt.Errorf("%w: artifact and manifest disagree (artifact %s/%d, manifest %s/%d)",
			ErrSnapshotUnverified, art.Digest, art.SizeBytes, record.Digest, record.SizeBytes)
	}

	path := e.snapshotPath(art.BackupID)
	digest, size, err := fileDigest(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: file on disk is %s/%d, artifact claims %s/%d",
			ErrSnapshotUnverified, digest, size, art.Digest, art.SizeBytes)
	}

	status, err := e.snapshotStatus(ctx, path)
	if err != nil {
		return err
	}
	if err := status.verify(); err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if status.Hash != record.Hash || status.Revision != record.Revision {
		return fmt.Errorf("%w: status reports hash=%d revision=%d, manifest recorded hash=%d revision=%d",
			ErrSnapshotUnverified, status.Hash, status.Revision, record.Hash, record.Revision)
	}
	return nil
}

// Restore restores into an isolated target and reports observations. The verdict
// is computed by backup.EvaluateRestore, never hand-written here.
//
// Because the semantic checks (tenant identity, secrets, audit continuity, RPO)
// are not implemented until HARD-003 3.8, this method can only ever return a
// failed verdict. That is intentional: a restore that cannot be fully verified
// must keep the restore task failed and leave the previous backup set in place.
func (e *Executor) Restore(ctx context.Context, art backup.Artifact, req backup.RestoreRequest) (backup.RestoreResult, error) {
	if !req.Isolated {
		return backup.RestoreResult{}, ErrNotIsolated
	}
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.RestoreResult{}, err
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

	dataDir, err := os.MkdirTemp(e.cfg.Dir, ".etcd-restore-*")
	if err != nil {
		return backup.RestoreResult{}, err
	}
	defer os.RemoveAll(dataDir)

	restoreArgs := append(e.commonArgs(), "snapshot", "restore", e.snapshotPath(art.BackupID), "--data-dir="+dataDir)
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.Etcdctl, restoreArgs...); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("etcdctl snapshot restore: %w", err)
	}

	elapsed := int(e.cfg.Now().Sub(started).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	checks = append(checks,
		backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomePassed,
			Detail:  fmt.Sprintf("digest %s and etcd revision re-verified before restore into %s", art.Digest, req.Target),
		},
		backup.CheckResult{
			Key:     backup.CheckTenantIdentity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: etcd tenant identity checks land in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:     backup.CheckSecrets,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: etcd secret resolvability checks land in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:     backup.CheckAuditContinuity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: etcd audit continuity checks land in HARD-003 3.8",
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
			Detail:  "not measured: etcd RPO requires a source revision watermark, HARD-003 3.8",
		},
	)

	return backup.RestoreResult{
		Checks:     checks,
		RestoredAt: e.cfg.Now().UTC(),
		Verdict:    backup.EvaluateRestore(checks, e.cfg.Budget),
	}, nil
}

func (e *Executor) commonArgs() []string {
	return []string{
		"--endpoints=" + strings.Join(e.cfg.Endpoints, ","),
		"--dial-timeout=" + e.cfg.DialTimeout.String(),
		"--command-timeout=" + e.cfg.CommandTimeout.String(),
	}
}

func (e *Executor) snapshotStatus(ctx context.Context, path string) (Status, error) {
	out, err := e.cfg.Runner.Run(ctx, e.cfg.Etcdctl, "snapshot", "status", path, "--write-out=json")
	if err != nil {
		return Status{}, fmt.Errorf("etcdctl snapshot status: %w", err)
	}
	status, err := parseStatus(out)
	if err != nil {
		return Status{}, err
	}
	return status, nil
}

func (e *Executor) snapshotPath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+SnapshotSuffix)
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
		return manifest{}, fmt.Errorf("%w: manifest for %q unreadable: %v", ErrSnapshotUnverified, backupID, err)
	}
	var record manifest
	if err := json.Unmarshal(payload, &record); err != nil {
		return manifest{}, fmt.Errorf("%w: manifest for %q is not JSON: %v", ErrSnapshotUnverified, backupID, err)
	}
	if record.SchemaVersion != ManifestSchema {
		return manifest{}, fmt.Errorf("%w: manifest schema %q is not %q", ErrSnapshotUnverified, record.SchemaVersion, ManifestSchema)
	}
	return record, nil
}

// verify rejects empty or unreadable snapshots. revision 0 means the snapshot
// captured no write history; totalKeys 0 means it captured no keys. Either one
// alone is a corrupt or empty snapshot, not a small one.
func (s Status) verify() error {
	if s.Revision <= 0 {
		return fmt.Errorf("snapshot reports revision %d; an empty snapshot is not a backup", s.Revision)
	}
	if s.TotalKeys <= 0 {
		return fmt.Errorf("snapshot reports %d keys; refusing to treat an empty snapshot as a backup", s.TotalKeys)
	}
	if s.Hash == 0 {
		return errors.New("snapshot reports hash 0; the status record does not identify the bytes")
	}
	return nil
}

// parseStatus decodes `snapshot status --write-out=json`. etcdctl has shipped
// both camelCase and kebab-case field names, and both numbers and quoted numbers,
// so all four spellings are accepted and anything else is an error.
func parseStatus(raw []byte) (Status, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return Status{}, fmt.Errorf("etcdctl snapshot status returned unparsable JSON: %w", err)
	}
	hash, err := numericField(doc, "hash")
	if err != nil {
		return Status{}, err
	}
	revision, err := numericField(doc, "revision")
	if err != nil {
		return Status{}, err
	}
	keys, err := numericField(doc, "totalKey", "total-key", "totalKeys", "total-keys")
	if err != nil {
		return Status{}, err
	}
	size, err := numericField(doc, "totalSize", "total-size")
	if err != nil {
		return Status{}, err
	}
	return Status{Hash: uint64(hash), Revision: revision, TotalKeys: keys, TotalSize: size}, nil
}

func numericField(doc map[string]any, names ...string) (int64, error) {
	for _, name := range names {
		value, ok := doc[name]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case json.Number:
			parsed, err := typed.Int64()
			if err != nil {
				return 0, fmt.Errorf("snapshot status field %q is not an integer: %v", name, err)
			}
			return parsed, nil
		case string:
			parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
			if err != nil {
				return 0, fmt.Errorf("snapshot status field %q is not an integer: %v", name, err)
			}
			return parsed, nil
		default:
			return 0, fmt.Errorf("snapshot status field %q has unsupported type %T", name, value)
		}
	}
	return 0, fmt.Errorf("snapshot status is missing %q", strings.Join(names, "/"))
}

func retentionOf(req backup.Request) time.Duration {
	if req.RetainFor > 0 {
		return req.RetainFor
	}
	return 24 * time.Hour
}

func newBackupID(now time.Time) (string, error) {
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return "etcd-" + now.Format("20060102T150405Z") + "-" + hex.EncodeToString(suffix), nil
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
