// Package nats is the HARD-003 NATS JetStream engine behind backup.Executor.
//
// It drives the `nats` CLI instead of linking a JetStream client, for the same
// reason the etcd engine drives etcdctl: neither hnbctl nor the backup worker
// should grow a queue client just to take a stream snapshot. The stream backup
// is a tar file produced by `nats stream backup <stream> <file>`; this engine
// treats that file as evidence, not as output -- a file that cannot be re-hashed,
// re-opened as a tar and cross-checked against its own recorded stream state is
// not an artifact, it is just bytes.
//
// One artifact is one stream, exactly as one PostgreSQL artifact is one plane.
// "Back up JetStream" is N artifacts, one per stream, and a backup that does
// not say which stream it captures is refused rather than guessed.
//
// Deliberately out of scope: the semantic restore checks (tenant identity,
// secret resolvability, audit continuity, RPO). Those belong to HARD-003 3.8.
// This engine reports them as failed observations so a JetStream restore can
// never grade as successful before 3.8 lands.
package nats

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
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/pkg/core/backup"
)

const (
	// ManifestSchema identifies the sidecar that records what backup.Artifact
	// cannot carry: the stream identity, its message/byte/sequence state at
	// backup time, and the tar entry set. Without them a swapped backup of a
	// different stream would still re-hash cleanly.
	ManifestSchema = "nats-stream-manifest/v1"

	BackupSuffix   = ".tar"
	ManifestSuffix = ".json"
)

var (
	// ErrStreamRequired refuses a backup that does not name the stream to capture.
	ErrStreamRequired = errors.New("nats backup requires an explicit stream name in the request scope")
	// ErrNotIsolated refuses a restore that would land on the live server.
	ErrNotIsolated = errors.New("nats restore requires an isolated target server; refusing to overwrite live streams")
	// ErrSameTarget refuses a restore whose target is the source server.
	ErrSameTarget = errors.New("nats restore target must differ from the source server")
	// ErrSnapshotUnverified is returned when the bytes on disk no longer match
	// the artifact that was recorded for them.
	ErrSnapshotUnverified = errors.New("nats stream backup failed integrity verification")
	// ErrNoRestoreBudget is returned when the caller declared no RTO/RPO.
	ErrNoRestoreBudget = errors.New("nats restore requires a declared RTO/RPO budget")
	// ErrStreamStateUnusable is returned for an empty or malformed stream probe.
	ErrStreamStateUnusable = errors.New("nats stream state probe is unusable")

	keyRefRE   = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
	streamRE   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,255}$`)
	serverRE   = regexp.MustCompile(`^(?:nats|tls|ws|wss)://\S+$`)
	credentialRe = regexp.MustCompile(`(?i)(token|password|secret)=`)
)

// Runner executes one external command and returns stdout. Tests substitute a
// fake so the integrity logic is exercised without a NATS server; production
// uses ExecRunner.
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

// Config is the executor's wiring. Every field that could silently default to
// something unsafe (server, directory, key reference) is required.
type Config struct {
	// ServerURL is the JetStream server to back up. It may carry credentials for
	// the CLI, but only its host is ever written to an artifact sidecar.
	ServerURL string
	// Dir holds stream backups and their manifests.
	Dir string
	// KeyRef is a scheme:// pointer to the encryption key, never the key.
	KeyRef string
	// Budget is the declared RTO/RPO every restore is graded against.
	Budget backup.Budget

	// NatsCLI is the binary name or absolute path. Defaults to "nats".
	NatsCLI string
	// ConnectTimeout bounds each CLI call. Defaults to 10s.
	ConnectTimeout time.Duration

	Runner Runner
	Now    func() time.Time
}

// StreamState is the subset of `nats stream info --json` state this engine
// depends on to prove a backup captured a non-empty stream.
type StreamState struct {
	Stream   string `json:"stream"`
	Messages int64  `json:"messages"`
	Bytes    int64  `json:"bytes"`
	FirstSeq uint64 `json:"firstSeq"`
	LastSeq  uint64 `json:"lastSeq"`
}

