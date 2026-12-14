// Package harbor is the HARD-003 Harbor engine behind backup.Executor.
//
// A Harbor restore point is two halves that are meaningless apart: the core
// metadata database (projects, repositories, users, policies) and the registry
// object storage (image blobs and manifests). Backing up only one half produces
// an artifact that restores into a broken Harbor, so this engine binds both
// halves into ONE outer tar artifact: metadata.dump (pg_dump custom format) and
// objects.tar (an object-store snapshot). Retention can therefore only keep or
// expire the pair together, never one half.
//
// It drives external CLIs (pg_dump / pg_restore and a configurable object-store
// snapshot command) instead of linking a database or S3 client, for the same
// reason the other engines do: neither hnbctl nor the backup worker should grow
// those dependencies to take a snapshot. Everything else -- hashing, tar
// structure, cross-checks -- is standard library only.
//
// Deliberately out of scope: the semantic restore checks (tenant identity,
// secret resolvability, audit continuity, RPO) and an S3-native object adapter
// (the default object CLI snapshots a filesystem-backed registry). Those belong
// to HARD-003 3.8 and a later real-server drill. This engine reports the
// semantic checks as failed observations so a Harbor restore can never grade
// successful before 3.8 lands.
package harbor

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	// ManifestSchema identifies the sidecar that records what backup.Artifact
	// cannot carry: the digest of each inner half and the object member count.
	ManifestSchema = "harbor-bundle-manifest/v1"

	BundleSuffix   = ".tar"
	ManifestSuffix = ".json"

	MetadataMember = "metadata.dump"
	ObjectMember   = "objects.tar"

	// minMetadataDumpBytes is a conservative floor: a pg_dump custom archive of
	// a real core database is far larger; a truncated or fake file is smaller.
	minMetadataDumpBytes = 512
)

var (
	// ErrScopeNotAllowed refuses a scope: a Harbor bundle is cluster-wide, not
	// per-plane. Allowing a plane here would let two "planes" share one bundle.
	ErrScopeNotAllowed = errors.New("harbor backup is cluster-wide; the request scope must be empty")
	// ErrNotIsolated refuses a restore that would land on the live instance.
	ErrNotIsolated = errors.New("harbor restore requires isolated scratch targets; refusing to overwrite live data")
	// ErrSameTarget refuses a restore whose scratch target is the live source.
	ErrSameTarget = errors.New("harbor restore scratch targets must differ from the live sources")
	// ErrBundleUnverified is returned when the bytes on disk no longer match the
	// artifact recorded for them.
	ErrBundleUnverified = errors.New("harbor bundle failed integrity verification")
	// ErrNoRestoreBudget is returned when the caller declared no RTO/RPO.
	ErrNoRestoreBudget = errors.New("harbor restore requires a declared RTO/RPO budget")

	keyRefRE     = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
	credentialRe = regexp.MustCompile(`(?i)(token|password|secret)=`)
)

// Runner executes one external command and returns stdout. Tests substitute a
// fake so the integrity logic is exercised without a database or object store;
// production uses ExecRunner.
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

// Config is the executor's wiring. Live sources and scratch targets are kept
// separate: confusing the two is exactly the failure ErrSameTarget guards.
type Config struct {
	// MetadataDSN is Harbor's core database DSN. It can carry a password; only
	// its host is ever written to an artifact sidecar.
	MetadataDSN string
	// ObjectSource is the object-store location to snapshot (a filesystem path
	// for the default filesystem-backed registry). Credentials are never stored.
	ObjectSource string

	// ScratchMetadataDSN and ScratchObjectDir are the isolated restore targets.
	// They must be configured up front and must differ from the live sources.
	ScratchMetadataDSN string
	ScratchObjectDir   string

	// Dir holds bundles and their manifests.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key.
	KeyRef string
	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget

	PGDump    string // default "pg_dump"
	PGRestore string // default "pg_restore"
	// ObjectCLI snapshots ObjectSource into a tar. Default "tar", invoked as
	// `-cf <path> -C <ObjectSource> .`.
	ObjectCLI string

	Runner Runner
	Now    func() time.Time
}

