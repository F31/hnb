package handler

import "testing"

func TestBuildNetworkPolicyPreviewRejectsOverbroadPeer(t *testing.T) {
	preview, violations := buildNetworkPolicyPreview(networkPolicyPreviewRequest{
		Name: "allow-web", Namespace: "default", PolicyTypes: []string{"Ingress"},
		Ingress: []networkPolicyPeerRule{{Port: 80, Protocol: "TCP"}},
	}, clusterResourceResult{StatusCode: 404})
	if len(violations) == 0 || violations[0].Code != "OVERBROAD_POLICY" {
		t.Fatalf("expected overbroad rejection, preview=%+v violations=%+v", preview, violations)
	}
}

func TestBuildNetworkPolicyPreviewBuildsScopedManifest(t *testing.T) {
	preview, violations := buildNetworkPolicyPreview(networkPolicyPreviewRequest{
		Name: "allow-web", Namespace: "default", Description: "allow frontend",
		PodSelector: map[string]string{"app": "web"}, PolicyTypes: []string{"Ingress", "Egress"},
		Ingress: []networkPolicyPeerRule{{Namespace: "frontend", Port: 8080, Protocol: "TCP"}},
		Egress:  []networkPolicyPeerRule{{Namespace: "backend", Port: 5432}},
	}, clusterResourceResult{StatusCode: 404})
	if len(violations) != 0 {
		t.Fatalf("unexpected violations: %+v", violations)
	}
	if preview.Existing || preview.Ownership != "none" || len(preview.Warnings) != 0 || preview.Digest == "" {
		t.Fatalf("preview = %+v", preview)
	}
	spec := preview.Manifest["spec"].(map[string]any)
	if len(spec["ingress"].([]any)) != 1 || len(spec["egress"].([]any)) != 1 {
		t.Fatalf("spec = %#v", spec)
	}
	metadata := preview.Manifest["metadata"].(map[string]any)
	if metadata["labels"].(map[string]any)["hnb.io/managed-by"] != networkPolicyManagedBy {
		t.Fatalf("labels = %#v", metadata["labels"])
	}
}

func TestBuildNetworkPolicyPreviewDetectsForeignOwnership(t *testing.T) {
	_, violations := buildNetworkPolicyPreview(networkPolicyPreviewRequest{
		Name: "deny-all", Namespace: "default", PolicyTypes: []string{"Ingress"},
	}, clusterResourceResult{StatusCode: 200, Body: []byte(`{"metadata":{"labels":{"hnb.io/managed-by":"another-controller"}}}`)})
	if len(violations) == 0 || violations[0].Code != "RESOURCE_CONFLICT" {
		t.Fatalf("expected ownership conflict, got %+v", violations)
	}
}
