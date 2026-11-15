package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfigPrefersKarmadaKubeconfig(t *testing.T) {
	t.Setenv("KUBECONFIG", "/tmp/fallback")
	t.Setenv("KARMADA_KUBECONFIG", "/tmp/karmada")
	t.Setenv("KARMADA_MEMBER_STATUS_INTERVAL", "45s")
	cfg := loadConfig()
	if cfg.Kubeconfig != "/tmp/karmada" {
		t.Fatalf("Kubeconfig = %q", cfg.Kubeconfig)
	}
	if cfg.MemberStatusInterval != 45*time.Second {
		t.Fatalf("member status interval = %s", cfg.MemberStatusInterval)
	}
}

func TestGetDurationEnvFallsBackOnInvalidValue(t *testing.T) {
	t.Setenv("TEST_DURATION", "not-a-duration")
	if got := getDurationEnv("TEST_DURATION", 30*time.Second); got != 30*time.Second {
		t.Fatalf("duration = %s", got)
	}
	t.Setenv("TEST_DURATION", "-1s")
	if got := getDurationEnv("TEST_DURATION", 30*time.Second); got != 30*time.Second {
		t.Fatalf("duration = %s", got)
	}
}

func TestGetIntEnvFallsBackOnInvalidValue(t *testing.T) {
	t.Setenv("TEST_REPLICAS", "not-a-number")
	if got := getIntEnv("TEST_REPLICAS", 1); got != 1 {
		t.Fatalf("replicas = %d", got)
	}
	t.Setenv("TEST_REPLICAS", "6")
	if got := getIntEnv("TEST_REPLICAS", 1); got != 1 {
		t.Fatalf("replicas = %d", got)
	}
	t.Setenv("TEST_REPLICAS", "3")
	if got := getIntEnv("TEST_REPLICAS", 1); got != 3 {
		t.Fatalf("replicas = %d", got)
	}
}

func TestNATSOptionsRequiresPair(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "user")
	if err := os.WriteFile(user, []byte("platform"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{NATSUserFile: user}
	if _, err := natsOptions(cfg); err == nil {
		t.Fatal("expected an error for a user file without a password file")
	}
}
