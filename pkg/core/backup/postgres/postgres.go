// Package postgres is the HARD-003 PostgreSQL plane engine behind
// backup.Executor.
//
// It backs up each plane (platform, market, artifact) with pg_dump and records
// the instance's PITR capability next to the artifact, because a logical dump
// and a point-in-time recovery are not the same claim:
//
//   - A plane dump restores the plane's *content* at dump time. Its RPO is the
//     dump interval, and no amount of WAL replay can improve that.
//   - PITR replays WAL from a physical base backup. It needs wal_level=replica,
//     archive_mode=on and a working archive_command, none of which a logical
//     dump provides.
//
// So this engine records whether PITR was even available when the artifact was
// taken, and refuses a PITR request against a logical artifact instead of
// pretending the dump can be replayed. Restoring a plane is what this package
// does; PITR execution is physical and belongs to a separate engine contract.
package postgres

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
	"sort"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	// ManifestSchema identifies the plane sidecar. It carries the PITR snapshot
	// and the source identity that Artifact has no room for.
	ManifestSchema = "postgres-plane-manifest/v1"

	DumpSuffix     = ".dump"
	ManifestSuffix = ".json"
)

var (
	// ErrPlaneRequired refuses a backup that does not say which plane it captures.
	// "All three planes" is three artifacts, not one.
	ErrPlaneRequired = errors.New("postgres backup requires an explicit plane")
	// ErrPlaneUnknown is returned for a plane outside the closed set.
	ErrPlaneUnknown = errors.New("postgres backup: plane is not in the closed set")
	// ErrNotIsolated refuses a restore that would land on live data.
	ErrNotIsolated = errors.New("postgres restore requires an isolated target; refusing to overwrite live data")
	// ErrDumpUnverified is returned when the bytes on disk no longer match the
	// artifact recorded for them.
	ErrDumpUnverified = errors.New("postgres dump failed integrity verification")
	// ErrPITRUnavailable is returned instead of attempting a replay a logical dump
	// cannot support.
	ErrPITRUnavailable = errors.New("postgres PITR requires a physical base backup with archived WAL; a logical plane dump cannot be replayed")
	// ErrNoRestoreBudget is returned when the caller declared no RTO/RPO.
	ErrNoRestoreBudget = errors.New("postgres restore requires a declared RTO/RPO budget")

	keyRefRE = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
	hostRE   = regexp.MustCompile(`@([^/:?]+)`)
)

// Runner executes one external command and returns stdout. Tests substitute a
// fake so the integrity logic is exercised without a database.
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

// PlaneConfig is one plane's source and scratch target.
//
// ScratchDSN is only used by Restore (it must point at a throwaway database);
// SourceDSN is used by Backup and by the PITR capability probe.
type PlaneConfig struct {
	SourceDSN  string
	Database   string
	ScratchDSN string
}

// Config is the executor's wiring.
type Config struct {
	// Planes must cover the planes this installation actually runs. Each plane
	// is backed up separately; there is no "all planes" artifact.
	Planes map[backup.Plane]PlaneConfig
	// Dir holds dumps and their manifests.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key.
	KeyRef string
	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget

	PGDump    string
	PGRestore string
	PSQL      string

	Runner Runner
	Now    func() time.Time
}

// PITRStatus is what the instance reported about point-in-time recovery at the
// moment the artifact was taken.
type PITRStatus struct {
	WALLevel       string `json:"walLevel"`
	ArchiveMode    string `json:"archiveMode"`
	ArchiveCommand string `json:"archiveCommand"`
	InRecovery     bool   `json:"inRecovery"`
	CurrentLSN     string `json:"currentLsn"`

	// Ready is true only when WAL archiving is actually configured. A logical
	// dump never sets it.
	Ready bool `json:"ready"`
}

// manifest is the sidecar written next to every dump.
type manifest struct {
	SchemaVersion string `json:"schemaVersion"`
	BackupID      string `json:"backupId"`
	Kind          string `json:"kind"`
	Plane         string `json:"plane"`
	Digest        string `json:"digest"`
	SizeBytes     int64  `json:"sizeBytes"`
	Database      string `json:"database"`
	// SourceHost is recorded for provenance; the DSN itself is never written,
	// because it carries a password.
	SourceHost  string     `json:"sourceHost"`
	PITR        PITRStatus `json:"pitr"`
	KeyRef      string     `json:"keyRef"`
	CreatedAt   time.Time  `json:"createdAt"`
	RetainUntil time.Time  `json:"retainUntil"`
}

