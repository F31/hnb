package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

// Physical base backup + WAL replay (HARD-003 3.4b).
//
// A logical pg_dump cannot be replayed: it has no WAL and no timeline. Point in
// time recovery therefore needs a *different* artifact -- a physical base backup
// taken with pg_basebackup plus the WAL archive produced by archive_mode=on. It
// also needs a different kind, because "postgres" artifacts are per plane and a
// base backup is cluster-wide. Mixing the two would let a logical dump claim a
// PITR capability it does not have.
const (
	// PhysicalManifestSchema identifies the physical sidecar.
	PhysicalManifestSchema = "postgres-physical-manifest/v1"

	// BaseBackupSuffix is the directory holding one plain-format base backup.
	BaseBackupSuffix = ".basebackup"
	// PhysicalManifestSuffix is the sidecar next to it.
	PhysicalManifestSuffix = ".physical.json"

	backupLabelFile  = "backup_label"
	restoreSignal    = "recovery.signal"
	autoConfFile     = "postgresql.auto.conf"
	physicalTempGlob = ".pgbase-*.partial"
)

var (
	// ErrPhysicalScope refuses a plane scoped request: a base backup covers the
	// whole cluster, so recording it as one plane's artifact would overstate
	// what the other two planes can restore.
	ErrPhysicalScope = errors.New("physical base backup is cluster-wide; the request must not name a plane")
	// ErrArchiveNotConfigured refuses to take a base backup that could never be
	// replayed, because no WAL would be archived after it.
	ErrArchiveNotConfigured = errors.New("physical backup requires WAL archiving: wal_level replica/logical, archive_mode on/always, a non-empty archive_command and a primary that is not in recovery")
	// ErrBaseBackupIncomplete is returned for a directory that is not a
	// startable data directory.
	ErrBaseBackupIncomplete = errors.New("physical base backup is incomplete")
	// ErrPITRTargetRequired enforces "exactly one recovery target".
	ErrPITRTargetRequired = errors.New("PITR requires exactly one target: an LSN or a timestamp")
	// ErrPITRTargetBeforeBackup is returned for a target the archive cannot
	// reach from this base backup.
	ErrPITRTargetBeforeBackup = errors.New("PITR target precedes the base backup start; the WAL needed to reach it is not in this backup")
	// ErrTargetNotEmpty refuses to write a recovered data directory over
	// existing files.
	ErrTargetNotEmpty = errors.New("PITR target directory must be empty")
	// ErrStillInRecovery means the target had not finished replaying when it was
	// verified, so "recovered" would be a premature claim.
	ErrStillInRecovery = errors.New("PITR verification: target is still in recovery")
	// ErrPITRProbeFailed aggregates a failed recovery observation.
	ErrPITRProbeFailed = errors.New("PITR verification probe failed")

	credentialRE = regexp.MustCompile(`(?i)(password|secret|token)=`)
)

// PhysicalConfig wires the physical executor.
type PhysicalConfig struct {
	// SourceDSN is the primary the base backup is taken from.
	SourceDSN string
	// Dir holds base backup directories and their sidecars.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key.
	KeyRef string
	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget
	// ArchiveRestoreCommand is what the recovered instance runs to fetch an
	// archived segment. It must reference both %f and %p, otherwise the replay
	// would silently fetch nothing.
	ArchiveRestoreCommand string
	// WALArchiveRef is the governed location of the WAL archive, as a
	// scheme://reference (s3://, nfs://, ...). Credentials never belong here.
	WALArchiveRef string

	PGBaseBackup string
	PSQL         string

	Runner Runner
	Now    func() time.Time
}

// PhysicalManifest is the sidecar that Artifact has no room for: the recovery
// anchor (start LSN + timeline) and where the WAL archive lives.
type PhysicalManifest struct {
	SchemaVersion  string     `json:"schemaVersion"`
	BackupID       string     `json:"backupId"`
	Kind           string     `json:"kind"`
	Digest         string     `json:"digest"`
	SizeBytes      int64      `json:"sizeBytes"`
	SourceHost     string     `json:"sourceHost"`
	StartLSN       string     `json:"startLsn"`
	StopLSN        string     `json:"stopLsn"`
	Timeline       uint32     `json:"timeline"`
	WALArchiveRef  string     `json:"walArchiveRef"`
	RestoreCommand string     `json:"restoreCommand"`
	KeyRef         string     `json:"keyRef"`
	CreatedAt      time.Time  `json:"createdAt"`
	RetainUntil    time.Time  `json:"retainUntil"`
	PITR           PITRStatus `json:"pitr"`
}