// manifest is the sidecar written next to every bundle.
type manifest struct {
	SchemaVersion string `json:"schemaVersion"`
	BackupID      string `json:"backupId"`
	Kind          string `json:"kind"`
	Digest        string `json:"digest"`
	SizeBytes     int64  `json:"sizeBytes"`

	// Each half is hashed independently so a re-tarred bundle with a swapped
	// metadata/object pair cannot pass on the outer digest alone.
	MetadataDigest string `json:"metadataDigest"`
	MetadataSize   int64  `json:"metadataSize"`
	ObjectDigest   string `json:"objectDigest"`
	ObjectSize     int64  `json:"objectSize"`
	ObjectMembers  int    `json:"objectMembers"`

	// Only redacted provenance is stored; the DSN and object URL are never.
	MetadataHost string `json:"metadataHost"`
	ObjectHost   string `json:"objectHost"`
	KeyRef       string `json:"keyRef"`

	CreatedAt   time.Time `json:"createdAt"`
	RetainUntil time.Time `json:"retainUntil"`
}

// Executor implements backup.Executor for the Harbor engine.
type Executor struct {
	cfg Config
}

// New validates the wiring and returns the executor.
func New(cfg Config) (*Executor, error) {
	if strings.TrimSpace(cfg.MetadataDSN) == "" {
		return nil, errors.New("harbor backup: a metadata DSN is required")
	}
	if strings.TrimSpace(cfg.ObjectSource) == "" {
		return nil, errors.New("harbor backup: an object-store source is required")
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("harbor backup: a bundle directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("harbor backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
	}
	if cfg.Budget.RTOSeconds <= 0 || cfg.Budget.RPOSeconds <= 0 {
		return nil, ErrNoRestoreBudget
	}
	if cfg.PGDump == "" {
		cfg.PGDump = "pg_dump"
	}
	if cfg.PGRestore == "" {
		cfg.PGRestore = "pg_restore"
	}
	if cfg.ObjectCLI == "" {
		cfg.ObjectCLI = "tar"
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
func (e *Executor) Kind() backup.Kind { return backup.KindHarbor }

// Backup captures both Harbor halves, verifies them, and only then promotes a
// single bundle to an artifact. A half that fails verification is deleted with
// the whole work directory; it never becomes a restorable artifact.
func (e *Executor) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	if strings.TrimSpace(req.Scope) != "" {
		return backup.Artifact{}, ErrScopeNotAllowed
	}
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}
	work, err := os.MkdirTemp(e.cfg.Dir, ".harbor-*.partial")
	if err != nil {
		return backup.Artifact{}, err
	}
	defer os.RemoveAll(work)

	metadataPath := filepath.Join(work, MetadataMember)
	objectPath := filepath.Join(work, ObjectMember)

	// pg_dump custom format; the DSN (with its password) stays on the command
	// line, never in a file we write.
	dumpArgs := []string{"--format=custom", "--compress=9", "--no-owner", "--no-privileges", "--file", metadataPath, e.cfg.MetadataDSN}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.PGDump, dumpArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("harbor metadata pg_dump: %w", err)
	}
	if err := os.Chmod(metadataPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}
	// A zero-length or HTML error page saved as a dump is the classic false
	// artifact; the custom-format magic plus a size floor reject it.
	if err := verifyDumpMagic(metadataPath); err != nil {
		return backup.Artifact{}, err
	}
	metadataSize, err := fileSize(metadataPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	if metadataSize < minMetadataDumpBytes {
		return backup.Artifact{}, fmt.Errorf("%w: metadata dump is only %d bytes", ErrBundleUnverified, metadataSize)
	}

	objectArgs := []string{"-cf", objectPath, "-C", e.cfg.ObjectSource, "."}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.ObjectCLI, objectArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("harbor object snapshot: %w", err)
	}
	if err := os.Chmod(objectPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}
	objectMembers, err := tarMemberNames(objectPath)
	if err != nil || len(objectMembers) == 0 {
		return backup.Artifact{}, fmt.Errorf("%w: object snapshot is not a non-empty tar (members=%d, err=%v)",
			ErrBundleUnverified, len(objectMembers), err)
	}

	metadataDigest, _, err := fileDigest(metadataPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	objectDigest, objectSize, err := fileDigest(objectPath)
	if err != nil {
		return backup.Artifact{}, err
	}

	now := e.cfg.Now().UTC()
	backupID, err := newBackupID(now)
	if err != nil {
		return backup.Artifact{}, err
	}
	retainUntil := now.Add(retentionOf(req))

	// Bind both halves into one outer tar so retention keeps/expires them as a
	// pair. The outer digest is what backup.Artifact carries.
	bundlePath := filepath.Join(work, "bundle.tar")
	if err := writeBundle(bundlePath, map[string]string{
		MetadataMember: metadataPath,
		ObjectMember:   objectPath,
	}); err != nil {
		return backup.Artifact{}, err
	}
	digest, size, err := fileDigest(bundlePath)
	if err != nil {
		return backup.Artifact{}, err
	}

	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindHarbor,
		Digest:        digest,
		SizeBytes:     size,
		KeyRef:        e.cfg.KeyRef,
		RetainUntil:   retainUntil,
	}
	if err := art.Validate(); err != nil {
		return backup.Artifact{}, err
	}

	record := manifest{
		SchemaVersion:  ManifestSchema,
		BackupID:       backupID,
		Kind:           string(backup.KindHarbor),
		Digest:         digest,
		SizeBytes:      size,
		MetadataDigest: metadataDigest,
		MetadataSize:   metadataSize,
		ObjectDigest:   objectDigest,
		ObjectSize:     objectSize,
		ObjectMembers:  len(objectMembers),
		MetadataHost:   sourceHost(e.cfg.MetadataDSN),
		ObjectHost:     sourceHost(e.cfg.ObjectSource),
		KeyRef:         e.cfg.KeyRef,
		CreatedAt:      now,
		RetainUntil:    retainUntil,
	}
	if err := e.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(bundlePath, e.bundlePath(backupID)); err != nil {
		_ = os.Remove(e.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks the outer digest, then re-opens the bundle and recomputes
// each inner half against the sidecar. It returns nil only when all agree.
func (e *Executor) Verify(_ context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindHarbor {
		return fmt.Errorf("%w: kind %q is not harbor", ErrBundleUnverified, art.Kind)
	}
	if err := art.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrBundleUnverified, err)
	}
	record, err := e.readManifest(art.BackupID)
	if err != nil {
		return err
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes || record.BackupID != art.BackupID {
		return fmt.Errorf("%w: artifact and manifest disagree (artifact %s/%d, manifest %s/%d)",
			ErrBundleUnverified, art.Digest, art.SizeBytes, record.Digest, record.SizeBytes)
	}

	path := e.bundlePath(art.BackupID)
	digest, size, err := fileDigest(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBundleUnverified, err)
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: file on disk is %s/%d, artifact claims %s/%d",
			ErrBundleUnverified, digest, size, art.Digest, art.SizeBytes)
	}

	members, err := readBundle(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBundleUnverified, err)
	}
	if len(members) != 2 {
		return fmt.Errorf("%w: bundle has %d members, want the metadata/object pair", ErrBundleUnverified, len(members))
	}
	metadata, ok := members[MetadataMember]
	if !ok {
		return fmt.Errorf("%w: bundle is missing %q", ErrBundleUnverified, MetadataMember)
	}
	objects, ok := members[ObjectMember]
	if !ok {
		return fmt.Errorf("%w: bundle is missing %q", ErrBundleUnverified, ObjectMember)
	}
	if len(metadata) < minMetadataDumpBytes || !bytes.HasPrefix(metadata, []byte("PGDMP")) {
		return fmt.Errorf("%w: inner metadata half is not a pg_dump custom archive", ErrBundleUnverified)
	}
	objectNames, err := tarMemberNamesFromBytes(objects)
	if err != nil || len(objectNames) == 0 {
		return fmt.Errorf("%w: inner object half is not a non-empty tar (err=%v)", ErrBundleUnverified, err)
	}
	if len(objectNames) != record.ObjectMembers {
		return fmt.Errorf("%w: object member count %d, manifest recorded %d",
			ErrBundleUnverified, len(objectNames), record.ObjectMembers)
	}
	mdDigest := "sha256:" + hex.EncodeToString(sha256Bytes(metadata))
	objDigest := "sha256:" + hex.EncodeToString(sha256Bytes(objects))
	if mdDigest != record.MetadataDigest || int64(len(metadata)) != record.MetadataSize {
		return fmt.Errorf("%w: metadata half is %s/%d, manifest recorded %s/%d",
			ErrBundleUnverified, mdDigest, len(metadata), record.MetadataDigest, record.MetadataSize)
	}
	if objDigest != record.ObjectDigest || int64(len(objects)) != record.ObjectSize {
		return fmt.Errorf("%w: object half is %s/%d, manifest recorded %s/%d",
			ErrBundleUnverified, objDigest, len(objects), record.ObjectDigest, record.ObjectSize)
	}
	return nil
}

