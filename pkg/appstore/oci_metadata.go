package appstore

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const (
	OCIKindImage   = "image"
	OCIKindHelm    = "helm"
	OCIKindPackage = "package"
)

var (
	ociDigestPattern     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	ociRepositoryPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)
)

type HelmChartMetadata struct {
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	AppVersion string `json:"appVersion,omitempty"`
}

type OCIMetadata struct {
	Kind       string             `json:"kind"`
	Ref        string             `json:"ref"`
	MediaType  string             `json:"mediaType"`
	Digest     string             `json:"digest"`
	Repository string             `json:"repository"`
	Helm       *HelmChartMetadata `json:"helm,omitempty"`
}

// DescribeArtifact returns the canonical image/package/Helm OCI view of an
// artifact. It validates the digest and repository before exposing a pull ref.
func DescribeArtifact(artifact Artifact) (OCIMetadata, error) {
	if !ociDigestPattern.MatchString(artifact.Digest) {
		return OCIMetadata{}, fmt.Errorf("artifact %q must use a lowercase sha256 digest", artifact.Name)
	}
	repository := strings.Trim(strings.TrimSpace(artifact.Repository), "/")
	if !ociRepositoryPattern.MatchString(repository) {
		return OCIMetadata{}, fmt.Errorf("artifact %q has an unsafe repository", artifact.Name)
	}
	kind := OCIKindPackage
	switch artifact.ArtifactType {
	case ArtContainer, ArtOCI:
		kind = OCIKindImage
	case ArtHelmChart:
		kind = OCIKindHelm
	}
	mediaType := strings.TrimSpace(artifact.MediaType)
	if mediaType == "" {
		mediaType = "application/vnd.oci.image.manifest.v1+json"
	}
	ref := repository + "@" + artifact.Digest
	if registry := strings.TrimSpace(artifact.RegistryURL); registry != "" {
		parsed, err := url.Parse(registry)
		if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "" && parsed.Scheme != "https" && parsed.Scheme != "http") {
			return OCIMetadata{}, fmt.Errorf("artifact %q has an invalid registry URL", artifact.Name)
		}
		ref = parsed.Host + "/" + repository + "@" + artifact.Digest
	}
	metadata := OCIMetadata{Kind: kind, Ref: ref, MediaType: mediaType, Digest: artifact.Digest, Repository: repository}
	if kind == OCIKindHelm {
		if helm, ok := artifact.Metadata["helm"].(map[string]any); ok {
			metadata.Helm = &HelmChartMetadata{
				Name: stringValue(helm["name"]), Version: stringValue(helm["version"]), AppVersion: stringValue(helm["appVersion"]),
			}
		}
	}
	return metadata, nil
}

func stringValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}