// parseBool accepts the two shapes a psql boolean arrives in: t/f from a bare
// boolean column and true/false from a ::text cast. Anything else is an error
// rather than a silent "not in recovery".
func parseBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "t", "true":
		return true, nil
	case "f", "false":
		return false, nil
	default:
		return false, fmt.Errorf("expected a boolean from psql, got %q", value)
	}
}

// validateWALArchiveRef keeps credentials out of the table and out of the
// manifest: an archive URL with inline userinfo or a secret query parameter is
// rejected the same way raw key material is.
func validateWALArchiveRef(ref string) error {
	if !keyRefRE.MatchString(ref) {
		return fmt.Errorf("physical backup: walArchiveRef %q is not a scheme://reference (a local path cannot survive a node loss)", ref)
	}
	if strings.Contains(ref, "@") {
		return fmt.Errorf("physical backup: walArchiveRef %q carries inline userinfo; use a credential reference instead", ref)
	}
	if credentialRE.MatchString(ref) {
		return fmt.Errorf("physical backup: walArchiveRef %q carries an inline credential parameter", ref)
	}
	return nil
}

// PhysicalRestoreTarget is where a PITR lands.
type PhysicalRestoreTarget struct {
	Dir      string
	Isolated bool
	AtLSN    string
	AtTime   time.Time
}

// PITRPlan is what the operator (or a drill) needs to start the recovered
// instance. The executor writes the data directory and the recovery settings;
// it does not start a server, so it never claims a recovery it did not observe.
type PITRPlan struct {
	DataDir        string
	RestoreCommand string
	TargetLSN      string
	TargetTime     time.Time
	TargetAction   string
	Signal         string
}

// PITRProbe is one post-recovery observation: Name is for the report, SQL must
// return a single integer, Expect is the value that proves the replay stopped
// where it should have. A probe with Expect 0 asserts "this must be absent".
type PITRProbe struct {
	Name   string
	SQL    string
	Expect int64
}

// Physical implements backup.Executor for cluster-wide base backups.
type Physical struct {
	cfg PhysicalConfig
}

