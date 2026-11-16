package handler

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"k8s.io/apimachinery/pkg/util/validation"
)

const networkPolicyManagedBy = "hnb-network-policy"

type networkPolicyPeerRule struct {
	Namespace string `json:"namespace,omitempty"`
	Port      int    `json:"port,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
}

type networkPolicyPreviewRequest struct {
	Name        string                  `json:"name"`
	Namespace   string                  `json:"namespace"`
	Description string                  `json:"description,omitempty"`
	PodSelector map[string]string       `json:"podSelector"`
	PolicyTypes []string                `json:"policyTypes"`
	Ingress     []networkPolicyPeerRule `json:"ingress"`
	Egress      []networkPolicyPeerRule `json:"egress"`
}

type networkPolicyPreview struct {
	Manifest    map[string]any `json:"manifest"`
	PolicyTypes []string       `json:"policyTypes"`
	Warnings    []string       `json:"warnings"`
	Existing    bool           `json:"existing"`
	Ownership   string         `json:"ownership"`
	Digest      string         `json:"digest"`
}

func (h *ProxyHandler) PreviewNetworkPolicy(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	var input networkPolicyPreviewRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeLocalClusterProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "The network policy preview request is invalid.")
		return
	}
	existing := h.fetchClusterResource(r, clusterID, fmt.Sprintf("apis/networking.k8s.io/v1/namespaces/%s/networkpolicies/%s", input.Namespace, input.Name))
	preview, violations := buildNetworkPolicyPreview(input, existing)
	if len(violations) > 0 {
		writeLocalClusterProblem(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "The network policy is invalid or over-privileged.", violations...)
		return
	}
	response.Success(w, preview)
}

func buildNetworkPolicyPreview(input networkPolicyPreviewRequest, existing clusterResourceResult) (networkPolicyPreview, []consoleViolation) {
	violations := []consoleViolation{}
	if issues := validation.IsDNS1123Subdomain(input.Name); len(issues) > 0 {
		violations = append(violations, consoleViolation{Field: "name", Code: "INVALID_VALUE", Message: strings.Join(issues, ",")})
	}
	if issues := validation.IsDNS1123Label(input.Namespace); len(issues) > 0 {
		violations = append(violations, consoleViolation{Field: "namespace", Code: "INVALID_VALUE", Message: strings.Join(issues, ",")})
	}
	for key, value := range input.PodSelector {
		if issues := validation.IsQualifiedName(key); len(issues) > 0 {
			violations = append(violations, consoleViolation{Field: "podSelector." + key, Code: "INVALID_VALUE", Message: strings.Join(issues, ",")})
		}
		if issues := validation.IsValidLabelValue(value); len(issues) > 0 {
			violations = append(violations, consoleViolation{Field: "podSelector." + key, Code: "INVALID_VALUE", Message: strings.Join(issues, ",")})
		}
	}
	seenTypes := map[string]bool{}
	for i, policyType := range input.PolicyTypes {
		if policyType != "Ingress" && policyType != "Egress" {
			violations = append(violations, consoleViolation{Field: fmt.Sprintf("policyTypes[%d]", i), Code: "UNSUPPORTED_VALUE", Message: "only Ingress and Egress are supported"})
		}
		if seenTypes[policyType] {
			violations = append(violations, consoleViolation{Field: fmt.Sprintf("policyTypes[%d]", i), Code: "DUPLICATE_VALUE"})
		}
		seenTypes[policyType] = true
	}
	if len(input.PolicyTypes) == 0 {
		violations = append(violations, consoleViolation{Field: "policyTypes", Code: "REQUIRED"})
	}
	if seenTypes["Ingress"] {
		violations = append(violations, validatePolicyRules("ingress", input.Ingress)...)
	}
	if seenTypes["Egress"] {
		violations = append(violations, validatePolicyRules("egress", input.Egress)...)
	}
	if len(violations) > 0 {
		return networkPolicyPreview{}, violations
	}

	labels := map[string]any{"hnb.io/managed-by": networkPolicyManagedBy}
	annotations := map[string]any{}
	if input.Description != "" {
		annotations["hnb.io/description"] = input.Description
	}
	podSelector := map[string]any{}
	if len(input.PodSelector) > 0 {
		podSelector["matchLabels"] = stringAnyMap(input.PodSelector)
	}
	spec := map[string]any{
		"podSelector": podSelector,
		"policyTypes": append([]string{}, input.PolicyTypes...),
	}
	if seenTypes["Ingress"] {
		spec["ingress"] = policyRuleManifests(input.Ingress, "from")
	}
	if seenTypes["Egress"] {
		spec["egress"] = policyRuleManifests(input.Egress, "to")
	}
	manifest := map[string]any{
		"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
		"metadata": map[string]any{"name": input.Name, "namespace": input.Namespace, "labels": labels, "annotations": annotations},
		"spec":     spec,
	}

	warnings := []string{}
	if len(input.PodSelector) == 0 && !seenTypes["Ingress"] && !seenTypes["Egress"] {
		warnings = append(warnings, "This policy selects every Pod in the namespace without allow rules (default deny).")
	}
	if !seenTypes["Egress"] {
		warnings = append(warnings, "Egress is not restricted by this policy.")
	}

	ownership := "none"
	isExisting := false
	if existing.StatusCode == http.StatusOK && existing.Err == "" {
		isExisting = true
		var document struct {
			Metadata struct {
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
		}
		if json.Unmarshal(existing.Body, &document) == nil {
			if owner := document.Metadata.Labels["hnb.io/managed-by"]; owner == networkPolicyManagedBy {
				ownership = "managed"
			} else if owner != "" {
				ownership = "foreign"
			} else {
				ownership = "unmanaged"
			}
		}
	}
	if ownership == "foreign" {
		violations = append(violations, consoleViolation{Field: "name", Code: "RESOURCE_CONFLICT", Message: "the NetworkPolicy is managed by another owner"})
		return networkPolicyPreview{}, violations
	}

	encoded, _ := json.Marshal(manifest)
	return networkPolicyPreview{
		Manifest: manifest, PolicyTypes: append([]string{}, input.PolicyTypes...), Warnings: warnings,
		Existing: isExisting, Ownership: ownership, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(encoded)),
	}, nil
}

func validatePolicyRules(direction string, rules []networkPolicyPeerRule) []consoleViolation {
	violations := []consoleViolation{}
	for i, rule := range rules {
		field := fmt.Sprintf("%s[%d]", direction, i)
		if rule.Namespace == "" {
			violations = append(violations, consoleViolation{Field: field + ".namespace", Code: "OVERBROAD_POLICY", Message: "peer namespace is required"})
		} else if issues := validation.IsDNS1123Label(rule.Namespace); len(issues) > 0 {
			violations = append(violations, consoleViolation{Field: field + ".namespace", Code: "INVALID_VALUE", Message: strings.Join(issues, ",")})
		}
		if rule.Port < 0 || rule.Port > 65535 {
			violations = append(violations, consoleViolation{Field: field + ".port", Code: "INVALID_VALUE"})
		}
		if rule.Protocol != "" && rule.Protocol != "TCP" && rule.Protocol != "UDP" && rule.Protocol != "SCTP" {
			violations = append(violations, consoleViolation{Field: field + ".protocol", Code: "UNSUPPORTED_VALUE"})
		}
	}
	return violations
}

func policyRuleManifests(rules []networkPolicyPeerRule, direction string) []any {
	result := make([]any, 0, len(rules))
	for _, rule := range rules {
		peer := map[string]any{
			"namespaceSelector": map[string]any{"matchLabels": map[string]string{"kubernetes.io/metadata.name": rule.Namespace}},
		}
		item := map[string]any{direction: []any{peer}}
		if rule.Port > 0 {
			protocol := rule.Protocol
			if protocol == "" {
				protocol = "TCP"
			}
			item["ports"] = []any{map[string]any{"port": rule.Port, "protocol": protocol}}
		}
		result = append(result, item)
	}
	return result
}

func stringAnyMap(input map[string]string) map[string]any {
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make(map[string]any, len(input))
	for _, key := range keys {
		result[key] = input[key]
	}
	return result
}
