package iam

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Durable audit spool for HARD-004 / task 4.4 mTLS decisions.
//
// The 4.4 rollout slice may only observe identities; an observation that is
// lost is not an audit. This file adds an append-only JSONL sink that writes
// one structured record per decision, fsyncs every record and propagates write
// failures back to the TLS handshake so a broken audit path fails closed
// instead of silently continuing. When the current file would exceed the size
// limit it is rotated by an fsync-ordered close/rename/open with a bounded
// number of retained rotated files; any rotation or pruning failure also fails
// closed. It does NOT ship records to a log pipeline or a database table, and
// is NOT enabled in any cluster; central collection and cluster rollout remain
// open work.

const (
	// MTLSAuditSchemaVersion is the schema id of one durable audit record.
	MTLSAuditSchemaVersion = "hnb.mtls-audit/v1"

	// MTLSEnvAuditFile is the optional audit destination. In enforce mode it
	// is required: enforcement without a durable decision record is refused.
	MTLSEnvAuditFile = "HNB_MTLS_AUDIT_FILE"

	// MTLSEnvAuditMaxBytes optionally overrides the per-file size limit before
	// the spool rotates. Unset uses MTLSAuditDefaultMaxBytes; any set value
	// must be a positive integer (fail-closed).
	MTLSEnvAuditMaxBytes = "HNB_MTLS_AUDIT_MAX_BYTES"

	// MTLSEnvAuditRetention optionally overrides how many rotated files are
	// retained. Unset uses MTLSAuditDefaultRetention; any set value must be a
	// positive integer (fail-closed).
	MTLSEnvAuditRetention = "HNB_MTLS_AUDIT_RETENTION"

	// MTLSAuditDefaultMaxBytes is the default rotation threshold (64 MiB).
	MTLSAuditDefaultMaxBytes int64 = 64 << 20

	// MTLSAuditDefaultRetention is the default number of rotated files kept.
	MTLSAuditDefaultRetention = 8

	mtlsAuditSideServer = "server"
	mtlsAuditSideClient = "client"
)