// Executor implements backup.Executor for the PostgreSQL planes.
type Executor struct {
	cfg Config
}

// New validates the wiring and returns the executor.
func New(cfg Config) (*Executor, error) {
	if len(cfg.Planes) == 0 {
		return nil, errors.New("postgres backup: at least one plane is required")
	}
	for plane, planeCfg := range cfg.Planes {
		if !isPlane(plane) {
			return nil, fmt.Errorf("%w: %q", ErrPlaneUnknown, plane)
		}
		if strings.TrimSpace(planeCfg.SourceDSN) == "" {
			return nil, fmt.Errorf("postgres backup: plane %q has no source DSN", plane)
		}
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("postgres backup: a dump directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("postgres backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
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
	if cfg.PSQL == "" {
		cfg.PSQL = "psql"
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
func (e *Executor) Kind() backup.Kind { return backup.KindPostgres }

// Planes lists the configured planes in contract order.
func (e *Executor) Planes() []backup.Plane {
	planes := make([]backup.Plane, 0, len(e.cfg.Planes))
	for plane := range e.cfg.Planes {
		planes = append(planes, plane)
	}
	sort.Slice(planes, func(i, j int) bool { return planes[i] < planes[j] })
	return planes
}

// Backup implements backup.Executor by reading the target plane from req.Scope.
// A scheduler that captures every plane calls BackupPlane once per plane.
func (e *Executor) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	plane := backup.Plane(strings.TrimSpace(req.Scope))
	if plane == "" {
		return backup.Artifact{}, ErrPlaneRequired
	}
	return e.BackupPlane(ctx, plane, req)
}

// BackupPlane dumps one plane, verifies the dump and records the PITR snapshot.
func (e *Executor) BackupPlane(ctx context.Context, plane backup.Plane, req backup.Request) (backup.Artifact, error) {
	planeCfg, ok := e.cfg.Planes[plane]
	if !ok {
		return backup.Artifact{}, fmt.Errorf("%w: %q is not configured (have %v)", ErrPlaneUnknown, plane, e.Planes())
	}
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}
	tmp, err := os.CreateTemp(e.cfg.Dir, ".pg-*.partial")
	if err != nil {
		return backup.Artifact{}, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	dumpArgs := []string{"--format=custom", "--compress=9", "--no-owner", "--no-privileges", "--file", tmpPath, planeCfg.SourceDSN}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.PGDump, dumpArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("pg_dump %s: %w", plane, err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}

	digest, size, err := fileDigest(tmpPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	// A custom-format archive starts with the "PGDMP" magic. Checking it here
	// catches a truncated or empty file before it becomes a restorable artifact.
	if err := verifyDumpMagic(tmpPath); err != nil {
		return backup.Artifact{}, err
	}

	status, err := e.pitrStatus(ctx, planeCfg.SourceDSN)
	if err != nil {
		return backup.Artifact{}, err
	}

	now := e.cfg.Now().UTC()
	backupID, err := newBackupID(string(plane), now)
	if err != nil {
		return backup.Artifact{}, err
	}
	retainUntil := now.Add(retentionOf(req))

	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindPostgres,
		Plane:         plane,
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
		Kind:          string(backup.KindPostgres),
		Plane:         string(plane),
		Digest:        digest,
		SizeBytes:     size,
		Database:      planeCfg.Database,
		SourceHost:    sourceHost(planeCfg.SourceDSN),
		PITR:          status,
		KeyRef:        e.cfg.KeyRef,
		CreatedAt:     now,
		RetainUntil:   retainUntil,
	}
	if err := e.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(tmpPath, e.dumpPath(backupID)); err != nil {
		_ = os.Remove(e.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks an artifact against the bytes on disk and the sidecar.
func (e *Executor) Verify(_ context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindPostgres {
		return fmt.Errorf("%w: kind %q is not postgres", ErrDumpUnverified, art.Kind)
	}
	if err := art.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrDumpUnverified, err)
	}
	record, err := e.readManifest(art.BackupID)
	if err != nil {
		return err
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes || record.BackupID != art.BackupID {
		return fmt.Errorf("%w: artifact and manifest disagree", ErrDumpUnverified)
	}
	if record.Plane != string(art.Plane) {
		return fmt.Errorf("%w: artifact plane %q, manifest plane %q", ErrDumpUnverified, art.Plane, record.Plane)
	}
	path := e.dumpPath(art.BackupID)
	digest, size, err := fileDigest(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDumpUnverified, err)
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: file on disk is %s/%d, artifact claims %s/%d",
			ErrDumpUnverified, digest, size, art.Digest, art.SizeBytes)
	}
	if err := verifyDumpMagic(path); err != nil {
		return err
	}
	return nil
}

// PITRAvailable reports whether the plane's instance could support a
// point-in-time recovery right now.
func (e *Executor) PITRAvailable(ctx context.Context, plane backup.Plane) (PITRStatus, error) {
	planeCfg, ok := e.cfg.Planes[plane]
	if !ok {
		return PITRStatus{}, fmt.Errorf("%w: %q is not configured", ErrPlaneUnknown, plane)
	}
	return e.pitrStatus(ctx, planeCfg.SourceDSN)
}

// RestorePITR refuses a replay this engine cannot perform. It exists so a
// caller asking for PITR gets a reason instead of a logical restore that looks
// like one.
func (e *Executor) RestorePITR(_ context.Context, _ backup.Artifact, _ time.Time) error {
	return ErrPITRUnavailable
}

// Restore restores a plane dump into its configured scratch database and reports
// observations. The verdict is computed by backup.EvaluateRestore.
//
// Because the semantic checks (tenant identity, secrets, audit continuity, RPO)
// are HARD-003 3.8 work, this method can only ever return a failed verdict. A
// restore that cannot be fully verified keeps the task failed and leaves the
// previous dump in place.
func (e *Executor) Restore(ctx context.Context, art backup.Artifact, req backup.RestoreRequest) (backup.RestoreResult, error) {
	if !req.Isolated {
		return backup.RestoreResult{}, ErrNotIsolated
	}
	planeCfg, ok := e.cfg.Planes[art.Plane]
	if !ok {
		return backup.RestoreResult{}, fmt.Errorf("%w: %q is not configured", ErrPlaneUnknown, art.Plane)
	}
	if strings.TrimSpace(planeCfg.ScratchDSN) == "" {
		return backup.RestoreResult{}, fmt.Errorf("postgres restore: plane %q has no isolated scratch DSN", art.Plane)
	}

	started := e.cfg.Now()
	checks := make([]backup.CheckResult, 0, len(backup.AllCheckKeys))

	if err := e.Verify(ctx, art); err != nil {
		checks = append(checks, backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomeFailed,
			Detail:  err.Error(),
		})
		return backup.RestoreResult{Checks: checks, Verdict: backup.EvaluateRestore(checks, e.cfg.Budget)}, nil
	}

	restoreArgs := []string{"--no-owner", "--no-privileges", "--dbname", planeCfg.ScratchDSN, e.dumpPath(art.BackupID)}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.PGRestore, restoreArgs...); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("pg_restore %s: %w", art.Plane, err)
	}

	elapsed := int(e.cfg.Now().Sub(started).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	checks = append(checks,
		backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomePassed,
			Detail:  fmt.Sprintf("digest %s re-verified and the dump replayed into %s", art.Digest, req.Target),
		},
		backup.CheckResult{
			Key:     backup.CheckTenantIdentity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: row-count and tenant identity checks land in HARD-003 3.8",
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
			Detail:  "not measured: a logical dump's RPO is the dump interval, HARD-003 3.8",
		},
	)

	return backup.RestoreResult{
		Checks:     checks,
		RestoredAt: e.cfg.Now().UTC(),
		Verdict:    backup.EvaluateRestore(checks, e.cfg.Budget),
	}, nil
}