// NewPhysical validates the wiring.
func NewPhysical(cfg PhysicalConfig) (*Physical, error) {
	if strings.TrimSpace(cfg.SourceDSN) == "" {
		return nil, errors.New("physical backup: a source DSN is required")
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("physical backup: a base backup directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("physical backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
	}
	if cfg.Budget.RTOSeconds <= 0 || cfg.Budget.RPOSeconds <= 0 {
		return nil, ErrNoRestoreBudget
	}
	if !strings.Contains(cfg.ArchiveRestoreCommand, "%f") || !strings.Contains(cfg.ArchiveRestoreCommand, "%p") {
		return nil, errors.New("physical backup: archiveRestoreCommand must reference both %f (archived file) and %p (destination)")
	}
	if err := validateWALArchiveRef(cfg.WALArchiveRef); err != nil {
		return nil, err
	}
	if cfg.PGBaseBackup == "" {
		cfg.PGBaseBackup = "pg_basebackup"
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
	return &Physical{cfg: cfg}, nil
}

// Kind reports the engine this executor owns.
func (p *Physical) Kind() backup.Kind { return backup.KindPostgresPhysical }

// Backup takes one cluster-wide base backup and records its recovery anchor.
func (p *Physical) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	if strings.TrimSpace(req.Scope) != "" {
		return backup.Artifact{}, fmt.Errorf("%w: got %q", ErrPhysicalScope, req.Scope)
	}
	status, err := queryPITRStatus(ctx, p.cfg.Runner, p.cfg.PSQL, p.cfg.SourceDSN)
	if err != nil {
		return backup.Artifact{}, err
	}
	if !status.Ready {
		return backup.Artifact{}, fmt.Errorf("%w (wal_level=%q archive_mode=%q archive_command=%q in_recovery=%t)",
			ErrArchiveNotConfigured, status.WALLevel, status.ArchiveMode, status.ArchiveCommand, status.InRecovery)
	}

	if err := os.MkdirAll(p.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}
	now := p.cfg.Now().UTC()
	backupID, err := newBackupID("physical", now)
	if err != nil {
		return backup.Artifact{}, err
	}
	tmpDir, err := os.MkdirTemp(p.cfg.Dir, physicalTempGlob)
	if err != nil {
		return backup.Artifact{}, err
	}
	defer os.RemoveAll(tmpDir)

	args := []string{
		"--pgdata", tmpDir,
		"--format", "plain",
		"--wal-method", "stream",
		"--checkpoint", "fast",
		"--no-password",
		"--label", backupID,
		// pg_basebackup takes its connection string as --dbname; a bare
		// positional is rejected as an extra argument.
		"--dbname", p.cfg.SourceDSN,
	}
	if _, err := p.cfg.Runner.Run(ctx, p.cfg.PGBaseBackup, args...); err != nil {
		return backup.Artifact{}, fmt.Errorf("pg_basebackup: %w", err)
	}

	startLSN, timeline, err := readBackupLabel(tmpDir)
	if err != nil {
		return backup.Artifact{}, err
	}
	if err := requireDataDir(tmpDir); err != nil {
		return backup.Artifact{}, err
	}
	stopLSN, err := queryScalar(ctx, p.cfg.Runner, p.cfg.PSQL, p.cfg.SourceDSN, "SELECT pg_current_wal_lsn()::text")
	if err != nil {
		return backup.Artifact{}, err
	}
	if cmp, err := compareLSN(startLSN, stopLSN); err != nil {
		return backup.Artifact{}, err
	} else if cmp > 0 {
		return backup.Artifact{}, fmt.Errorf("%w: start LSN %s is after the observed stop LSN %s", ErrBaseBackupIncomplete, startLSN, stopLSN)
	}

	digest, size, err := dirDigest(tmpDir)
	if err != nil {
		return backup.Artifact{}, err
	}

	retainUntil := now.Add(retentionOf(req))
	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindPostgresPhysical,
		Digest:        digest,
		SizeBytes:     size,
		KeyRef:        p.cfg.KeyRef,
		RetainUntil:   retainUntil,
	}
	if err := art.Validate(); err != nil {
		return backup.Artifact{}, err
	}

	record := PhysicalManifest{
		SchemaVersion:  PhysicalManifestSchema,
		BackupID:       backupID,
		Kind:           string(backup.KindPostgresPhysical),
		Digest:         digest,
		SizeBytes:      size,
		SourceHost:     sourceHost(p.cfg.SourceDSN),
		StartLSN:       startLSN,
		StopLSN:        stopLSN,
		Timeline:       timeline,
		WALArchiveRef:  p.cfg.WALArchiveRef,
		RestoreCommand: p.cfg.ArchiveRestoreCommand,
		KeyRef:         p.cfg.KeyRef,
		CreatedAt:      now,
		RetainUntil:    retainUntil,
		PITR:           status,
	}
	if err := p.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(tmpDir, p.baseDir(backupID)); err != nil {
		_ = os.Remove(p.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks an artifact against the bytes on disk and the sidecar.
func (p *Physical) Verify(_ context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindPostgresPhysical {
		return fmt.Errorf("%w: kind %q is not a physical base backup", ErrBaseBackupIncomplete, art.Kind)
	}
	if err := art.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrBaseBackupIncomplete, err)
	}
	record, err := p.readManifest(art.BackupID)
	if err != nil {
		return err
	}
	if record.Digest != art.Digest || record.SizeBytes != art.SizeBytes || record.BackupID != art.BackupID {
		return fmt.Errorf("%w: artifact and manifest disagree", ErrBaseBackupIncomplete)
	}
	if record.StartLSN == "" || record.StopLSN == "" || record.Timeline == 0 {
		return fmt.Errorf("%w: manifest has no recovery anchor (start=%q stop=%q timeline=%d)",
			ErrBaseBackupIncomplete, record.StartLSN, record.StopLSN, record.Timeline)
	}
	if cmp, err := compareLSN(record.StartLSN, record.StopLSN); err != nil {
		return err
	} else if cmp > 0 {
		return fmt.Errorf("%w: start LSN %s is after stop LSN %s", ErrBaseBackupIncomplete, record.StartLSN, record.StopLSN)
	}
	dir := p.baseDir(art.BackupID)
	if err := requireDataDir(dir); err != nil {
		return err
	}
	startLSN, timeline, err := readBackupLabel(dir)
	if err != nil {
		return err
	}
	// The label on disk is the recovery anchor a server will actually use, so it
	// must agree with what the manifest claims.
	if startLSN != record.StartLSN || timeline != record.Timeline {
		return fmt.Errorf("%w: backup_label says %s/timeline %d, manifest says %s/timeline %d",
			ErrBaseBackupIncomplete, startLSN, timeline, record.StartLSN, record.Timeline)
	}
	digest, size, err := dirDigest(dir)
	if err != nil {
		return err
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: directory on disk is %s/%d, artifact claims %s/%d",
			ErrBaseBackupIncomplete, digest, size, art.Digest, art.SizeBytes)
	}
	return nil
}

