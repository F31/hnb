package toolkit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"
)

const FunctionalRestoreSchema = "functional-restore/v1"

// FunctionalRestoreManifest is a deliberately narrow, non-production restore
// input. It covers only the PostgreSQL plane dumps; it does not prove a complete
// recovery (JetStream, identity, KMS and RTO/RPO are out of scope).
type FunctionalRestoreManifest struct {
	SchemaVersion string                   `yaml:"schemaVersion" json:"schemaVersion"`
	Scope         string                   `yaml:"scope" json:"scope"`
	BackupID      string                   `yaml:"backupId" json:"backupId"`
	ClusterUID    string                   `yaml:"clusterUID" json:"clusterUID"`
	Namespace     string                   `yaml:"namespace" json:"namespace"`
	ConfigDigest  string                   `yaml:"configDigest" json:"configDigest"`
	LockDigest    string                   `yaml:"lockDigest" json:"lockDigest"`
	SnapshotAt    time.Time                `yaml:"snapshotAt" json:"snapshotAt"`
	Entries       []FunctionalRestoreEntry `yaml:"entries" json:"entries"`
}

type FunctionalRestoreEntry struct {
	Kind     string `yaml:"kind,omitempty" json:"kind,omitempty"`
	Plane    string `yaml:"plane,omitempty" json:"plane,omitempty"`
	Database string `yaml:"database" json:"database"`
	Role     string `yaml:"role" json:"role"`
	Path     string `yaml:"path" json:"path"`
	Digest   string `yaml:"digest" json:"digest"`
	Size     int64  `yaml:"size" json:"size"`
}

type FunctionalRestoreReport struct {
	SchemaVersion     string                   `json:"schemaVersion"`
	Scope             string                   `json:"scope"`
	BackupID          string                   `json:"backupId"`
	ClusterUID        string                   `json:"clusterUID"`
	Namespace         string                   `json:"namespace"`
	InputsVerified    bool                     `json:"inputsVerified"`
	RestoreAuthorized bool                     `json:"restoreAuthorized"`
	Applied           bool                     `json:"applied"`
	StartedAt         *time.Time               `json:"startedAt,omitempty"`
	FinishedAt        *time.Time               `json:"finishedAt,omitempty"`
	RTOSeconds        int64                    `json:"rtoSeconds,omitempty"`
	RPOSeconds        int64                    `json:"rpoSeconds,omitempty"`
	RTOVerified       bool                     `json:"rtoVerified"`
	RPOVerified       bool                     `json:"rpoVerified"`
	Entries           []FunctionalRestoreEntry `json:"entries"`
	Blockers          []string                 `json:"blockers,omitempty"`
}

func DecodeFunctionalRestore(data []byte) (*FunctionalRestoreManifest, error) {
	var manifest FunctionalRestoreManifest
	if err := decodeStrict(data, &manifest); err != nil {
		return nil, fmt.Errorf("invalid functional restore manifest")
	}
	if manifest.SchemaVersion != FunctionalRestoreSchema {
		return nil, fmt.Errorf("unsupported functional restore schema")
	}
	return &manifest, nil
}

