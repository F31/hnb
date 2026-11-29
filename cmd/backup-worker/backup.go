package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type BackupArtifact struct {
	SchemaVersion string    `json:"schemaVersion"`
	BackupID      string    `json:"backupId"`
	Path          string    `json:"path"`
	Digest        string    `json:"digest"`
	Size          int64     `json:"size"`
	CreatedAt     time.Time `json:"createdAt"`
	RetainUntil   time.Time `json:"retainUntil"`
}

func DumpPostgres(ctx context.Context, dsn, dir, prefix, pgDump string, retention time.Duration) (BackupArtifact, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return BackupArtifact{}, err
	}
	tmp, err := os.CreateTemp(dir, ".backup-*.tmp")
	if err != nil {
		return BackupArtifact{}, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)

	command := exec.CommandContext(ctx, pgDump, "--format=custom", "--compress=9", "--no-owner", "--no-privileges", "--file", tmpPath, dsn)
	command.Stdout, command.Stderr = io.Discard, os.Stderr
	if err := command.Run(); err != nil {
		return BackupArtifact{}, fmt.Errorf("pg_dump: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return BackupArtifact{}, err
	}
	digest, size, err := fileDigest(tmpPath)
	if err != nil {
		return BackupArtifact{}, err
	}
	now := time.Now().UTC()
	name := fmt.Sprintf("%s-%s.dump", prefix, now.Format("20060102T150405Z"))
	path := filepath.Join(dir, name)
	if err := os.Rename(tmpPath, path); err != nil {
		return BackupArtifact{}, err
	}
	artifact := BackupArtifact{
		SchemaVersion: "postgres-backup/v1", BackupID: strings.TrimSuffix(name, ".dump"),
		Path: name, Digest: digest, Size: size, CreatedAt: now, RetainUntil: now.Add(retention),
	}
	manifest, _ := json.MarshalIndent(artifact, "", "  ")
	if err := os.WriteFile(strings.TrimSuffix(path, ".dump")+".json", manifest, 0o600); err != nil {
		return BackupArtifact{}, err
	}
	return artifact, nil
}

func PrunePostgresBackups(dir string, now time.Time) error {
	entries, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	var all []BackupArtifact
	var manifests []string
	for _, manifest := range entries {
		data, err := os.ReadFile(manifest)
		if err != nil {
			continue
		}
		var artifact BackupArtifact
		if json.Unmarshal(data, &artifact) != nil || artifact.SchemaVersion != "postgres-backup/v1" {
			continue
		}
		all = append(all, artifact)
		manifests = append(manifests, manifest)
	}
	if len(all) <= 1 {
		return nil
	}
	// Keep the newest restore point even when it is past its nominal expiry.
	type candidate struct {
		artifact BackupArtifact
		manifest string
	}
	candidates := make([]candidate, 0, len(all))
	for i := range all {
		candidates = append(candidates, candidate{artifact: all[i], manifest: manifests[i]})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].artifact.CreatedAt.After(candidates[j].artifact.CreatedAt) })
	for _, item := range candidates[1:] {
		if !item.artifact.RetainUntil.Before(now) {
			continue
		}
		if err := os.Remove(item.manifest); err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(dir, item.artifact.Path))
	}
	return nil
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