// mtlsAuditRotatedSuffix matches the suffix appended to a rotated spool file:
// <YYYYMMDD>T<HHMMSS>.<nanoseconds>Z with an optional collision counter.
var mtlsAuditRotatedSuffix = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}Z(\.[0-9]+)?$`)

// MTLSAuditRotation bounds the spool. Both fields must be positive; invalid
// rotation configuration is rejected when the sink is opened (fail-closed).
type MTLSAuditRotation struct {
	MaxBytes  int64
	Retention int
}

// DefaultMTLSAuditRotation returns the bounded spool defaults used when the
// env overrides are unset.
func DefaultMTLSAuditRotation() MTLSAuditRotation {
	return MTLSAuditRotation{MaxBytes: MTLSAuditDefaultMaxBytes, Retention: MTLSAuditDefaultRetention}
}

func (r MTLSAuditRotation) validate() error {
	if r.MaxBytes <= 0 {
		return fmt.Errorf("%w: max bytes must be positive", ErrMTLSAudit)
	}
	if r.Retention <= 0 {
		return fmt.Errorf("%w: retention must be positive", ErrMTLSAudit)
	}
	return nil
}

// ErrMTLSAudit marks an invalid audit event or a failed audit sink operation.
var ErrMTLSAudit = errors.New("mtls audit: invalid event or sink")

// MTLSAuditRecord is one line of the durable audit spool. It is a transport
// decision record, not a tenant-scoped security_audit_events row: a TLS
// handshake has no authenticated tenant or subject to bind the row to.
type MTLSAuditRecord struct {
	SchemaVersion string    `json:"schemaVersion"`
	Side          string    `json:"side"`
	Outcome       string    `json:"outcome"`
	ReasonCode    string    `json:"reasonCode"`
	PeerIdentity  string    `json:"peerIdentity"`
	ObservedAt    time.Time `json:"observedAt"`
}

func newMTLSAuditRecord(event MTLSAuditEvent) (MTLSAuditRecord, error) {
	if event.ObservedAt.IsZero() {
		return MTLSAuditRecord{}, fmt.Errorf("%w: observedAt is required", ErrMTLSAudit)
	}
	if event.Side != mtlsAuditSideServer && event.Side != mtlsAuditSideClient {
		return MTLSAuditRecord{}, fmt.Errorf("%w: side must be server or client", ErrMTLSAudit)
	}
	switch event.Outcome {
	case PeerOutcomeAllow, PeerOutcomeObserved, PeerOutcomeDeny:
	default:
		return MTLSAuditRecord{}, fmt.Errorf("%w: unknown outcome %q", ErrMTLSAudit, event.Outcome)
	}
	if !isMTLSAuditReasonCode(event.ReasonCode) {
		return MTLSAuditRecord{}, fmt.Errorf("%w: unknown reason code %q", ErrMTLSAudit, event.ReasonCode)
	}
	return MTLSAuditRecord{
		SchemaVersion: MTLSAuditSchemaVersion,
		Side:          event.Side,
		Outcome:       event.Outcome,
		ReasonCode:    event.ReasonCode,
		PeerIdentity:  event.PeerIdentity,
		ObservedAt:    event.ObservedAt.UTC(),
	}, nil
}

func isMTLSAuditReasonCode(code string) bool {
	switch code {
	case PeerReasonAllowed, PeerReasonMissing, PeerReasonMalformed,
		PeerReasonTrustDomain, PeerReasonPeerCertUntrusted, PeerReasonNotAllowed,
		PeerReasonConfigInvalid, PeerReasonUnknownState, PeerReasonPlaintextFallback:
		return true
	default:
		return false
	}
}

// MTLSAuditFileSink appends validated JSONL records to one file and syncs each
// record before returning. It rotates the file before a write that would exceed
// the configured size limit and prunes rotated files beyond the retention
// count. It is safe for concurrent writers.
type MTLSAuditFileSink struct {
	mu       sync.Mutex
	path     string
	rotation MTLSAuditRotation
	file     *os.File
	size     int64
	closed   bool
	failed   error
}

// OpenMTLSAuditFileSink opens (or creates) the audit spool with append-only
// writes and mode 0600, using the default rotation bounds. Relative paths,
// symlinks, directories and non-regular files are rejected fail-closed; a
// symlink swapped in between stat and open is detected by comparing the opened
// file identity with the pre-open stat.
func OpenMTLSAuditFileSink(path string) (*MTLSAuditFileSink, error) {
	return OpenMTLSAuditFileSinkWithRotation(path, DefaultMTLSAuditRotation())
}

// OpenMTLSAuditFileSinkWithRotation is OpenMTLSAuditFileSink with explicit
// size/retention bounds. Invalid bounds are rejected before any file is
// created.
func OpenMTLSAuditFileSinkWithRotation(path string, rotation MTLSAuditRotation) (*MTLSAuditFileSink, error) {
	if err := rotation.validate(); err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("%w: audit path is required", ErrMTLSAudit)
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("%w: audit path must be absolute", ErrMTLSAudit)
	}
	if strings.ContainsRune(path, 0) {
		return nil, fmt.Errorf("%w: audit path contains NUL", ErrMTLSAudit)
	}
	before, statErr := os.Lstat(path)
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: inspect audit file: %v", ErrMTLSAudit, statErr)
	}
	if existed {
		if before.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: audit path must not be a symlink", ErrMTLSAudit)
		}
		if !before.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: audit path must be a regular file", ErrMTLSAudit)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w: open audit file: %v", ErrMTLSAudit, err)
	}
	after, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: stat audit file: %v", ErrMTLSAudit, err)
	}
	if !after.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: audit path must be a regular file", ErrMTLSAudit)
	}
	if existed && !os.SameFile(before, after) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: audit path changed while opening", ErrMTLSAudit)
	}
	return &MTLSAuditFileSink{path: path, rotation: rotation, file: f, size: after.Size()}, nil
}

// Write validates and appends one audit record, rotating first when the record
// would push the current file over the configured size limit, then fsyncs the
// file. A closed sink, an invalid event, a write/sync failure or a rotation or
// pruning failure returns an error and permanently fails the sink closed; the
// caller (the TLS transport) fails the handshake closed.
func (s *MTLSAuditFileSink) Write(event MTLSAuditEvent) error {
	if s == nil {
		return fmt.Errorf("%w: sink is nil", ErrMTLSAudit)
	}
	record, err := newMTLSAuditRecord(event)
	if err != nil {
		return err
	}
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("%w: encode: %v", ErrMTLSAudit, err)
	}
	line = append(line, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.file == nil {
		return fmt.Errorf("%w: sink is closed", ErrMTLSAudit)
	}
	if s.failed != nil {
		return fmt.Errorf("%w: sink failed closed: %v", ErrMTLSAudit, s.failed)
	}
	if s.size > 0 && s.size+int64(len(line)) > s.rotation.MaxBytes {
		if err := s.rotateLocked(); err != nil {
			s.failed = err
			return err
		}
	}
	if _, err := s.file.Write(line); err != nil {
		s.failed = fmt.Errorf("%w: write: %v", ErrMTLSAudit, err)
		return s.failed
	}
	if err := s.file.Sync(); err != nil {
		s.failed = fmt.Errorf("%w: sync: %v", ErrMTLSAudit, err)
		return s.failed
	}
	s.size += int64(len(line))
	return nil
}

// rotateLocked closes and renames the current spool file to a unique rotated
// name, syncs the directory, opens a fresh 0600 file with O_EXCL, syncs the
// directory again and prunes rotated files beyond the retention count. Caller
// holds s.mu. Any error leaves the sink failed closed.
func (s *MTLSAuditFileSink) rotateLocked() error {
	if err := s.file.Sync(); err != nil {
		return fmt.Errorf("%w: sync before rotate: %v", ErrMTLSAudit, err)
	}
	if err := s.file.Close(); err != nil {
		return fmt.Errorf("%w: close before rotate: %v", ErrMTLSAudit, err)
	}
	s.file = nil
	target, err := s.nextRotatedPathLocked()
	if err != nil {
		return err
	}
	if err := os.Rename(s.path, target); err != nil {
		return fmt.Errorf("%w: rotate rename: %v", ErrMTLSAudit, err)
	}
	if err := syncMTLSAuditDir(filepath.Dir(s.path)); err != nil {
		return fmt.Errorf("%w: sync audit dir after rename: %v", ErrMTLSAudit, err)
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w: open rotated successor: %v", ErrMTLSAudit, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("%w: stat rotated successor: %v", ErrMTLSAudit, err)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return fmt.Errorf("%w: rotated successor must be a regular file", ErrMTLSAudit)
	}
	if err := syncMTLSAuditDir(filepath.Dir(s.path)); err != nil {
		_ = f.Close()
		return fmt.Errorf("%w: sync audit dir after create: %v", ErrMTLSAudit, err)
	}
	s.file = f
	s.size = 0
	if err := s.pruneLocked(); err != nil {
		return err
	}
	return nil
}

// nextRotatedPathLocked returns a fresh rotated path in the spool directory.
// Timestamp plus nanosecond makes names sortable; a collision counter keeps a
// frozen/coarse clock from overwriting an existing rotated file.
func (s *MTLSAuditFileSink) nextRotatedPathLocked() (string, error) {
	now := time.Now().UTC()
	stamp := now.Format("20060102T150405.000000000Z")
	for counter := 0; counter < 1000; counter++ {
		candidate := s.path + "." + stamp
		if counter > 0 {
			candidate = fmt.Sprintf("%s.%d", candidate, counter)
		}
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("%w: inspect rotated path: %v", ErrMTLSAudit, err)
		}
	}
	return "", fmt.Errorf("%w: could not allocate a unique rotated path", ErrMTLSAudit)
}

// pruneLocked keeps at most rotation.Retention rotated files matching this
// spool's own naming pattern and removes older ones. Unrelated files are never
// touched; a matching symlink or non-regular file fails closed.
func (s *MTLSAuditFileSink) pruneLocked() error {
	dir := filepath.Dir(s.path)
	base := filepath.Base(s.path) + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("%w: list audit dir: %v", ErrMTLSAudit, err)
	}
	var rotated []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, base) {
			continue
		}
		if !mtlsAuditRotatedSuffix.MatchString(strings.TrimPrefix(name, base)) {
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("%w: inspect rotated file: %v", ErrMTLSAudit, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: rotated audit path %q must be a regular file", ErrMTLSAudit, name)
		}
		rotated = append(rotated, name)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(rotated)))
	if len(rotated) <= s.rotation.Retention {
		return nil
	}
	removed := false
	for _, name := range rotated[s.rotation.Retention:] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%w: prune rotated file: %v", ErrMTLSAudit, err)
		}
		removed = true
	}
	if removed {
		if err := syncMTLSAuditDir(dir); err != nil {
			return fmt.Errorf("%w: sync audit dir after prune: %v", ErrMTLSAudit, err)
		}
	}
	return nil
}

// syncMTLSAuditDir fsyncs a directory so a rename/create/remove is durable.
// Windows does not support fsync on directory handles, so it is skipped there.
func syncMTLSAuditDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Close closes the spool. It is idempotent.
func (s *MTLSAuditFileSink) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	return err
}

// OpenMTLSAuditFromEnv selects the audit callback from the environment.
//
//   - HNB_MTLS_AUDIT_FILE unset, mode audit-only (or mTLS unset): log-only
//     callback through MTLSLogAudit; returns a no-op closer.
//   - HNB_MTLS_AUDIT_FILE set: opens the durable file spool; every event is
//     written and fsynced, and a write or rotation failure is returned to the
//     transport. The file is also mirrored to the log when a logger is
//     supplied. HNB_MTLS_AUDIT_MAX_BYTES and HNB_MTLS_AUDIT_RETENTION override
//     the default rotation bounds and must be positive integers when set.
//   - mode enforce without HNB_MTLS_AUDIT_FILE: error. Enforcement may not run
//     without a durable audit destination.
//   - HNB_MTLS_AUDIT_FILE set with no other HNB_MTLS_* identity variable:
//     error, because a half-configured audit path must not be silently ignored.
//   - Rotation override set without HNB_MTLS_AUDIT_FILE: error, same reason.
func OpenMTLSAuditFromEnv(getenv func(string) string, logf func(string, ...any)) (func(MTLSAuditEvent) error, func() error, error) {
	if getenv == nil {
		return nil, nil, fmt.Errorf("%w: getenv is nil", ErrMTLSAudit)
	}
	noopClose := func() error { return nil }
	auditFile := strings.TrimSpace(getenv(MTLSEnvAuditFile))
	rotationRawPresent := strings.TrimSpace(getenv(MTLSEnvAuditMaxBytes)) != "" ||
		strings.TrimSpace(getenv(MTLSEnvAuditRetention)) != ""
	if auditFile == "" {
		if rotationRawPresent {
			return nil, nil, fmt.Errorf("%w: %s/%s require %s", ErrMTLSAudit, MTLSEnvAuditMaxBytes, MTLSEnvAuditRetention, MTLSEnvAuditFile)
		}
		if strings.TrimSpace(getenv(MTLSEnvMode)) == string(MTLSModeEnforce) {
			return nil, nil, fmt.Errorf("%w: %s is required in enforce mode", ErrMTLSAudit, MTLSEnvAuditFile)
		}
		return MTLSLogAudit(logf), noopClose, nil
	}
	if !anyMTLSEnvSet(getenv) {
		return nil, nil, fmt.Errorf("%w: %s is set but no HNB_MTLS_* identity configuration is present", ErrMTLSAudit, MTLSEnvAuditFile)
	}
	rotation, err := mtlsAuditRotationFromEnv(getenv)
	if err != nil {
		return nil, nil, err
	}
	sink, err := OpenMTLSAuditFileSinkWithRotation(auditFile, rotation)
	if err != nil {
		return nil, nil, err
	}
	logHook := MTLSLogAudit(logf)
	hook := func(event MTLSAuditEvent) error {
		writeErr := sink.Write(event)
		if logHook != nil {
			_ = logHook(event)
		}
		if writeErr != nil && logf != nil {
			logf("mtls_audit_sink_error: %v", writeErr)
		}
		return writeErr
	}
	return hook, sink.Close, nil
}

func mtlsAuditRotationFromEnv(getenv func(string) string) (MTLSAuditRotation, error) {
	rotation := DefaultMTLSAuditRotation()
	if raw := strings.TrimSpace(getenv(MTLSEnvAuditMaxBytes)); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return MTLSAuditRotation{}, fmt.Errorf("%w: %s must be a positive integer", ErrMTLSAudit, MTLSEnvAuditMaxBytes)
		}
		rotation.MaxBytes = value
	}
	if raw := strings.TrimSpace(getenv(MTLSEnvAuditRetention)); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			return MTLSAuditRotation{}, fmt.Errorf("%w: %s must be a positive integer", ErrMTLSAudit, MTLSEnvAuditRetention)
		}
		rotation.Retention = value
	}
	return rotation, nil
}

func anyMTLSEnvSet(getenv func(string) string) bool {
	for _, key := range mtlsSharedEnvKeys {
		if strings.TrimSpace(getenv(key)) != "" {
			return true
		}
	}
	for _, key := range []string{MTLSEnvAllowedPeers, MTLSEnvClientPeers} {
		if strings.TrimSpace(getenv(key)) != "" {
			return true
		}
	}
	return false
}
