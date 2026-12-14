package backup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const testDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func validArtifact() Artifact {
	return Artifact{
		SchemaVersion: ArtifactSchemaVersion,
		BackupID:      "backup-1",
		Kind:          KindPostgres,
		Plane:         PlanePlatform,
		Digest:        testDigest,
		SizeBytes:     1024,
		KeyRef:        "kms://backup/platform",
		RetainUntil:   time.Now().Add(24 * time.Hour),
	}
}

func TestArtifactValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Artifact)
		wantErr string
	}{
		{name: "postgres plane artifact is valid"},
		{name: "etcd artifact needs no plane", mutate: func(a *Artifact) {
			a.Kind, a.Plane = KindEtcd, ""
		}},
		{name: "schema version is pinned", mutate: func(a *Artifact) { a.SchemaVersion = "postgres-backup/v1" }, wantErr: "schemaVersion"},
		{name: "empty backup id", mutate: func(a *Artifact) { a.BackupID = "  " }, wantErr: "backupId is empty"},
		{name: "unknown kind", mutate: func(a *Artifact) { a.Kind = "mysql"; a.Plane = "" }, wantErr: "closed set"},
		{name: "postgres without plane", mutate: func(a *Artifact) { a.Plane = "" }, wantErr: "needs a plane"},
		{name: "plane on non-postgres engine", mutate: func(a *Artifact) { a.Kind = KindEtcd }, wantErr: "only valid for the logical postgres engine"},
		{name: "physical backup is cluster-wide", mutate: func(a *Artifact) { a.Kind = KindPostgresPhysical }, wantErr: "cluster-wide"},
		{name: "physical backup without plane is valid", mutate: func(a *Artifact) {
			a.Kind = KindPostgresPhysical
			a.Plane = ""
		}},
		{name: "unknown plane", mutate: func(a *Artifact) { a.Plane = "control" }, wantErr: "needs a plane"},
		{name: "uppercase digest", mutate: func(a *Artifact) {
			a.Digest = "sha256:" + strings.Repeat("A", 64)
		}, wantErr: "lowercase hex"},
		{name: "short digest", mutate: func(a *Artifact) { a.Digest = "sha256:abc" }, wantErr: "lowercase hex"},
		{name: "negative size", mutate: func(a *Artifact) { a.SizeBytes = -1 }, wantErr: "negative"},
		{name: "raw key material as key ref", mutate: func(a *Artifact) { a.KeyRef = "c2VjcmV0LWtleQ==" }, wantErr: "scheme://reference"},
		{name: "key ref without host", mutate: func(a *Artifact) { a.KeyRef = "kms://" }, wantErr: "scheme://reference"},
		{name: "missing retention", mutate: func(a *Artifact) { a.RetainUntil = time.Time{} }, wantErr: "retainUntil is unset"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			artifact := validArtifact()
			if tc.mutate != nil {
				tc.mutate(&artifact)
			}
			err := artifact.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid artifact, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err, tc.wantErr)
			}
		})
	}
}

type stubExecutor struct {
	kind Kind
}

func (s stubExecutor) Kind() Kind { return s.kind }

func (s stubExecutor) Backup(context.Context, Request) (Artifact, error) {
	return validArtifact(), nil
}

func (s stubExecutor) Restore(context.Context, Artifact, RestoreRequest) (RestoreResult, error) {
	return RestoreResult{}, nil
}

func TestRegistryRegisterAndLookup(t *testing.T) {
	registry := NewRegistry()
	if _, err := registry.Lookup(KindEtcd); !errors.Is(err, ErrUnsupportedKind) {
		t.Fatalf("lookup on empty registry must fail closed, got %v", err)
	}
	if err := registry.Register(stubExecutor{kind: KindEtcd}); err != nil {
		t.Fatalf("register etcd: %v", err)
	}
	if err := registry.Register(stubExecutor{kind: KindHarbor}); err != nil {
		t.Fatalf("register harbor: %v", err)
	}
	executor, err := registry.Lookup(KindHarbor)
	if err != nil {
		t.Fatalf("lookup harbor: %v", err)
	}
	if executor.Kind() != KindHarbor {
		t.Fatalf("lookup returned kind %q, want harbor", executor.Kind())
	}
	if got := registry.Registered(); len(got) != 2 || got[0] != KindEtcd || got[1] != KindHarbor {
		t.Fatalf("registered kinds = %v, want sorted [etcd harbor]", got)
	}
	if _, err := registry.Lookup(KindPostgres); !errors.Is(err, ErrUnsupportedKind) {
		t.Fatalf("missing kind must not fall back to another executor, got %v", err)
	}
	if !strings.Contains(registry.mustLookupError(KindPostgres), "registered: [etcd harbor]") {
		t.Fatalf("unsupported-kind error must list registered kinds: %s", registry.mustLookupError(KindPostgres))
	}
}

func (r *Registry) mustLookupError(kind Kind) string {
	_, err := r.Lookup(kind)
	return err.Error()
}

func TestRegistryRejectsDuplicateAndInvalid(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(nil); err == nil || !strings.Contains(err.Error(), "nil executor") {
		t.Fatalf("nil executor must be rejected, got %v", err)
	}
	if err := registry.Register(stubExecutor{kind: "mysql"}); !errors.Is(err, ErrUnsupportedKind) {
		t.Fatalf("unknown kind must be rejected, got %v", err)
	}
	if err := registry.Register(stubExecutor{kind: KindNATS}); err != nil {
		t.Fatalf("first nats register: %v", err)
	}
	if err := registry.Register(stubExecutor{kind: KindNATS}); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate registration must fail, got %v", err)
	}
}