// pitrStatus reads the instance's archiving configuration. Any missing setting
// is an error: a probe that cannot answer must not report "ready".
func (e *Executor) pitrStatus(ctx context.Context, dsn string) (PITRStatus, error) {
	const query = `SELECT current_setting('wal_level'), current_setting('archive_mode'), ` +
		`coalesce(nullif(current_setting('archive_command', true), ''), ''), ` +
		`pg_is_in_recovery()::text, pg_current_wal_lsn()::text`
	out, err := e.cfg.Runner.Run(ctx, e.cfg.PSQL, "-X", "-t", "-A", "-F", "|", "-d", dsn, "-c", query)
	if err != nil {
		return PITRStatus{}, fmt.Errorf("psql pitr probe: %w", err)
	}
	return parsePITRStatus(strings.TrimSpace(string(out)))
}

func parsePITRStatus(line string) (PITRStatus, error) {
	fields := strings.Split(line, "|")
	if len(fields) != 5 {
		return PITRStatus{}, fmt.Errorf("pitr probe returned %d fields, want 5: %q", len(fields), line)
	}
	// A bare boolean arrives as t/f, a ::text cast as true/false. Both are
	// accepted; an unparseable answer is an error, never a silent "primary".
	inRecovery, err := parseBool(fields[3])
	if err != nil {
		return PITRStatus{}, fmt.Errorf("pitr probe: %w", err)
	}
	status := PITRStatus{
		WALLevel:       strings.TrimSpace(fields[0]),
		ArchiveMode:    strings.TrimSpace(fields[1]),
		ArchiveCommand: strings.TrimSpace(fields[2]),
		InRecovery:     inRecovery,
		CurrentLSN:     strings.TrimSpace(fields[4]),
	}
	switch status.WALLevel {
	case "replica", "logical":
	default:
		return status, nil
	}
	// archive_mode is "on"/"always"/"off". "always" only matters for standby
	// archiving, but it does archive, so both count.
	if status.ArchiveMode != "on" && status.ArchiveMode != "always" {
		return status, nil
	}
	if status.ArchiveCommand == "" || status.InRecovery {
		return status, nil
	}
	status.Ready = true
	return status, nil
}

