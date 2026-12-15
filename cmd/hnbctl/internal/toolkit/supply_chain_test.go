package toolkit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/F31/hnb/pkg/supplychain"
)

func TestLockImageRefsRejectsIncompleteOrDuplicateLocks(t *testing.T) {
	digest := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := LockImageRefs(nil); err == nil {
		t.Fatal("nil lock accepted")
	}
	if _, err := LockImageRefs(&ReleaseLock{}); err == nil {
		t.Fatal("empty image lock accepted")
	}
	if _, err := LockImageRefs(&ReleaseLock{Images: []PinnedImage{{Name: "a", Digest: digest}}}); err == nil {
		t.Fatal("missing reference accepted")
	}
	if _, err := LockImageRefs(&ReleaseLock{Images: []PinnedImage{{Name: "a", Ref: "registry.invalid/a:v1"}}}); err == nil {
		t.Fatal("missing digest accepted")
	}
	duplicate := &ReleaseLock{Images: []PinnedImage{
		{Name: "a", Ref: "registry.invalid/a:v1", Digest: digest},
		{Name: "b", Ref: "registry.invalid/a:v1", Digest: digest},
	}}
	if _, err := LockImageRefs(duplicate); err == nil {
		t.Fatal("duplicate reference accepted")
	}
	refs, err := LockImageRefs(&ReleaseLock{Images: []PinnedImage{
		{Name: "a", Ref: "registry.invalid/a:v1", Digest: digest},
	}})
	if err != nil || len(refs) != 1 || refs[0].Name != "registry.invalid/a:v1" || refs[0].Digest != digest {
		t.Fatalf("unexpected refs: %+v err=%v", refs, err)
	}
}

func TestLoadSupplyChainEvidenceRejectsBadInputs(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadSupplyChainEvidence(""); err == nil {
		t.Fatal("empty path accepted")
	}
	if _, err := LoadSupplyChainEvidence(filepath.Join(dir, "absent.json")); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := LoadSupplyChainEvidence(dir); err == nil {
		t.Fatal("directory accepted")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"schemaVersion":"wrong","images":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSupplyChainEvidence(bad); err == nil {
		t.Fatal("wrong schema accepted")
	} else {
		var gateErr *supplychain.GateError
		if !errors.As(err, &gateErr) {
			t.Fatalf("expected GateError, got %v", err)
		}
	}
}