// RestorePITR stages a base backup into an empty data directory and writes the
// recovery settings for the requested target. It never starts a server, so a
// successful return means "ready to replay", not "recovered".
func (p *Physical) RestorePITR(ctx context.Context, art backup.Artifact, target PhysicalRestoreTarget) (PITRPlan, error) {
	if !target.Isolated {
		return PITRPlan{}, ErrNotIsolated
	}
	atLSN := strings.TrimSpace(target.AtLSN)
	switch {
	case atLSN != "" && !target.AtTime.IsZero():
		return PITRPlan{}, fmt.Errorf("%w: both an LSN and a timestamp were given", ErrPITRTargetRequired)
	case atLSN == "" && target.AtTime.IsZero():
		return PITRPlan{}, ErrPITRTargetRequired
	}
	if strings.TrimSpace(target.Dir) == "" {
		return PITRPlan{}, errors.New("physical restore: a target data directory is required")
	}
	if err := p.Verify(ctx, art); err != nil {
		return PITRPlan{}, err
	}
	record, err := p.readManifest(art.BackupID)
	if err != nil {
		return PITRPlan{}, err
	}
	if atLSN != "" {
		cmp, err := compareLSN(atLSN, record.StartLSN)
		if err != nil {
			return PITRPlan{}, err
		}
		if cmp < 0 {
			return PITRPlan{}, fmt.Errorf("%w: target %s < start %s", ErrPITRTargetBeforeBackup, atLSN, record.StartLSN)
		}
	}

	if err := ensureEmptyDir(target.Dir); err != nil {
		return PITRPlan{}, err
	}
	if err := copyTree(p.baseDir(art.BackupID), target.Dir); err != nil {
		return PITRPlan{}, err
	}

	plan := PITRPlan{
		DataDir:        target.Dir,
		RestoreCommand: p.cfg.ArchiveRestoreCommand,
		TargetLSN:      atLSN,
		TargetTime:     target.AtTime,
		TargetAction:   "promote",
		Signal:         restoreSignal,
	}
	if err := writeRecoverySettings(target.Dir, plan); err != nil {
		return PITRPlan{}, err
	}
	return plan, nil
}