// Restore restores both halves into isolated scratch targets and reports
// observations. The verdict is computed by backup.EvaluateRestore, never here.
//
// The semantic checks (tenant identity, secrets, audit continuity, RPO) are
// HARD-003 3.8 work, so this method can only ever return a failed verdict.
func (e *Executor) Restore(ctx context.Context, art backup.Artifact, req backup.RestoreRequest) (backup.RestoreResult, error) {
	if !req.Isolated {
		return backup.RestoreResult{}, ErrNotIsolated
	}
	if strings.TrimSpace(e.cfg.ScratchMetadataDSN) == "" || strings.TrimSpace(e.cfg.ScratchObjectDir) == "" {
		return backup.RestoreResult{}, errors.New("harbor restore: isolated scratch metadata DSN and object dir are both required")
	}
	if e.cfg.ScratchMetadataDSN == e.cfg.MetadataDSN || e.cfg.ScratchObjectDir == e.cfg.ObjectSource {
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

	members, err := readBundle(e.bundlePath(art.BackupID))
	if err != nil {
		return backup.RestoreResult{}, fmt.Errorf("harbor restore: reopen bundle: %w", err)
	}
	work, err := os.MkdirTemp(e.cfg.Dir, ".harbor-restore-*")
	if err != nil {
		return backup.RestoreResult{}, err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, MetadataMember), members[MetadataMember], 0o600); err != nil {
		return backup.RestoreResult{}, err
	}
	if err := os.WriteFile(filepath.Join(work, ObjectMember), members[ObjectMember], 0o600); err != nil {
		return backup.RestoreResult{}, err
	}

	restoreArgs := []string{"--no-owner", "--no-privileges", "--dbname", e.cfg.ScratchMetadataDSN, filepath.Join(work, MetadataMember)}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.PGRestore, restoreArgs...); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("harbor metadata pg_restore: %w", err)
	}
	// Unpack the object half into the isolated scratch directory, rejecting any
	// member that escapes it.
	if err := unpackTarToDir(members[ObjectMember], e.cfg.ScratchObjectDir); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("harbor object restore: %w", err)
	}

	elapsed := int(e.cfg.Now().Sub(started).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	checks = append(checks,
		backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomePassed,
			Detail:  fmt.Sprintf("digest %s and both inner halves re-verified before restore into %s", art.Digest, req.Target),
		},
		backup.CheckResult{
			Key:     backup.CheckTenantIdentity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: Harbor project/tenant identity checks land in HARD-003 3.8",
		},
		backup.CheckResult{
			Key:     backup.CheckSecrets,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: secret resolvability checks land in HARD-003 3.8",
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
			Detail:  "not measured: Harbor RPO needs source watermarks for both halves, HARD-003 3.8",
		},
	)

	return backup.RestoreResult{
		Checks:     checks,
		RestoredAt: e.cfg.Now().UTC(),
		Verdict:    backup.EvaluateRestore(checks, e.cfg.Budget),
	}, nil
}

