package iam

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
// instead of silently continuing. It does NOT ship records to a log pipeline
// or a database table, does NOT rotate the file, and is NOT enabled in any
// cluster; those remain open rollout work.

const (
	// MTLSAuditSchemaVersion is the schema id of one durable audit record.
	MTLSAuditSchemaVersion = "hnb.mtls-audit/v1"

	// MTLSEnvAuditFile is the optional audit destination. In enforce mode it
	// is required: enforcement without a durable decision record is refused.
	MTLSEnvAuditFile = "HNB_MTLS_AUDIT_FILE"

	mtlsAuditSideServer = "server"
	mtlsAuditSideClient = "client"
)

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
// record before returning. It is safe for concurrent writers.
type MTLSAuditFileSink struct {
	mu     sync.Mutex
	file   *os.File
	closed bool
}

// OpenMTLSAuditFileSink opens (or creates) the audit spool with append-only
// writes and mode 0600. Relative paths, symlinks, directories and non-regular
// files are rejected fail-closed; a symlink swapped in between stat and open is
// detected by comparing the opened file identity with the pre-open stat.
func OpenMTLSAuditFileSink(path string) (*MTLSAuditFileSink, error) {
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
	return &MTLSAuditFileSink{file: f}, nil
}

// Write validates and appends one audit record, then fsyncs the file. A closed
// sink, an invalid event or a write/sync failure returns an error; the caller
// (the TLS transport) fails the handshake closed.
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
	if _, err := s.file.Write(line); err != nil {
		return fmt.Errorf("%w: write: %v", ErrMTLSAudit, err)
	}
	if err := s.file.Sync(); err != nil {
		return fmt.Errorf("%w: sync: %v", ErrMTLSAudit, err)
	}
	return nil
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
//     written and fsynced, and a write failure is returned to the transport.
//     The file is also mirrored to the log when a logger is supplied.
//   - mode enforce without HNB_MTLS_AUDIT_FILE: error. Enforcement may not run
//     without a durable audit destination.
//   - HNB_MTLS_AUDIT_FILE set with no other HNB_MTLS_* identity variable:
//     error, because a half-configured audit path must not be silently ignored.
func OpenMTLSAuditFromEnv(getenv func(string) string, logf func(string, ...any)) (func(MTLSAuditEvent) error, func() error, error) {
	if getenv == nil {
		return nil, nil, fmt.Errorf("%w: getenv is nil", ErrMTLSAudit)
	}
	noopClose := func() error { return nil }
	auditFile := strings.TrimSpace(getenv(MTLSEnvAuditFile))
	if auditFile == "" {
		if strings.TrimSpace(getenv(MTLSEnvMode)) == string(MTLSModeEnforce) {
			return nil, nil, fmt.Errorf("%w: %s is required in enforce mode", ErrMTLSAudit, MTLSEnvAuditFile)
		}
		return MTLSLogAudit(logf), noopClose, nil
	}
	if !anyMTLSEnvSet(getenv) {
		return nil, nil, fmt.Errorf("%w: %s is set but no HNB_MTLS_* identity configuration is present", ErrMTLSAudit, MTLSEnvAuditFile)
	}
	sink, err := OpenMTLSAuditFileSink(auditFile)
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
