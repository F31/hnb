package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/F31/hnb/pkg/core"
)

var (
	ErrConformanceIdentityChanged = errors.New("provider manifest identity changed")
	// ErrConformanceNotQualified is returned by CheckProviderConformance when a
	// provider is absent, unqualified, expired, or no longer covered by the
	// report retained on its manifest. The caller must never treat these as OK.
	ErrConformanceNotQualified = errors.New("provider conformance is not current")
)

func (s *PGStore) RegisterConformance(ctx context.Context, signed core.SignedConformanceReport) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT provider_id FROM provider_manifests WHERE provider_id=$1 FOR UPDATE`, signed.Report.ProviderID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	manifest, err := getManifest(ctx, tx, id)
	if err != nil {
		return err
	}
	if !ConformanceMatchesManifest(manifest, signed.Report) {
		return ErrConformanceIdentityChanged
	}
	if !time.Now().Before(signed.Report.ExpiresAt) {
		return ErrConformanceIdentityChanged
	}
	resources := manifest.ResourceRequirements
	if resources == nil {
		resources = make(map[string]any)
	}
	resources["conformanceReport"] = signed
	resourcesJSON, err := json.Marshal(resources)
	if err != nil {
		return err
	}
	evidence := append([]ConformanceEvidence(nil), manifest.ConformanceEvidence...)
	next := ConformanceEvidence{
		TestName: signed.Report.MatrixVersion + "/" + signed.Report.TargetKind + "/" + signed.Report.Action,
		Category: "runtime-target-lifecycle", Passed: true, EvidenceRef: signed.EvidenceDigest(),
	}
	merged := false
	for index := range evidence {
		if evidence[index].TestName == next.TestName {
			evidence[index] = next
			merged = true
			break
		}
	}
	if !merged {
		evidence = append(evidence, next)
	}
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return err
	}
	expiresAt := signed.Report.ExpiresAt
	if manifest.ConformanceExpiresAt != nil && manifest.ConformanceExpiresAt.Before(expiresAt) {
		expiresAt = *manifest.ConformanceExpiresAt
	}
	_, err = tx.ExecContext(ctx, `UPDATE provider_manifests SET conformance_level='production_ready',
		conformance_evidence=$1, conformance_expires_at=$2, resource_requirements=$3, updated_at=now()
		WHERE provider_id=$4`, string(evidenceJSON), expiresAt, string(resourcesJSON), id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func ConformanceMatchesManifest(manifest *ProviderManifest, report core.ConformanceReport) bool {
	if manifest.ProviderID != report.ProviderID || manifest.Version != report.ProviderVersion ||
		manifest.ProtocolVersion != "2.0.0" || manifest.Compatibility.ArtifactDigest != report.ArtifactDigest ||
		ManifestIdentityDigest(manifest) != report.ManifestDigest {
		return false
	}
	for _, action := range manifest.Actions {
		if action == report.Action {
			return true
		}
	}
	return false
}

func (s *PGStore) ExpireConformance(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		UPDATE provider_manifests SET conformance_level = 'none', updated_at = NOW()
		WHERE conformance_expires_at IS NOT NULL AND conformance_expires_at < NOW()
		AND conformance_level != 'none'
		RETURNING provider_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expired []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		expired = append(expired, id)
	}
	return expired, nil
}

// ListConformanceProviderIDs returns the ids whose qualification state the
// renewal sweeper must observe. Rows with no conformance_expires_at never
// carried a registration and cannot expire or drift, so they are excluded.
func (s *PGStore) ListConformanceProviderIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT provider_id FROM provider_manifests
		WHERE conformance_expires_at IS NOT NULL
		ORDER BY provider_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CheckProviderConformance fails closed: a provider that is missing, unreadable,
// unqualified, expired, or bound to a rewritten manifest is not conformant.
// Every branch that used to return nil made this method unusable as a gate.
func (s *PGStore) CheckProviderConformance(ctx context.Context, providerID string) error {
	manifest, err := s.GetManifest(ctx, providerID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrConformanceNotQualified
		}
		return err
	}
	if manifest.ConformanceLevel != "production_ready" || manifest.ConformanceExpiresAt == nil ||
		!time.Now().UTC().Before(manifest.ConformanceExpiresAt.UTC()) || !ConformanceReportMatches(manifest) {
		return ErrConformanceNotQualified
	}
	return nil
}

// ConformanceReportMatches re-reads the retained signed report and compares the
// digest it was signed over with the current manifest identity. It is exported
// so the renewal analyzer and this gate use one definition of drift. A missing,
// unreadable, or empty digest never counts as a match.
func ConformanceReportMatches(manifest *ProviderManifest) bool {
	raw, ok := manifest.ResourceRequirements["conformanceReport"]
	if !ok {
		return false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	var signed struct {
		Report struct {
			ManifestDigest string `json:"manifestDigest"`
		} `json:"report"`
	}
	if err := json.Unmarshal(encoded, &signed); err != nil {
		return false
	}
	current := ManifestIdentityDigest(manifest)
	return current != "" && signed.Report.ManifestDigest == current
}

func (s *PGStore) UpdateConformanceLevel(ctx context.Context, providerID, level string, expiresAt *time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE provider_manifests SET conformance_level = $1, conformance_expires_at = $2, updated_at = NOW()
		WHERE provider_id = $3`,
		level, expiresAt, providerID,
	)
	return err
}
