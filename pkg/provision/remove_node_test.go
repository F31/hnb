package provision

import (
	"context"
	"strings"
	"testing"
)

type removeNodeRunner struct {
	scripts []string
	output  string
}

func (r *removeNodeRunner) Run(_ context.Context, _ NodeSpec, _ []byte, script string) (string, error) {
	r.scripts = append(r.scripts, script)
	if r.output != "" {
		return r.output, nil
	}
	return "__HNB_NODE_REMOVED__", nil
}

func TestRemoveNodeResetsKubeletAndReturnsEvidence(t *testing.T) {
	runner := &removeNodeRunner{}
	p := New(WithBootstrapper(&NodeBootstrapper{
		SSH: runner,
		Key: fakeKeyResolver{},
	}))
	result, err := p.RemoveNode(context.Background(), RemoveNodeSpec{
		TenantID: "t1", TargetID: "00000000-0000-4000-8000-0000000000aa",
		NodeName: "worker-1", User: "root", Port: 22,
		SSHCredential: SecretReference{Provider: "local", Scope: "tenant", Name: "ssh", Version: "1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.NodeName != "worker-1" || len(runner.scripts) != 1 {
		t.Fatalf("unexpected result: %+v scripts=%d", result, len(runner.scripts))
	}
	script := runner.scripts[0]
	for _, want := range []string{"kubeadm reset -f", "systemctl stop kubelet", "__HNB_NODE_REMOVED__"} {
		if !strings.Contains(script, want) {
			t.Fatalf("removal script missing %q: %s", want, script)
		}
	}
}

func TestRemoveNodeRequiresEvidenceMarker(t *testing.T) {
	runner := &removeNodeRunner{output: "no marker"}
	p := New(WithBootstrapper(&NodeBootstrapper{SSH: runner, Key: fakeKeyResolver{}}))
	_, err := p.RemoveNode(context.Background(), RemoveNodeSpec{
		TenantID: "t1", NodeName: "worker-1",
		SSHCredential: SecretReference{Provider: "local", Scope: "tenant", Name: "ssh", Version: "1"},
	})
	if err == nil || !strings.Contains(err.Error(), "evidence marker") {
		t.Fatalf("expected missing-marker failure, got %v", err)
	}
}
