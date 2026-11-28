package appstore

import "testing"

func TestDescribeArtifactImagePackageAndHelm(t *testing.T) {
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	image, err := DescribeArtifact(Artifact{Name: "api", ArtifactType: ArtContainer, Repository: "hnb-tenant/apps", RegistryURL: "https://harbor.example", Digest: digest})
	if err != nil || image.Kind != OCIKindImage || image.Ref != "harbor.example/hnb-tenant/apps@"+digest {
		t.Fatalf("image = %+v err=%v", image, err)
	}
	helm, err := DescribeArtifact(Artifact{Name: "chart", ArtifactType: ArtHelmChart, Repository: "hnb-tenant/charts", Digest: digest,
		Metadata: map[string]any{"helm": map[string]any{"name": "app", "version": "1.2.3", "appVersion": "4.5.6"}}})
	if err != nil || helm.Kind != OCIKindHelm || helm.Helm == nil || helm.Helm.Version != "1.2.3" || helm.Ref != "hnb-tenant/charts@"+digest {
		t.Fatalf("helm = %+v err=%v", helm, err)
	}
	pkg, err := DescribeArtifact(Artifact{Name: "bundle", ArtifactType: ArtOfflineBundle, Repository: "hnb-tenant/generic", Digest: digest})
	if err != nil || pkg.Kind != OCIKindPackage {
		t.Fatalf("package = %+v err=%v", pkg, err)
	}
}

func TestDescribeArtifactRejectsUnsafeIdentity(t *testing.T) {
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, artifact := range []Artifact{
		{Name: "bad-digest", Repository: "hnb/generic", Digest: "sha256:ABC"},
		{Name: "traversal", Repository: "hnb/../generic", Digest: digest},
		{Name: "userinfo", Repository: "hnb/generic", Digest: digest, RegistryURL: "https://user:pass@harbor.example"},
	} {
		if _, err := DescribeArtifact(artifact); err == nil {
			t.Fatalf("unsafe artifact accepted: %+v", artifact)
		}
	}
}
