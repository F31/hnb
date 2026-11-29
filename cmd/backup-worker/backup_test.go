package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDumpPostgresAndPrune(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "pg_dump")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'dump-bytes' > \"$6\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	artifact, err := DumpPostgres(context.Background(), "postgres://fixture", dir, "postgres", script, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Digest == "" || artifact.Size != 10 {
		t.Fatalf("artifact = %+v", artifact)
	}
	manifestPath := filepath.Join(dir, artifact.BackupID+".json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var stored BackupArtifact
	if json.Unmarshal(data, &stored) != nil || stored.RetainUntil.Before(artifact.CreatedAt) {
		t.Fatalf("manifest = %+v", stored)
	}
	// Expire all but keep the newest restore point.
	stored.RetainUntil = time.Now().Add(-time.Hour)
	data, _ = json.Marshal(stored)
	if err := os.WriteFile(manifestPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := DumpPostgres(context.Background(), "postgres://fixture", dir, "postgres-new", script, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := PrunePostgresBackups(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Fatalf("expired backup was not pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, second.BackupID+".json")); err != nil {
		t.Fatalf("newest restore point removed: %v", err)
	}
}