func (e *Executor) bundlePath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+BundleSuffix)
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
		return manifest{}, fmt.Errorf("%w: manifest for %q unreadable: %v", ErrBundleUnverified, backupID, err)
	}
	var record manifest
	if err := json.Unmarshal(payload, &record); err != nil {
		return manifest{}, fmt.Errorf("%w: manifest for %q is not JSON: %v", ErrBundleUnverified, backupID, err)
	}
	if record.SchemaVersion != ManifestSchema {
		return manifest{}, fmt.Errorf("%w: manifest schema %q is not %q", ErrBundleUnverified, record.SchemaVersion, ManifestSchema)
	}
	// A manifest that ever carried a DSN, object URL or credentials is rejected
	// on read as well, so an old artifact cannot become a credential leak.
	if strings.Contains(record.MetadataHost, "@") || strings.Contains(record.ObjectHost, "://") || credentialRe.Match(payload) {
		return manifest{}, fmt.Errorf("%w: manifest for %q carries credentials or a source URL", ErrBundleUnverified, backupID)
	}
	return record, nil
}

// writeBundle packs named files into an outer tar in sorted order, so the same
// halves always produce the same bundle bytes.
func writeBundle(out string, files map[string]string) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	file, err := os.Create(out)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(file)
	for _, name := range names {
		info, err := os.Stat(files[name])
		if err != nil {
			_ = tw.Close()
			_ = file.Close()
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: info.Size(), Typeflag: tar.TypeReg}); err != nil {
			_ = tw.Close()
			_ = file.Close()
			return err
		}
		src, err := os.Open(files[name])
		if err != nil {
			_ = tw.Close()
			_ = file.Close()
			return err
		}
		_, copyErr := io.Copy(tw, src)
		_ = src.Close()
		if copyErr != nil {
			_ = tw.Close()
			_ = file.Close()
			return copyErr
		}
	}
	if err := tw.Close(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// writeByteBundle packs in-memory named members into a sorted outer tar. It is
// used by tests to construct a re-tarred bundle with swapped halves.
func writeByteBundle(out string, files map[string][]byte) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	file, err := os.Create(out)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(file)
	for _, name := range names {
		payload := files[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(payload)), Typeflag: tar.TypeReg}); err != nil {
			_ = tw.Close()
			_ = file.Close()
			return err
		}
		if _, err := tw.Write(payload); err != nil {
			_ = tw.Close()
			_ = file.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// readBundle returns the regular members of an outer tar, rejecting duplicate
// names and members that escape the archive with "..".
func readBundle(path string) (map[string][]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readBundleFromReader(file)
}

func readBundleFromReader(r io.Reader) (map[string][]byte, error) {
	tr := tar.NewReader(r)
	members := make(map[string][]byte)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading bundle tar: %w", err)
		}
		name := filepath.ToSlash(header.Name)
		if name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return nil, fmt.Errorf("bundle member %q escapes the archive", header.Name)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if _, exists := members[name]; exists {
			return nil, fmt.Errorf("bundle has duplicate member %q", name)
		}
		members[name], err = io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
	}
	return members, nil
}