// manifest is the sidecar written next to every stream backup.
type manifest struct {
	SchemaVersion string      `json:"schemaVersion"`
	BackupID      string      `json:"backupId"`
	Kind          string      `json:"kind"`
	Digest        string      `json:"digest"`
	SizeBytes     int64       `json:"sizeBytes"`
	Stream        StreamState `json:"stream"`
	// SourceHost is recorded for provenance. The server URL (which may carry a
	// token or password) is never written to disk.
	SourceHost  string    `json:"sourceHost"`
	TarEntries  []string  `json:"tarEntries"`
	KeyRef      string    `json:"keyRef"`
	CreatedAt   time.Time `json:"createdAt"`
	RetainUntil time.Time `json:"retainUntil"`
}

// Executor implements backup.Executor for the NATS JetStream engine.
type Executor struct {
	cfg Config
}

// New validates the wiring and returns the executor.
func New(cfg Config) (*Executor, error) {
	if !serverRE.MatchString(strings.TrimSpace(cfg.ServerURL)) {
		return nil, fmt.Errorf("nats backup: server URL %q is not a nats:// / tls:// / ws:// / wss:// URL", cfg.ServerURL)
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("nats backup: a backup directory is required")
	}
	if !keyRefRE.MatchString(cfg.KeyRef) {
		return nil, fmt.Errorf("nats backup: keyRef %q is not a scheme://reference (plaintext keys are rejected)", cfg.KeyRef)
	}
	if cfg.Budget.RTOSeconds <= 0 || cfg.Budget.RPOSeconds <= 0 {
		return nil, ErrNoRestoreBudget
	}
	if cfg.NatsCLI == "" {
		cfg.NatsCLI = "nats"
	}
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = 10 * time.Second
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
func (e *Executor) Kind() backup.Kind { return backup.KindNATS }

// Backup captures one stream, verifies it immediately, and only then promotes
// it to an artifact. A backup that fails verification is deleted, never returned.
func (e *Executor) Backup(ctx context.Context, req backup.Request) (backup.Artifact, error) {
	stream := strings.TrimSpace(req.Scope)
	if stream == "" {
		return backup.Artifact{}, ErrStreamRequired
	}
	if !streamRE.MatchString(stream) {
		return backup.Artifact{}, fmt.Errorf("nats backup: invalid stream name %q", stream)
	}
	if err := os.MkdirAll(e.cfg.Dir, 0o700); err != nil {
		return backup.Artifact{}, err
	}

	// Probe the live stream first. An empty or unreadable probe must abort: an
	// artifact that claims a stream it never observed is a false claim.
	state, err := e.streamState(ctx, stream)
	if err != nil {
		return backup.Artifact{}, err
	}
	if err := state.verify(); err != nil {
		return backup.Artifact{}, fmt.Errorf("%w: %v", ErrStreamStateUnusable, err)
	}

	tmp, err := os.CreateTemp(e.cfg.Dir, ".nats-*.partial")
	if err != nil {
		return backup.Artifact{}, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	// `nats stream backup` refuses to write over an existing file, so drop the
	// placeholder.
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	backupArgs := append(e.commonArgs(), "stream", "backup", stream, tmpPath)
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.NatsCLI, backupArgs...); err != nil {
		return backup.Artifact{}, fmt.Errorf("nats stream backup %s: %w", stream, err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return backup.Artifact{}, err
	}

	digest, size, err := fileDigest(tmpPath)
	if err != nil {
		return backup.Artifact{}, err
	}
	entries, err := tarEntries(tmpPath)
	if err != nil {
		return backup.Artifact{}, fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if err := verifyTarHasContent(entries); err != nil {
		return backup.Artifact{}, fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}

	now := e.cfg.Now().UTC()
	backupID, err := newBackupID(stream, now)
	if err != nil {
		return backup.Artifact{}, err
	}
	retainUntil := now.Add(retentionOf(req))

	art := backup.Artifact{
		SchemaVersion: backup.ArtifactSchemaVersion,
		BackupID:      backupID,
		Kind:          backup.KindNATS,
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
		Kind:          string(backup.KindNATS),
		Digest:        digest,
		SizeBytes:     size,
		Stream:        state,
		SourceHost:    sourceHost(e.cfg.ServerURL),
		TarEntries:    entries,
		KeyRef:        e.cfg.KeyRef,
		CreatedAt:     now,
		RetainUntil:   retainUntil,
	}
	if err := e.writeManifest(record); err != nil {
		return backup.Artifact{}, err
	}
	if err := os.Rename(tmpPath, e.backupPath(backupID)); err != nil {
		_ = os.Remove(e.manifestPath(backupID))
		return backup.Artifact{}, err
	}
	return art, nil
}

// Verify re-checks an artifact against the bytes on disk, the recorded stream
// state and the tar entry set. It returns nil only when all three agree.
func (e *Executor) Verify(ctx context.Context, art backup.Artifact) error {
	if art.Kind != backup.KindNATS {
		return fmt.Errorf("%w: kind %q is not nats", ErrSnapshotUnverified, art.Kind)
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

	path := e.backupPath(art.BackupID)
	digest, size, err := fileDigest(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if digest != art.Digest || size != art.SizeBytes {
		return fmt.Errorf("%w: file on disk is %s/%d, artifact claims %s/%d",
			ErrSnapshotUnverified, digest, size, art.Digest, art.SizeBytes)
	}

	entries, err := tarEntries(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if err := verifyTarHasContent(entries); err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if !sameStringSet(entries, record.TarEntries) {
		return fmt.Errorf("%w: tar entries %v do not match the recorded set %v",
			ErrSnapshotUnverified, entries, record.TarEntries)
	}
	// A swapped backup of a different stream still re-hashes cleanly if someone
	// re-wrote the manifest. The recorded sequence state must describe a real,
	// non-empty stream and its name must match the artifact ID.
	if err := record.Stream.verify(); err != nil {
		return fmt.Errorf("%w: %v", ErrSnapshotUnverified, err)
	}
	if !strings.HasPrefix(art.BackupID, "nats-"+record.Stream.Stream+"-") {
		return fmt.Errorf("%w: artifact %q is not bound to stream %q",
			ErrSnapshotUnverified, art.BackupID, record.Stream.Stream)
	}
	return nil
}

// Streams enumerates the live streams. A scheduler uses it to ensure every
// stream is captured; the executor itself never claims "all streams" from a
// single artifact.
func (e *Executor) Streams(ctx context.Context) ([]string, error) {
	out, err := e.cfg.Runner.Run(ctx, e.cfg.NatsCLI, append(e.commonArgs(), "stream", "list", "--json")...)
	if err != nil {
		return nil, fmt.Errorf("nats stream list: %w", err)
	}
	return parseStreamList(out)
}

// Restore restores one stream into an isolated target server and reports
// observations. The verdict is computed by backup.EvaluateRestore, never here.
//
// The semantic checks (tenant identity, secrets, audit continuity, RPO) are
// HARD-003 3.8 work, so this method can only ever return a failed verdict. That
// is intentional: an unverified restore keeps the task failed and leaves the
// previous backup in place.
func (e *Executor) Restore(ctx context.Context, art backup.Artifact, req backup.RestoreRequest) (backup.RestoreResult, error) {
	if !req.Isolated {
		return backup.RestoreResult{}, ErrNotIsolated
	}
	if strings.TrimSpace(req.Target) == "" {
		return backup.RestoreResult{}, fmt.Errorf("nats restore: %w: empty target", ErrSameTarget)
	}
	if !serverRE.MatchString(strings.TrimSpace(req.Target)) {
		return backup.RestoreResult{}, fmt.Errorf("nats restore: target %q is not a server URL", req.Target)
	}
	if sameServer(e.cfg.ServerURL, req.Target) {
		return backup.RestoreResult{}, ErrSameTarget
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

	restoreArgs := []string{"--server", req.Target, "stream", "restore", e.backupPath(art.BackupID)}
	if _, err := e.cfg.Runner.Run(ctx, e.cfg.NatsCLI, restoreArgs...); err != nil {
		return backup.RestoreResult{}, fmt.Errorf("nats stream restore: %w", err)
	}

	elapsed := int(e.cfg.Now().Sub(started).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	checks = append(checks,
		backup.CheckResult{
			Key:     backup.CheckDataIntegrity,
			Outcome: backup.OutcomePassed,
			Detail:  fmt.Sprintf("digest %s and tar entry set re-verified before restore into %s", art.Digest, req.Target),
		},
		backup.CheckResult{
			Key:     backup.CheckTenantIdentity,
			Outcome: backup.OutcomeFailed,
			Detail:  "not verified: stream/tenant identity checks land in HARD-003 3.8",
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
			Detail:  "not measured: JetStream RPO needs a source sequence watermark, HARD-003 3.8",
		},
	)

	return backup.RestoreResult{
		Checks:     checks,
		RestoredAt: e.cfg.Now().UTC(),
		Verdict:    backup.EvaluateRestore(checks, e.cfg.Budget),
	}, nil
}

func (e *Executor) commonArgs() []string {
	return []string{"--server", e.cfg.ServerURL, "--timeout", e.cfg.ConnectTimeout.String()}
}

func (e *Executor) streamState(ctx context.Context, stream string) (StreamState, error) {
	out, err := e.cfg.Runner.Run(ctx, e.cfg.NatsCLI, append(e.commonArgs(), "stream", "info", stream, "--json")...)
	if err != nil {
		return StreamState{}, fmt.Errorf("nats stream info %s: %w", stream, err)
	}
	state, err := parseStreamInfo(out, stream)
	if err != nil {
		return StreamState{}, err
	}
	return state, nil
}

func (e *Executor) backupPath(backupID string) string {
	return filepath.Join(e.cfg.Dir, backupID+BackupSuffix)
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
	// A manifest that ever carried a server URL or credentials is rejected, even
	// on read: an old artifact must not become a credential leak vector.
	if strings.Contains(record.SourceHost, "@") || credentialRe.Match(payload) {
		return manifest{}, fmt.Errorf("%w: manifest for %q carries credentials", ErrSnapshotUnverified, backupID)
	}
	return record, nil
}

// verify rejects a stream that captured no writes. messages 0 means the stream
// was empty at backup time, which is not a restore point worth keeping.
func (s StreamState) verify() error {
	if s.Stream == "" || !streamRE.MatchString(s.Stream) {
		return fmt.Errorf("stream name %q is invalid", s.Stream)
	}
	if s.Messages <= 0 {
		return fmt.Errorf("stream %q reports %d messages; an empty stream is not a backup", s.Stream, s.Messages)
	}
	if s.Bytes <= 0 {
		return fmt.Errorf("stream %q reports %d bytes; refusing to treat an empty stream as a backup", s.Stream, s.Bytes)
	}
	if s.LastSeq < s.FirstSeq || s.FirstSeq == 0 {
		return fmt.Errorf("stream %q reports invalid sequence range %d..%d", s.Stream, s.FirstSeq, s.LastSeq)
	}
	return nil
}

// parseStreamInfo decodes `nats stream info --json`. The CLI has shipped both
// nested `state` and flat layouts, and both numbers and quoted numbers, so all
// spellings are accepted and anything else is an error.
func parseStreamInfo(raw []byte, want string) (StreamState, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return StreamState{}, fmt.Errorf("%w: stream info is not JSON: %v", ErrStreamStateUnusable, err)
	}
	state := doc
	if nested, ok := doc["state"].(map[string]any); ok {
		state = nested
	}
	name := want
	if cfg, ok := doc["config"].(map[string]any); ok {
		if reported, ok := cfg["name"].(string); ok && reported != "" {
			name = reported
		}
	}
	if name != want {
		return StreamState{}, fmt.Errorf("%w: stream info for %q reports name %q", ErrStreamStateUnusable, want, name)
	}
	messages, err := numericField(state, "messages", "num_messages", "numMessages")
	if err != nil {
		return StreamState{}, err
	}
	bytesCount, err := numericField(state, "bytes")
	if err != nil {
		return StreamState{}, err
	}
	first, err := numericField(state, "first_seq", "firstSeq")
	if err != nil {
		return StreamState{}, err
	}
	last, err := numericField(state, "last_seq", "lastSeq")
	if err != nil {
		return StreamState{}, err
	}
	return StreamState{
		Stream:   name,
		Messages: messages,
		Bytes:    bytesCount,
		FirstSeq: uint64(first),
		LastSeq:  uint64(last),
	}, nil
}

// parseStreamList decodes `nats stream list --json`, accepting both a JSON
// array of objects and a newline-delimited list of objects.
func parseStreamList(raw []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: stream list is empty", ErrStreamStateUnusable)
	}
	if trimmed[0] == '[' {
		var rows []map[string]any
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return nil, fmt.Errorf("%w: stream list is not valid JSON: %v", ErrStreamStateUnusable, err)
		}
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			if name, ok := row["name"].(string); ok && name != "" {
				names = append(names, name)
			}
		}
		return sortNames(names), nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	names := []string{}
	for {
		var row map[string]any
		if err := dec.Decode(&row); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("%w: stream list is not valid JSON lines: %v", ErrStreamStateUnusable, err)
		}
		if name, ok := row["name"].(string); ok && name != "" {
			names = append(names, name)
		}
	}
	return sortNames(names), nil
}

func sortNames(names []string) []string {
	out := append([]string(nil), names...)
	sort.Strings(out)
	return out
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
				return 0, fmt.Errorf("%w: field %q is not an integer: %v", ErrStreamStateUnusable, name, err)
			}
			return parsed, nil
		case string:
			parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%w: field %q is not an integer: %v", ErrStreamStateUnusable, name, err)
			}
			return parsed, nil
		default:
			return 0, fmt.Errorf("%w: field %q has unsupported type %T", ErrStreamStateUnusable, name, value)
		}
	}
	return 0, fmt.Errorf("%w: stream state is missing %q", ErrStreamStateUnusable, strings.Join(names, "/"))
}

