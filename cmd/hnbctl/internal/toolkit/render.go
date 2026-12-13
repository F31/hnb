package toolkit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// RenderLockedChart produces a local candidate manifest. It never contacts a
// cluster or authorizes installation. The package, overlay and image identities
// all come from the same lock; operator bindings contain only Secret references.
func RenderLockedChart(ctx context.Context, cfg *DeploymentConfig, lock *ReleaseLock, chartPath string, bindings []byte, stage string) ([]byte, error) {
	if cfg == nil || lock == nil || cfg.Spec.Mode != ModeExisting {
		return nil, fmt.Errorf("render requires an existing-cluster configuration and lock")
	}
	if stage != "startup" && stage != "full" {
		return nil, fmt.Errorf("stage must be startup or full")
	}
	if _, ok := ProfileShape(cfg.Spec.Profile); !ok {
		return nil, fmt.Errorf("unknown deployment profile %q", cfg.Spec.Profile)
	}
	if stage == "startup" && cfg.Spec.Profile != ProfileMinimal {
		return nil, fmt.Errorf("startup stage is only valid for the Minimal profile")
	}
	if cfg.Spec.Profile != ProfileMinimal && !CurrentEvidence.ProfileCertified(cfg.Spec.Profile) {
		return nil, fmt.Errorf("profile %s has no certified evidence", cfg.Spec.Profile)
	}
	packageBytes, err := os.ReadFile(chartPath)
	if err != nil {
		return nil, fmt.Errorf("chart package unavailable")
	}
	name, version, err := chartMetadata(chartPath)
	if err != nil {
		return nil, fmt.Errorf("invalid chart package")
	}
	matched := false
	for _, chart := range lock.Charts {
		if chart.Name == name && chart.Version == version && chart.Digest == "sha256:"+sha256Hex(packageBytes) {
			matched = true
		}
	}
	if !matched {
		return nil, fmt.Errorf("chart package does not match release lock")
	}
	// The render stage is the first place the effective backing is visible: a
	// config cannot distinguish bundled from in-cluster-ha, but the bindings
	// declare it. A profile certified only for in-cluster-ha must not render
	// with bundled or external just because the profile name is certified.
	backing := ""
	if shape, ok := ProfileShape(cfg.Spec.Profile); ok {
		backing = shape.Backings
	}
	values := map[string]any{}
	if err := yaml.Unmarshal(bindings, &values); err != nil {
		return nil, fmt.Errorf("invalid binding values")
	}
	if global, ok := values["global"].(map[string]any); ok {
		if declared, _ := global["backings"].(string); declared != "" {
			if !knownBacking(declared) {
				return nil, fmt.Errorf("unknown global.backings %q", declared)
			}
			backing = declared
		}
	}
	if cfg.Spec.Profile != ProfileMinimal && !CurrentEvidence.ProfileCertifiedFor(cfg.Spec.Profile, backing) {
		return nil, fmt.Errorf("profile %s has no certified evidence for backing %s", cfg.Spec.Profile, backing)
	}
	// Reject inline connection credentials even if a later override would hide
	// them: they must never be copied to Helm values or retained output.
	for _, entry := range values {
		if m, ok := entry.(map[string]any); ok {
			if db, ok := m["db"].(map[string]any); ok && db["dsn"] != nil && db["dsn"] != "" {
				return nil, fmt.Errorf("bindings must use db.existingSecret instead of db.dsn")
			}
		}
	}
	entry := func(key string) map[string]any {
		m, ok := values[key].(map[string]any)
		if !ok {
			m = map[string]any{}
			values[key] = m
		}
		return m
	}
	global := entry("global")
	global["imageRegistry"] = ""
	imageRegistry := strings.TrimSpace(cfg.Spec.Artifacts.ImageRegistry)
	if imageRegistry != "" && !validImageRegistry(imageRegistry) {
		return nil, fmt.Errorf("artifacts.imageRegistry is invalid")
	}
	imagePullSecret := strings.TrimSpace(cfg.Spec.Artifacts.ImagePullSecret)
	if imagePullSecret != "" && !validName(imagePullSecret) {
		return nil, fmt.Errorf("artifacts.imagePullSecret is invalid")
	}
	if pg, ok := global["postgresql"].(map[string]any); ok && pg["dsn"] != nil && pg["dsn"] != "" {
		return nil, fmt.Errorf("bindings must not use a global database DSN")
	}
	secretName := func(ref string) (string, error) {
		parts := strings.Split(ref, "/")
		if !validSecretRef(ref) || len(parts) == 2 && parts[0] != cfg.Spec.Platform.Namespace {
			return "", fmt.Errorf("Secret binding is outside the installation namespace")
		}
		return parts[len(parts)-1], nil
	}
	for _, plane := range cfg.Spec.Platform.Infrastructure.Planes {
		dbSecret, err := secretName(plane.PostgreSQLSecretRef)
		if err != nil {
			return nil, err
		}
		natsSecret, err := secretName(plane.NATSSecretRef)
		if err != nil {
			return nil, err
		}
		for name := range values {
			if name == "global" {
				continue
			}
			m, ok := values[name].(map[string]any)
			if !ok {
				continue
			}
			owner := "platform"
			if name == "app-market" {
				owner = "market"
			}
			if owner != plane.Name {
				continue
			}
			if db, ok := m["db"].(map[string]any); ok {
				db["existingSecret"], db["secretKey"] = dbSecret, "dsn"
			}
			if nc, ok := m["nats"].(map[string]any); ok {
				nc["existingAccountSecret"] = natsSecret
			}
		}
	}
	allowedImages := map[string]bool{}
	for _, image := range lock.Images {
		if image.ManifestDigest == "" || image.Platform != "linux/amd64" {
			return nil, fmt.Errorf("lock must identify each image's amd64 manifest")
		}
		repository := strings.Split(image.Ref, "@")[0]
		tag := ""
		if colon := strings.LastIndex(repository, ":"); colon > strings.LastIndex(repository, "/") {
			tag = repository[colon+1:]
			repository = repository[:colon]
		}
		if imageRegistry != "" {
			repository = strings.TrimSuffix(imageRegistry, "/") + "/" + image.Name
		}
		imageValues := map[string]any{"repository": repository, "digest": image.ManifestDigest}
		if tag != "" {
			imageValues["tag"] = tag
		}
		if image.Name == "sandbox" {
			entry("apiserver")["sandbox"] = imageValues
			entry("operation-worker")["sandbox"] = imageValues
			entry("cluster-agent")["sandbox"] = imageValues
		} else {
			entry(image.Name)["image"] = imageValues
		}
		allowedImages[repository+"@"+image.ManifestDigest] = true
		if tag != "" {
			allowedImages[repository+":"+tag+"@"+image.ManifestDigest] = true
		}
		if image.Name == "cluster-agent" {
			entry("apiserver")["agentOnboarding"] = map[string]any{"image": repository + "@" + image.ManifestDigest}
		}
	}
	// Read the selection overlay from the verified package, not an unrelated
	// working-tree file. No extraction or remote Helm dependency update is needed.
	gz, err := gzip.NewReader(bytes.NewReader(packageBytes))
	if err != nil {
		return nil, fmt.Errorf("invalid chart archive")
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	overlayNames := []string{"minimal"}
	switch cfg.Spec.Profile {
	case ProfileNano:
		// Nano/Edge is its own composition, not Minimal minus components: the
		// overlay must also be able to omit resources Minimal declares.
		overlayNames = []string{"nano"}
	case ProfileLiteHA:
		overlayNames = append(overlayNames, "lite-ha")
	case ProfileFused3:
		overlayNames = append(overlayNames, "fused-3")
	case ProfileManagementFleet:
		overlayNames = append(overlayNames, "management-fleet")
	case ProfileStandardHA:
		overlayNames = append(overlayNames, "lite-ha", "standard-ha")
	case ProfileEnterprise:
		overlayNames = append(overlayNames, "lite-ha", "standard-ha", "enterprise")
	}
	if stage == "startup" {
		overlayNames = []string{"startup"}
	}
	overlays := map[string][]byte{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid chart archive")
		}
		base := strings.TrimPrefix(header.Name, "./")
		for _, overlayName := range overlayNames {
			if base != name+"/overlays/"+overlayName+".yaml" {
				continue
			}
			if header.Typeflag != tar.TypeReg || header.Size > 1024*1024 {
				return nil, fmt.Errorf("invalid chart overlay")
			}
			contents, err := io.ReadAll(reader)
			if err != nil {
				return nil, fmt.Errorf("cannot read chart overlay")
			}
			overlays[overlayName] = contents
		}
	}
	for _, overlayName := range overlayNames {
		if len(overlays[overlayName]) == 0 {
			return nil, fmt.Errorf("verified chart lacks selection overlay %s", overlayName)
		}
	}
	dir, err := os.MkdirTemp("", "hnb-render-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	verifiedChart := filepath.Join(dir, "chart.tgz")
	if err := os.WriteFile(verifiedChart, packageBytes, 0o600); err != nil {
		return nil, err
	}
	encoded, err := yaml.Marshal(values)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "bindings.yaml"), encoded, 0o600); err != nil {
		return nil, err
	}
	commandArgs := []string{"template", cfg.Metadata.Name, verifiedChart, "--namespace", cfg.Spec.Platform.Namespace}
	for _, overlayName := range overlayNames {
		path := filepath.Join(dir, overlayName+".yaml")
		if err := os.WriteFile(path, overlays[overlayName], 0o600); err != nil {
			return nil, err
		}
		commandArgs = append(commandArgs, "-f", path)
	}
	commandArgs = append(commandArgs, "-f", filepath.Join(dir, "bindings.yaml"))
	command := exec.CommandContext(ctx, "helm", commandArgs...)
	output, err := command.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("locked Chart rendering failed: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("locked Chart rendering failed; check binding references and local Helm availability")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(output))
	var result bytes.Buffer
	encoder := yaml.NewEncoder(&result)
	defer encoder.Close()
	clusterKinds := map[string]bool{"Namespace": true, "ClusterRole": true, "ClusterRoleBinding": true,
		"CustomResourceDefinition": true, "StorageClass": true, "PersistentVolume": true}
	for {
		var doc map[string]any
		if err := decoder.Decode(&doc); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("invalid rendered manifest")
		}
		if len(doc) == 0 {
			continue
		}
		kind, _ := doc["kind"].(string)
		if kind == "Secret" {
			return nil, fmt.Errorf("rendered chart must reference existing Secrets")
		}
		if !clusterKinds[kind] {
			metadata, ok := doc["metadata"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("rendered resource lacks metadata")
			}
			metadata["namespace"] = cfg.Spec.Platform.Namespace
		}
		if imagePullSecret != "" {
			if err := injectImagePullSecret(doc, imagePullSecret); err != nil {
				return nil, err
			}
		}
		if err := validateRenderValues(doc, allowedImages); err != nil {
			return nil, err
		}
		if err := encoder.Encode(doc); err != nil {
			return nil, err
		}
	}
	if result.Len() == 0 {
		return nil, fmt.Errorf("chart rendered no resources")
	}
	return result.Bytes(), nil
}

