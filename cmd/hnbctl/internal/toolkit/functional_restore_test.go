package toolkit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func functionalRestoreFixture(t *testing.T) (*DeploymentConfig, []byte, *FunctionalRestoreManifest, string) {
	t.Helper()
	cfg, err := DecodeConfig([]byte(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Spec.Mode = ModeExisting
	cfg.Spec.Cluster.Strategy = StrategyExisting
	cfg.Spec.Cluster.KubeconfigFile = "/tmp/kc"
	cfg.Spec.Cluster.Nodes = nil
	lock := lockFixture("functional-restore", "1.0")
	lockData, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := &FunctionalRestoreManifest{SchemaVersion: FunctionalRestoreSchema, Scope: "postgresql-only",
		BackupID: "backup-functional", ClusterUID: "cluster-uid", Namespace: cfg.Spec.Platform.Namespace,
		ConfigDigest: digestOf(encoded), LockDigest: digestOf(lockData), SnapshotAt: time.Now().UTC()}
	for _, p := range cfg.Spec.Platform.Infrastructure.Planes {
		name := p.Name + ".dump"
		data := []byte("private restore payload for " + p.Name)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		manifest.Entries = append(manifest.Entries, FunctionalRestoreEntry{Plane: p.Name, Database: p.Database, Role: p.Role, Path: name, Digest: digestOf(data), Size: int64(len(data))})
	}
	return cfg, lockData, manifest, dir
}

func TestFunctionalRestoreVerifiesInputs(t *testing.T) {
	cfg, lockData, manifest, dir := functionalRestoreFixture(t)
	report, err := VerifyFunctionalRestore(context.Background(), cfg, lockData, manifest, dir, "cluster-uid")
	if err != nil {
		t.Fatal(err)
	}
	if !report.InputsVerified || !report.RestoreAuthorized || report.Applied || len(report.Entries) != 3 {
		t.Fatalf("unexpected functional restore report: %+v", report)
	}
}

func TestFunctionalRestoreRefusesForeignOrUnsafeInputs(t *testing.T) {
	for name, change := range map[string]func(*DeploymentConfig, *FunctionalRestoreManifest, string){
		"cluster": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, _ string) { m.ClusterUID = "foreign" },
		"namespace": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, _ string) {
			m.Namespace = "foreign"
		},
		"config": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, _ string) {
			m.ConfigDigest = "sha256:" + "f" + string(make([]byte, 63))
		},
		"missing-plane": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, _ string) { m.Entries = m.Entries[:2] },
		"wrong-role":    func(_ *DeploymentConfig, m *FunctionalRestoreManifest, _ string) { m.Entries[0].Role = "customer" },
		"loose-perm": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, dir string) {
			_ = os.Chmod(filepath.Join(dir, m.Entries[0].Path), 0644)
		},
		"corrupt": func(_ *DeploymentConfig, m *FunctionalRestoreManifest, dir string) {
			_ = os.WriteFile(filepath.Join(dir, m.Entries[0].Path), []byte("corrupt"), 0600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, lockData, manifest, dir := functionalRestoreFixture(t)
			change(cfg, manifest, dir)
			if _, err := VerifyFunctionalRestore(context.Background(), cfg, lockData, manifest, dir, "cluster-uid"); err == nil {
				t.Fatal("unsafe functional restore input accepted")
			}
		})
	}
}

func TestFunctionalRestoreFullScopeRequiresJetStreamAndIdentity(t *testing.T) {
	cfg, lockData, manifest, dir := functionalRestoreFixture(t)
	manifest.Scope = "full"
	manifest.Entries = append(manifest.Entries, FunctionalRestoreEntry{Kind: "jetstream", Path: "jetstream.tar.gz"})
	manifest.Entries = append(manifest.Entries, FunctionalRestoreEntry{Kind: "identity-kms", Path: "identity-kms.yaml"})
	for i := len(manifest.Entries) - 2; i < len(manifest.Entries); i++ {
		e := &manifest.Entries[i]
		data := []byte("private " + e.Kind)
		if err := os.WriteFile(filepath.Join(dir, e.Path), data, 0600); err != nil {
			t.Fatal(err)
		}
		e.Digest, e.Size = digestOf(data), int64(len(data))
	}
	if _, err := VerifyFunctionalRestore(context.Background(), cfg, lockData, manifest, dir, "cluster-uid"); err != nil {
		t.Fatal(err)
	}
	manifest.Entries = manifest.Entries[:len(manifest.Entries)-1]
	if _, err := VerifyFunctionalRestore(context.Background(), cfg, lockData, manifest, dir, "cluster-uid"); err == nil {
		t.Fatal("full restore without identity/KMS accepted")
	}
}