// tarEntries lists the regular-file members of a stream backup tar. Opening the
// archive here is what separates a real `nats stream backup` from a truncated
// file or an HTML error page saved with a .tar suffix.
func tarEntries(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := tar.NewReader(file)
	entries := []string{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading backup tar: %w", err)
		}
		if header.Typeflag == tar.TypeReg {
			entries = append(entries, filepath.ToSlash(header.Name))
		}
	}
	return sortNames(entries), nil
}

func verifyTarHasContent(entries []string) error {
	if len(entries) == 0 {
		return errors.New("stream backup tar has no regular-file members")
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	left := append([]string(nil), a...)
	right := append([]string(nil), b...)
	sort.Strings(left)
	sort.Strings(right)
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// sourceHost returns the host (and port) of a server URL without any userinfo,
// token or password. It is the only provenance written to an artifact sidecar.
func sourceHost(serverURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return ""
	}
	return parsed.Host
}

func sameServer(a, b string) bool {
	return sourceHost(a) != "" && sourceHost(a) == sourceHost(b)
}

func retentionOf(req backup.Request) time.Duration {
	if req.RetainFor > 0 {
		return req.RetainFor
	}
	return 24 * time.Hour
}

func newBackupID(stream string, now time.Time) (string, error) {
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return fmt.Sprintf("nats-%s-%s-%s", stream, now.Format("20060102T150405Z"), hex.EncodeToString(suffix)), nil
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
