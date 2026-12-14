// Package backup defines the versioned execution contract for HARD-003:
// backup and restore of etcd, the PostgreSQL planes, NATS JetStream, Harbor
// metadata/object storage, platform secrets and supported PVC data.
//
// It is deliberately dependency-free (standard library only) so that hnbctl and
// the workers can share one contract without dragging a database or queue client
// into their module graphs. Nothing here executes a backup: this package is the
// seam an executor registers behind, plus the two decisions that must never be
// taken by an optimistic caller -- "did this restore actually verify?" and "may
// this backup be expired?".
package backup

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ArtifactSchemaVersion is the only artifact envelope this contract accepts.
// workerdump-shaped artifacts from earlier workers are adapted by their
// executor, not smuggled through this type.
const ArtifactSchemaVersion = "backup-artifact/v1"

// Kind is the closed set of backup engines. It mirrors the CHECK constraint on
// backup_tasks.engine (migration 120) exactly; scripts/validate_backup_execution.py
// fails the build when the two drift apart.
type Kind string

const (
	KindEtcd     Kind = "etcd"
	KindPostgres Kind = "postgres"
	// KindPostgresPhysical is a cluster-wide physical base backup plus the WAL
	// archive needed to replay it. It is a separate kind from KindPostgres on
	// purpose: a logical plane dump cannot be replayed, so claiming PITR off a
	// KindPostgres artifact would be a false claim rather than a shortcut.
	KindPostgresPhysical Kind = "postgres-physical"
	KindNATS             Kind = "nats"
	KindHarbor           Kind = "harbor"
	KindSecrets          Kind = "secrets"
	KindPVC              Kind = "pvc"
)

// AllKinds is the iteration order used by every validation and by the parity gate.
var AllKinds = []Kind{KindEtcd, KindPostgres, KindPostgresPhysical, KindNATS, KindHarbor, KindSecrets, KindPVC}

// Plane is the closed set of PostgreSQL planes. Only the logical postgres engine
// carries a plane; every other engine -- including the cluster-wide physical
// backup -- must leave it empty.
type Plane string

const (
	PlanePlatform Plane = "platform"
	PlaneMarket   Plane = "market"
	PlaneArtifact Plane = "artifact"
)

// AllPlanes is the plane closed set, mirrored by backup_tasks.plane.
var AllPlanes = []Plane{PlanePlatform, PlaneMarket, PlaneArtifact}

var (
	digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// keyRefRE requires a URI scheme. It rejects bare key material, base64 blobs
	// and hex digests, so a plaintext secret cannot be stored as a "reference".
	keyRefRE = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://\S+$`)
)

// Artifact is one completed backup. Digest and SizeBytes are what restore
// verification re-checks; KeyRef is a *pointer* to the encryption key, never the
// key itself.
type Artifact struct {
	SchemaVersion string
	BackupID      string
	Kind          Kind
	Plane         Plane
	Digest        string
	SizeBytes     int64
	KeyRef        string
	RetainUntil   time.Time
}