// VerifyPITR observes a recovered instance. It refuses to grade a target that
// is still replaying, and it fails when any probe does not match.
func (p *Physical) VerifyPITR(ctx context.Context, dsn string, probes []PITRProbe) error {
	if strings.TrimSpace(dsn) == "" {
		return errors.New("PITR verification: a target DSN is required")
	}
	if len(probes) == 0 {
		return errors.New("PITR verification: at least one probe is required")
	}
	seen := make(map[string]struct{}, len(probes))
	for _, probe := range probes {
		name := strings.TrimSpace(probe.Name)
		if name == "" {
			return errors.New("PITR verification: every probe needs a name")
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("PITR verification: duplicate probe %q", name)
		}
		seen[name] = struct{}{}
		if strings.TrimSpace(probe.SQL) == "" {
			return fmt.Errorf("PITR verification: probe %q has no SQL", name)
		}
	}

	raw, err := queryScalar(ctx, p.cfg.Runner, p.cfg.PSQL, dsn, "SELECT pg_is_in_recovery()")
	if err != nil {
		return err
	}
	inRecovery, err := parseBool(raw)
	if err != nil {
		return fmt.Errorf("PITR verification: %w", err)
	}
	if inRecovery {
		return fmt.Errorf("%w: pg_is_in_recovery()=%q", ErrStillInRecovery, raw)
	}

	var failures []string
	for _, probe := range probes {
		observed, err := queryScalar(ctx, p.cfg.Runner, p.cfg.PSQL, dsn, probe.SQL)
		if err != nil {
			return fmt.Errorf("PITR verification: probe %q: %w", probe.Name, err)
		}
		value, err := strconv.ParseInt(observed, 10, 64)
		if err != nil {
			return fmt.Errorf("PITR verification: probe %q returned %q, want an integer", probe.Name, observed)
		}
		if value != probe.Expect {
			failures = append(failures, fmt.Sprintf("%s: expected %d, observed %d", probe.Name, probe.Expect, value))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%w: %s", ErrPITRProbeFailed, strings.Join(failures, "; "))
	}
	return nil
}

func (p *Physical) baseDir(backupID string) string {
	return filepath.Join(p.cfg.Dir, backupID+BaseBackupSuffix)
}

func (p *Physical) manifestPath(backupID string) string {
	return filepath.Join(p.cfg.Dir, backupID+PhysicalManifestSuffix)
}

func (p *Physical) writeManifest(record PhysicalManifest) error {
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p.manifestPath(record.BackupID), payload, 0o600)
}

func (p *Physical) readManifest(backupID string) (PhysicalManifest, error) {
	payload, err := os.ReadFile(p.manifestPath(backupID))
	if err != nil {
		return PhysicalManifest{}, fmt.Errorf("%w: manifest for %q unreadable: %v", ErrBaseBackupIncomplete, backupID, err)
	}
	var record PhysicalManifest
	if err := json.Unmarshal(payload, &record); err != nil {
		return PhysicalManifest{}, fmt.Errorf("%w: manifest for %q is not JSON: %v", ErrBaseBackupIncomplete, backupID, err)
	}
	if record.SchemaVersion != PhysicalManifestSchema {
		return PhysicalManifest{}, fmt.Errorf("%w: manifest schema %q is not %q", ErrBaseBackupIncomplete, record.SchemaVersion, PhysicalManifestSchema)
	}
	return record, nil
}

// queryPITRStatus is shared by the logical and physical executors so both grade
// "archiving configured" the same way.
func queryPITRStatus(ctx context.Context, runner Runner, psql, dsn string) (PITRStatus, error) {
	const query = `SELECT current_setting('wal_level'), current_setting('archive_mode'), ` +
		`coalesce(nullif(current_setting('archive_command', true), ''), ''), ` +
		`pg_is_in_recovery(), pg_current_wal_lsn()::text`
	out, err := runner.Run(ctx, psql, "-X", "-t", "-A", "-F", "|", "-d", dsn, "-c", query)
	if err != nil {
		return PITRStatus{}, fmt.Errorf("psql pitr probe: %w", err)
	}
	return parsePITRStatus(strings.TrimSpace(string(out)))
}

func queryScalar(ctx context.Context, runner Runner, psql, dsn, query string) (string, error) {
	out, err := runner.Run(ctx, psql, "-X", "-t", "-A", "-F", "|", "-d", dsn, "-c", query)
	if err != nil {
		return "", fmt.Errorf("psql query %q: %w", query, err)
	}
	value := strings.TrimSpace(string(out))
	if value == "" {
		return "", fmt.Errorf("psql query %q returned nothing", query)
	}
	return value, nil
}