func injectImagePullSecret(doc map[string]any, secret string) error {
	kind, _ := doc["kind"].(string)
	var podSpec map[string]any
	switch kind {
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job":
		spec, ok := doc["spec"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered %s lacks spec", kind)
		}
		template, ok := spec["template"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered %s lacks pod template", kind)
		}
		podSpec, ok = template["spec"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered %s lacks pod spec", kind)
		}
	case "CronJob":
		spec, ok := doc["spec"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered CronJob lacks spec")
		}
		job, ok := spec["jobTemplate"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered CronJob lacks job template")
		}
		template, ok := job["spec"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered CronJob lacks job spec")
		}
		podSpec, ok = template["template"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered CronJob lacks pod template")
		}
		podSpec, ok = podSpec["spec"].(map[string]any)
		if !ok {
			return fmt.Errorf("rendered CronJob lacks pod spec")
		}
	default:
		return nil
	}
	refs, _ := podSpec["imagePullSecrets"].([]any)
	for _, ref := range refs {
		if m, ok := ref.(map[string]any); ok && m["name"] == secret {
			return nil
		}
	}
	podSpec["imagePullSecrets"] = append(refs, map[string]any{"name": secret})
	return nil
}

func validateRenderValues(value any, allowedImages map[string]bool) error {
	switch v := value.(type) {
	case map[string]any:
		if v["name"] == "DB_DSN" && v["value"] != nil {
			return fmt.Errorf("rendered database credential is inline")
		}
		if image, ok := v["image"].(string); ok && !allowedImages[image] {
			return fmt.Errorf("rendered image %q is outside the release lock", image)
		}
		for _, child := range v {
			if err := validateRenderValues(child, allowedImages); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := validateRenderValues(child, allowedImages); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteRenderedManifest is replay-safe: identical bytes are accepted, different
// bytes never replace an existing output. The artifact remains permission-restricted.
func WriteRenderedManifest(path string, data []byte) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("render output must be a private regular file")
		}
		old, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(old, data) {
			return fmt.Errorf("render output differs; choose a new output path")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("render output inaccessible")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil || n != len(data) {
		os.Remove(path)
		return fmt.Errorf("render output incomplete")
	}
	return nil
}

// ApplyBackingValue injects the selected data-plane backing into a bindings
// values document before rendering. External disables the bundled subcharts;
// bundled re-enables them; in-cluster-ha leaves both enabled (the render-time
// profile gate still refuses an HA backing for a non-HA profile).
func ApplyBackingValue(bindings []byte, backing string) ([]byte, error) {
	if !knownBacking(backing) {
		return nil, fmt.Errorf("unknown backing %q", backing)
	}
	values := map[string]any{}
	if len(bindings) > 0 {
		if err := yaml.Unmarshal(bindings, &values); err != nil {
			return nil, fmt.Errorf("invalid binding values")
		}
	}
	global, _ := values["global"].(map[string]any)
	if global == nil {
		global = map[string]any{}
	}
	global["backings"] = backing
	values["global"] = global
	setEnabled := func(key string, enabled bool) {
		m, _ := values[key].(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		m["enabled"] = enabled
		values[key] = m
	}
	if backing == BackingExternal {
		setEnabled("postgresql", false)
		setEnabled("nats", false)
	} else {
		setEnabled("postgresql", true)
		setEnabled("nats", true)
	}
	out, err := yaml.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("cannot encode binding values")
	}
	return out, nil
}