func (e *Executor) dumpPath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+DumpSuffix)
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
		return manifest{}, fmt.Errorf("%w: manifest for %q unreadable: %v", ErrDumpUnverified, backupID, err)
	}
	var record manifest
	if err := json.Unmarshal(payload, &record); err != nil {
		return manifest{}, fmt.Errorf("%w: manifest for %q is not JSON: %v", ErrDumpUnverified, backupID, err)
	}
	if record.SchemaVersion != ManifestSchema {
		return manifest{}, fmt.Errorf("%w: manifest schema %q is not %q", ErrDumpUnverified, record.SchemaVersion, ManifestSchema)
	}
	return record, nil
}

// verifyDumpMagic checks the pg_dump custom-format header. A zero-length or
// HTML error page saved as a ".dump" is the classic false artifact.
func verifyDumpMagic(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDumpUnverified, err)
	}
	defer file.Close()
	header := make([]byte, 5)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf("%w: dump is shorter than a header: %v", ErrDumpUnverified, err)
	}
	if string(header) != "PGDMP" {
		return fmt.Errorf("%w: dump does not start with the pg_dump magic %q", ErrDumpUnverified, "PGDMP")
	}
	return nil
}

func sourceHost(dsn string) string {
	if match := hostRE.FindStringSubmatch(dsn); len(match) == 2 {
		return match[1]
	}
	// keyword/value DSN: host=...
	for _, field := range strings.Fields(dsn) {
		if strings.HasPrefix(field, "host=") {
			return strings.TrimPrefix(field, "host=")
		}
	}
	return ""
}

func retentionOf(req backup.Request) time.Duration {
	if req.RetainFor > 0 {
		return req.RetainFor
	}
	return 24 * time.Hour
}

func newBackupID(plane string, now time.Time) (string, error) {
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return fmt.Sprintf("pg-%s-%s-%s", plane, now.Format("20060102T150405Z"), hex.EncodeToString(suffix)), nil
}

func isPlane(plane backup.Plane) bool {
	for _, candidate := range backup.AllPlanes {
		if candidate == plane {
			return true
		}
	}
	return false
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