// readBackupLabel parses the recovery anchor a server will replay from. The
// label is authoritative: deriving the start point from "when we started" would
// be off by a checkpoint.
func readBackupLabel(dir string) (string, uint32, error) {
	payload, err := os.ReadFile(filepath.Join(dir, backupLabelFile))
	if err != nil {
		return "", 0, fmt.Errorf("%w: backup_label unreadable: %v", ErrBaseBackupIncomplete, err)
	}
	var startLSN string
	var timeline uint32
	for _, line := range strings.Split(string(payload), "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "START WAL LOCATION":
			startLSN = strings.TrimSpace(strings.Fields(strings.TrimSpace(value))[0])
		case "START TIMELINE":
			parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
			if err != nil {
				return "", 0, fmt.Errorf("%w: backup_label START TIMELINE %q is not a number", ErrBaseBackupIncomplete, value)
			}
			timeline = uint32(parsed)
		}
	}
	if startLSN == "" || timeline == 0 {
		return "", 0, fmt.Errorf("%w: backup_label has no %s / %s", ErrBaseBackupIncomplete, "START WAL LOCATION", "START TIMELINE")
	}
	if _, err := parseLSN(startLSN); err != nil {
		return "", 0, err
	}
	return startLSN, timeline, nil
}

// requireDataDir refuses a directory a server could not start from. A partial
// pg_basebackup that died early leaves exactly this shape.
func requireDataDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBaseBackupIncomplete, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrBaseBackupIncomplete, dir)
	}
	for _, name := range []string{"PG_VERSION", filepath.Join("global", "pg_control"), "pg_wal", backupLabelFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%w: missing %s", ErrBaseBackupIncomplete, name)
		}
	}
	return nil
}

// dirDigest hashes the tree deterministically: relative path, size, contents,
// in sorted order. Copying bytes without names would let two different
// databases collide.
func dirDigest(root string) (string, int64, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	sort.Strings(files)

	hash := sha256.New()
	var total int64
	for _, rel := range files {
		file, err := os.Open(filepath.Join(root, rel))
		if err != nil {
			return "", 0, err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return "", 0, err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", filepath.ToSlash(rel), info.Size())
		written, err := io.Copy(hash, file)
		file.Close()
		if err != nil {
			return "", 0, err
		}
		if written != info.Size() {
			return "", 0, fmt.Errorf("physical base backup changed while hashing: %s", rel)
		}
		total += info.Size()
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), total, nil
}

func parseLSN(value string) (uint64, error) {
	hi, lo, found := strings.Cut(strings.TrimSpace(value), "/")
	if !found {
		return 0, fmt.Errorf("LSN %q is not <hi>/<lo>", value)
	}
	high, err := strconv.ParseUint(hi, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("LSN %q has an invalid high word", value)
	}
	low, err := strconv.ParseUint(lo, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("LSN %q has an invalid low word", value)
	}
	return high<<32 | low, nil
}

func compareLSN(left, right string) (int, error) {
	lv, err := parseLSN(left)
	if err != nil {
		return 0, err
	}
	rv, err := parseLSN(right)
	if err != nil {
		return 0, err
	}
	switch {
	case lv < rv:
		return -1, nil
	case lv > rv:
		return 1, nil
	default:
		return 0, nil
	}
}

func ensureEmptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return os.MkdirAll(dir, 0o700)
	case err != nil:
		return err
	case len(entries) > 0:
		return fmt.Errorf("%w: %s", ErrTargetNotEmpty, dir)
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// writeRecoverySettings writes exactly the settings a replay needs. The
// recovery target is written as a setting, not as a server argument, so the
// data directory itself records what it was recovered to.
func writeRecoverySettings(dir string, plan PITRPlan) error {
	var settings strings.Builder
	settings.WriteString("\n# HARD-003 3.4b PITR settings written by hnb backup restore\n")
	fmt.Fprintf(&settings, "restore_command = '%s'\n", strings.ReplaceAll(plan.RestoreCommand, "'", "''"))
	if plan.TargetLSN != "" {
		fmt.Fprintf(&settings, "recovery_target_lsn = '%s'\n", strings.ReplaceAll(plan.TargetLSN, "'", "''"))
	}
	if !plan.TargetTime.IsZero() {
		fmt.Fprintf(&settings, "recovery_target_time = '%s'\n", plan.TargetTime.UTC().Format("2006-01-02 15:04:05.999999+00"))
	}
	fmt.Fprintf(&settings, "recovery_target_action = '%s'\n", plan.TargetAction)

	file, err := os.OpenFile(filepath.Join(dir, autoConfFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(settings.String()); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, restoreSignal), nil, 0o600)
}