// Validate fails closed on every field an executor could get wrong.
func (a Artifact) Validate() error {
	var problems []string
	if a.SchemaVersion != ArtifactSchemaVersion {
		problems = append(problems, fmt.Sprintf("schemaVersion %q is not %q", a.SchemaVersion, ArtifactSchemaVersion))
	}
	if strings.TrimSpace(a.BackupID) == "" {
		problems = append(problems, "backupId is empty")
	}
	if !isKind(a.Kind) {
		problems = append(problems, fmt.Sprintf("kind %q is not in the closed set %v", a.Kind, AllKinds))
	}
	switch {
	case a.Kind == KindPostgres && !isPlane(a.Plane):
		problems = append(problems, fmt.Sprintf("postgres artifact needs a plane, got %q", a.Plane))
	case a.Kind == KindPostgresPhysical && a.Plane != "":
		// A physical base backup captures the whole cluster. Allowing a plane
		// here would let three "plane" artifacts share one cluster-wide file and
		// let retention delete a point that still backs the other two planes.
		problems = append(problems, fmt.Sprintf("physical base backup is cluster-wide; plane %q must be empty", a.Plane))
	case a.Kind != KindPostgres && a.Kind != KindPostgresPhysical && a.Plane != "":
		problems = append(problems, fmt.Sprintf("plane %q is only valid for the logical postgres engine", a.Plane))
	}
	if !digestRE.MatchString(a.Digest) {
		problems = append(problems, fmt.Sprintf("digest %q is not sha256:<64 lowercase hex>", a.Digest))
	}
	if a.SizeBytes < 0 {
		problems = append(problems, fmt.Sprintf("sizeBytes %d is negative", a.SizeBytes))
	}
	if !keyRefRE.MatchString(a.KeyRef) {
		problems = append(problems, fmt.Sprintf("keyRef %q is not a scheme://reference", a.KeyRef))
	}
	if a.RetainUntil.IsZero() {
		problems = append(problems, "retainUntil is unset; an artifact without retention cannot be governed")
	}
	if len(problems) > 0 {
		return fmt.Errorf("backup artifact invalid: %s", strings.Join(problems, "; "))
	}
	return nil
}

// Request is what a scheduler hands an executor.
type Request struct {
	ClusterID string
	Scope     string
	Trigger   string
	Actor     string
	TraceID   string
	RetainFor time.Duration
}

// RestoreRequest targets a *clean* target. Isolated false is rejected by
// executors rather than silently restoring over live data.
type RestoreRequest struct {
	ClusterID string
	Target    string
	Isolated  bool
	Actor     string
	TraceID   string
}

// RestoreResult carries the observations; Verdict is re-derived from them so a
// caller cannot hand-write "passed".
type RestoreResult struct {
	Checks     []CheckResult
	RestoredAt time.Time
	Verdict    Verdict
}

// Executor is implemented by one engine. Backup must return a validated
// Artifact; Restore must return checks whose verdict was computed by
// EvaluateRestore.
type Executor interface {
	Kind() Kind
	Backup(ctx context.Context, req Request) (Artifact, error)
	Restore(ctx context.Context, art Artifact, req RestoreRequest) (RestoreResult, error)
}

// ErrUnsupportedKind is returned instead of falling back to another engine.
var ErrUnsupportedKind = errors.New("unsupported backup kind")

// Registry maps a kind to exactly one executor.
type Registry struct {
	mu     sync.RWMutex
	byKind map[Kind]Executor
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byKind: make(map[Kind]Executor)}
}

// Register adds an executor. Registering an unknown kind or a second executor
// for the same kind is an error: silent replacement would let a new engine take
// over another engine's backups.
func (r *Registry) Register(e Executor) error {
	if e == nil {
		return errors.New("backup: cannot register a nil executor")
	}
	kind := e.Kind()
	if !isKind(kind) {
		return fmt.Errorf("%w: %q is not in the closed set %v", ErrUnsupportedKind, kind, AllKinds)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byKind[kind]; exists {
		return fmt.Errorf("backup: executor for kind %q is already registered", kind)
	}
	r.byKind[kind] = e
	return nil
}

// Lookup returns the executor for kind, or ErrUnsupportedKind. There is no
// default executor and no retry against another kind.
func (r *Registry) Lookup(kind Kind) (Executor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	executor, ok := r.byKind[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q (registered: %v)", ErrUnsupportedKind, kind, r.registeredLocked())
	}
	return executor, nil
}

// Registered lists the kinds that have an executor, for operator-facing errors.
func (r *Registry) Registered() []Kind {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.registeredLocked()
}

func (r *Registry) registeredLocked() []Kind {
	kinds := make([]Kind, 0, len(r.byKind))
	for kind := range r.byKind {
		kinds = append(kinds, kind)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	return kinds
}

func isKind(kind Kind) bool {
	for _, candidate := range AllKinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

func isPlane(plane Plane) bool {
	for _, candidate := range AllPlanes {
		if candidate == plane {
			return true
		}
	}
	return false
}