// VerifyFunctionalRestore checks local bytes and target identity before any
// destructive action. It never opens a database, contacts a workload, or edits
// history.
func VerifyFunctionalRestore(ctx context.Context, cfg *DeploymentConfig, lockData []byte, manifest *FunctionalRestoreManifest, dir, clusterUID string) (FunctionalRestoreReport, error) {
	report := FunctionalRestoreReport{SchemaVersion: "functional-restore-report/v1", Scope: "postgresql-only", ClusterUID: clusterUID}
	if cfg == nil || manifest == nil {
		return report, fmt.Errorf("configuration and functional restore manifest are required")
	}
	if manifest.Scope != "postgresql-only" && manifest.Scope != "full" {
		return report, fmt.Errorf("unsupported functional restore scope")
	}
	report.Scope = manifest.Scope
	if cfg.Spec.Mode != ModeExisting || cfg.Spec.Platform.Infrastructure.PostgreSQL.Mode != "bundled" {
		return report, fmt.Errorf("functional restore supports only existing clusters with bundled PostgreSQL")
	}
	if manifest.ClusterUID == "" || manifest.ClusterUID != clusterUID {
		return report, fmt.Errorf("functional restore target cluster UID mismatch")
	}
	if manifest.Namespace != cfg.Spec.Platform.Namespace || manifest.BackupID == "" {
		return report, fmt.Errorf("functional restore target namespace/backup identity mismatch")
	}
	if manifest.SnapshotAt.IsZero() || manifest.SnapshotAt.After(time.Now().UTC().Add(5*time.Minute)) {
		return report, fmt.Errorf("functional restore snapshot time is invalid")
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return report, fmt.Errorf("cannot compute configuration identity")
	}
	if manifest.ConfigDigest != digestOf(encoded) || manifest.LockDigest != digestOf(lockData) {
		return report, fmt.Errorf("functional restore manifest does not match configuration/release lock")
	}
	lock, err := DecodeReleaseLock(lockData)
	if err != nil || len(lock.Validate()) > 0 {
		return report, fmt.Errorf("invalid recorded release lock")
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return report, fmt.Errorf("functional restore backup directory must be private and not a symlink")
	}
	planes := map[string]PlaneConfig{}
	for _, p := range cfg.Spec.Platform.Infrastructure.Planes {
		planes[p.Name] = p
	}
	seen, paths := map[string]bool{}, map[string]bool{}
	for idx := range manifest.Entries {
		entry := &manifest.Entries[idx]
		if err := ctx.Err(); err != nil {
			return report, fmt.Errorf("functional restore verification canceled")
		}
		kind := entry.Kind
		if kind == "" {
			kind = "postgresql"
			entry.Kind = kind
		}
		key := kind + "/" + entry.Plane
		if paths[entry.Path] || !validBundleDigest(entry.Digest) || entry.Size <= 0 || entry.Size > 16<<30 {
			return report, fmt.Errorf("duplicate or invalid functional restore entry")
		}
		switch kind {
		case "postgresql":
			plane, ok := planes[entry.Plane]
			if !ok || entry.Database != plane.Database || entry.Role != plane.Role {
				return report, fmt.Errorf("functional restore entry does not match an owned plane")
			}
		case "jetstream", "identity-kms":
			if entry.Plane != "" || entry.Database != "" || entry.Role != "" {
				return report, fmt.Errorf("invalid non-PostgreSQL functional restore scope")
			}
		default:
			return report, fmt.Errorf("unsupported functional restore entry kind")
		}
		if manifest.Scope == "postgresql-only" && kind != "postgresql" {
			return report, fmt.Errorf("postgresql-only restore contains non-PostgreSQL material")
		}
		if seen[key] || paths[entry.Path] {
			return report, fmt.Errorf("duplicate functional restore entry")
		}
		seen[key], paths[entry.Path] = true, true
		path, err := bundleSafePath(dir, entry.Path)
		if err != nil {
			return report, fmt.Errorf("functional restore material missing or outside its private directory")
		}
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() != entry.Size {
			return report, fmt.Errorf("functional restore material is not private or has incorrect size")
		}
		if err := verifyRecoveryFile(ctx, path, RecoveryBackupEntry{Kind: kind, Plane: entry.Plane, Digest: entry.Digest, Size: entry.Size}); err != nil {
			return report, err
		}
	}
	for plane := range planes {
		if !seen["postgresql/"+plane] {
			return report, fmt.Errorf("missing functional restore dump for plane %s", plane)
		}
	}
	if manifest.Scope == "full" {
		for _, kind := range []string{"jetstream", "identity-kms"} {
			if !seen[kind+"/"] {
				return report, fmt.Errorf("missing functional restore material for %s", kind)
			}
		}
	}
	sort.Slice(manifest.Entries, func(i, j int) bool {
		if manifest.Entries[i].Kind != manifest.Entries[j].Kind {
			return manifest.Entries[i].Kind < manifest.Entries[j].Kind
		}
		return manifest.Entries[i].Plane < manifest.Entries[j].Plane
	})
	report.BackupID, report.Namespace = manifest.BackupID, manifest.Namespace
	report.Entries = append([]FunctionalRestoreEntry(nil), manifest.Entries...)
	report.InputsVerified = true
	report.RestoreAuthorized = true
	return report, nil
}

// BuildFunctionalRestoreManifest creates the manifest consumed by
// VerifyFunctionalRestore. It binds entries to the exact config and release lock.
func BuildFunctionalRestoreManifest(cfg *DeploymentConfig, lockData []byte, clusterUID, backupID string, entries []FunctionalRestoreEntry) (*FunctionalRestoreManifest, error) {
	if cfg == nil || len(lockData) == 0 || clusterUID == "" || backupID == "" || len(entries) == 0 {
		return nil, fmt.Errorf("configuration, release lock, cluster identity, backup id and entries are required")
	}
	if _, err := DecodeReleaseLock(lockData); err != nil {
		return nil, fmt.Errorf("invalid release lock")
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return &FunctionalRestoreManifest{
		SchemaVersion: FunctionalRestoreSchema, Scope: "postgresql-only", BackupID: backupID,
		ClusterUID: clusterUID, Namespace: cfg.Spec.Platform.Namespace,
		ConfigDigest: digestOf(encoded), LockDigest: digestOf(lockData),
		SnapshotAt: time.Now().UTC(), Entries: entries,
	}, nil
}

// FileDigest returns the same signed digest used by recovery manifests.
func FileDigest(path string) (string, int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	return digestOf(data), int64(len(data)), nil
}
