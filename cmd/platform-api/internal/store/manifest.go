package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/F31/hnb/pkg/core"
	"github.com/lib/pq"
)

// ProviderManifest is the manifest the planner reads. It is an alias rather
// than a parallel struct: a signature binds exact fields, so two copies that
// drift apart would make every digest meaningless. Before this alias existed
// the store type and core.ProviderManifest had to be updated by hand in step,
// and nothing checked that they agreed.
type ProviderManifest = core.ProviderManifest

type ProviderDependency = core.ProviderDependency

type ConformanceEvidence = core.ConformanceEvidence

type CompatibilityEntry struct {
	ID                string
	CoreVersion       string
	ProviderID        string
	ProviderVersion   string
	RuntimeTargetType string
	Compatible        bool
	ConstraintReason  string
	CreatedAt         time.Time
}

func (s *PGStore) GetManifest(ctx context.Context, providerID string) (*ProviderManifest, error) {
	return getManifest(ctx, s.db, providerID)
}

type manifestQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func getManifest(ctx context.Context, query manifestQuerier, providerID string) (*ProviderManifest, error) {
	manifest := &ProviderManifest{}
	var capabilities, actions []string
	var permissionsJSON, resourceJSON, depsJSON, compatJSON, evidenceJSON, storageDriverPackageJSON string
	var rolloutJSON, signatureJSON string
	var expiresAt, manifestExpiresAt sql.NullTime

	err := query.QueryRowContext(ctx, `
		SELECT provider_id, name, version, protocol_version,
			capabilities, actions, permissions, resource_requirements,
			dependencies, compatibility, rollout, signature, expires_at, conformance_level,
			conformance_evidence, conformance_expires_at, storage_driver_package
		FROM provider_manifests
		WHERE provider_id = $1
		  AND (SELECT count(*) FROM provider_manifests WHERE provider_id = $1) = 1`, providerID,
	).Scan(
		&manifest.ProviderID, &manifest.Name, &manifest.Version, &manifest.ProtocolVersion,
		pq.Array(&capabilities), pq.Array(&actions),
		&permissionsJSON, &resourceJSON, &depsJSON, &compatJSON,
		&rolloutJSON, &signatureJSON, &manifestExpiresAt,
		&manifest.ConformanceLevel, &evidenceJSON, &expiresAt, &storageDriverPackageJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	manifest.Capabilities = capabilities
	manifest.Actions = actions
	json.Unmarshal([]byte(permissionsJSON), &manifest.Permissions)
	json.Unmarshal([]byte(resourceJSON), &manifest.ResourceRequirements)
	json.Unmarshal([]byte(depsJSON), &manifest.Dependencies)
	json.Unmarshal([]byte(compatJSON), &manifest.Compatibility)
	json.Unmarshal([]byte(rolloutJSON), &manifest.Rollout)
	json.Unmarshal([]byte(signatureJSON), &manifest.Signature)
	json.Unmarshal([]byte(evidenceJSON), &manifest.ConformanceEvidence)
	if storageDriverPackageJSON != "null" && storageDriverPackageJSON != "{}" {
		json.Unmarshal([]byte(storageDriverPackageJSON), &manifest.StorageDriverPackage)
	}
	if expiresAt.Valid {
		manifest.ConformanceExpiresAt = &expiresAt.Time
	}
	if manifestExpiresAt.Valid {
		manifest.ExpiresAt = &manifestExpiresAt.Time
	}
	return manifest, nil
}

// ManifestIdentityDigest ignores qualification metadata, so a report cannot
// qualify a different base manifest and renewals remain bound to the same input.
// It delegates to core so the platform and any manifest signer canonicalise the
// same bytes; an empty result means the manifest could not be encoded, and an
// empty digest never equals a report's digest, so the comparison fails closed.
func ManifestIdentityDigest(manifest *ProviderManifest) string {
	digest, err := manifest.IdentityDigest()
	if err != nil {
		return ""
	}
	return digest
}

func (s *PGStore) SaveManifest(ctx context.Context, manifest *ProviderManifest) error {
	if manifest.StorageDriverPackage != nil {
		if err := manifest.StorageDriverPackage.Validate(manifest.Version, time.Now()); err != nil {
			return fmt.Errorf("validate storage driver package: %w", err)
		}
	}
	permissionsJSON, _ := json.Marshal(manifest.Permissions)
	resourceJSON, _ := json.Marshal(manifest.ResourceRequirements)
	depsJSON, _ := json.Marshal(manifest.Dependencies)
	compatJSON, _ := json.Marshal(manifest.Compatibility)
	evidenceJSON, _ := json.Marshal(manifest.ConformanceEvidence)
	storageDriverPackageJSON, _ := json.Marshal(manifest.StorageDriverPackage)
	rolloutJSON, _ := json.Marshal(manifest.Rollout)
	signatureJSON, _ := json.Marshal(manifest.Signature)
	// The shipped columns are NOT NULL with a '{}' default, so a nil Go slice
	// must be sent as an empty array rather than SQL NULL.
	capabilities, actions := pq.Array(manifest.Capabilities), pq.Array(manifest.Actions)
	if manifest.Capabilities == nil {
		capabilities = pq.Array([]string{})
	}
	if manifest.Actions == nil {
		actions = pq.Array([]string{})
	}

	// provider_id carries no unique constraint, so ON CONFLICT cannot express
	// the upsert. Lock the existing rows instead: exactly one row is updated,
	// none inserts, and duplicates are reported rather than silently merged.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM provider_manifests WHERE provider_id = $1 FOR UPDATE`, manifest.ProviderID)
	if err != nil {
		return err
	}
	locked := 0
	for rows.Next() {
		locked++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if locked > 1 {
		return fmt.Errorf("provider %q has %d manifest rows; refusing an ambiguous upsert", manifest.ProviderID, locked)
	}
	if locked == 1 {
		_, err = tx.ExecContext(ctx, `
			UPDATE provider_manifests SET
				name = $2, version = $3, protocol_version = $4, capabilities = $5, actions = $6,
				permissions = $7, resource_requirements = $8, dependencies = $9, compatibility = $10,
				rollout = $11, signature = $12, expires_at = $13,
				conformance_level = $14, conformance_evidence = $15, conformance_expires_at = $16,
				storage_driver_package = $17, updated_at = NOW()
			WHERE provider_id = $1`,
			manifest.ProviderID, manifest.Name, manifest.Version, manifest.ProtocolVersion,
			capabilities, actions, string(permissionsJSON), string(resourceJSON),
			string(depsJSON), string(compatJSON), string(rolloutJSON), string(signatureJSON), manifest.ExpiresAt,
			manifest.ConformanceLevel, string(evidenceJSON),
			manifest.ConformanceExpiresAt, string(storageDriverPackageJSON))
	} else {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO provider_manifests (
				provider_id, name, version, protocol_version,
				capabilities, actions, permissions, resource_requirements,
				dependencies, compatibility, rollout, signature, expires_at, conformance_level,
				conformance_evidence, conformance_expires_at, storage_driver_package
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
			manifest.ProviderID, manifest.Name, manifest.Version, manifest.ProtocolVersion,
			capabilities, actions, string(permissionsJSON), string(resourceJSON),
			string(depsJSON), string(compatJSON), string(rolloutJSON), string(signatureJSON), manifest.ExpiresAt,
			manifest.ConformanceLevel, string(evidenceJSON),
			manifest.ConformanceExpiresAt, string(storageDriverPackageJSON))
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PGStore) DeleteManifest(ctx context.Context, providerID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM provider_manifests WHERE provider_id = $1`, providerID)
	return err
}

func (s *PGStore) CheckCompatibility(ctx context.Context, coreVersion, providerID, providerVersion, targetType string) (*CompatibilityEntry, error) {
	entry := &CompatibilityEntry{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id, core_version, provider_id, provider_version, runtime_target_type, compatible, COALESCE(constraint_reason, ''), created_at
		FROM provider_compatibility_matrix
		WHERE core_version = $1 AND provider_id = $2 AND provider_version = $3 AND runtime_target_type = $4`,
		coreVersion, providerID, providerVersion, targetType,
	).Scan(&entry.ID, &entry.CoreVersion, &entry.ProviderID, &entry.ProviderVersion,
		&entry.RuntimeTargetType, &entry.Compatible, &entry.ConstraintReason, &entry.CreatedAt)
	if err != nil {
		return nil, err
	}
	return entry, nil
}

func (s *PGStore) SaveCompatibility(ctx context.Context, entry *CompatibilityEntry) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO provider_compatibility_matrix (core_version, provider_id, provider_version, runtime_target_type, compatible, constraint_reason)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		ON CONFLICT (core_version, provider_id, provider_version, runtime_target_type) DO UPDATE SET
			compatible = EXCLUDED.compatible,
			constraint_reason = EXCLUDED.constraint_reason`,
		entry.CoreVersion, entry.ProviderID, entry.ProviderVersion,
		entry.RuntimeTargetType, entry.Compatible, entry.ConstraintReason,
	)
	return err
}