func tarMemberNames(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	tr := tar.NewReader(file)
	names := []string{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg {
			names = append(names, header.Name)
		}
	}
	return names, nil
}

func tarMemberNamesFromBytes(payload []byte) ([]string, error) {
	tr := tar.NewReader(bytes.NewReader(payload))
	names := []string{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg {
			names = append(names, header.Name)
		}
	}
	return names, nil
}

// unpackTarToDir extracts regular members into dst, rejecting path traversal.
func unpackTarToDir(payload []byte, dst string) error {
	tr := tar.NewReader(bytes.NewReader(payload))
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := filepath.ToSlash(header.Name)
		if name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return fmt.Errorf("object member %q escapes the target", header.Name)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, tr)
		_ = out.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func verifyDumpMagic(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBundleUnverified, err)
	}
	defer file.Close()
	header := make([]byte, 5)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf("%w: metadata dump shorter than a header: %v", ErrBundleUnverified, err)
	}
	if string(header) != "PGDMP" {
		return fmt.Errorf("%w: metadata dump does not start with the pg_dump magic %q", ErrBundleUnverified, "PGDMP")
	}
	return nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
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

func sha256Bytes(payload []byte) []byte {
	hash := sha256.Sum256(payload)
	return hash[:]
}

// sourceHost returns the host of a URL/DSN without credentials. A filesystem
// source (no URL scheme) returns empty -- a local path must not be persisted.
func sourceHost(source string) string {
	trimmed := strings.TrimSpace(source)
	if !strings.Contains(trimmed, "://") {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	return parsed.Host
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
	return fmt.Sprintf("harbor-%s-%s", now.Format("20060102T150405Z"), hex.EncodeToString(suffix)), nil
}
