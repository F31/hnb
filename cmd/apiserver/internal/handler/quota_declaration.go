package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/core"
	"github.com/F31/hnb/pkg/tenantlabels"
)

// canonicalQuotaDeclaration echoes a quota using the TENANT-011 closed unit
// table. The version is a registered constant, so construction cannot fail.
func canonicalQuotaDeclaration(quota core.Quota) core.QuotaDeclaration {
	decl, err := core.NewQuotaDeclaration(core.QuotaSchemaVersionTENANT011, quota)
	if err != nil {
		panic(err)
	}
	return decl
}

func writeQuotaIssues(w http.ResponseWriter, issues []core.QuotaIssue) {
	fields := make([]response.FieldError, 0, len(issues))
	for _, issue := range issues {
		fields = append(fields, response.FieldError{Field: issue.Field, Reason: issue.Reason})
	}
	response.ValidationFailed(w, fields)
}

// decodeStrictJSON decodes exactly one JSON object and rejects unknown fields
// and trailing documents.
func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		response.BadRequest(w, "invalid body")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		response.BadRequest(w, "only one JSON object is allowed")
		return false
	}
	return true
}

// decodeQuotaDeclaration is the fail-closed boundary for endpoints whose body
// is a quota declaration itself (GET/PUT quota). Missing schema version,
// missing or mismatched units, negative values and out-of-range VGPU are
// returned as field-level validation errors. Zero keeps the "unlimited"
// meaning and never becomes "not allowed".
func decodeQuotaDeclaration(w http.ResponseWriter, r *http.Request) (core.Quota, core.QuotaDeclaration, bool) {
	var decl core.QuotaDeclaration
	if !decodeStrictJSON(w, r, &decl) {
		return core.Quota{}, core.QuotaDeclaration{}, false
	}
	_, quota, issues := core.ResolveQuotaDeclaration(decl)
	if len(issues) > 0 {
		writeQuotaIssues(w, issues)
		return core.Quota{}, core.QuotaDeclaration{}, false
	}
	return quota, canonicalQuotaDeclaration(quota), true
}

// resolveOptionalQuota handles endpoints where the quota is one field of a
// larger request. An absent quota means no client numbers were supplied and
// resolves to the canonical zero quota (unlimited); a present declaration is
// always resolved fail-closed, never defaulted.
func resolveOptionalQuota(w http.ResponseWriter, decl *core.QuotaDeclaration) (core.Quota, bool) {
	if decl == nil {
		return core.Quota{}, true
	}
	_, quota, issues := core.ResolveQuotaDeclaration(*decl)
	if len(issues) > 0 {
		writeQuotaIssues(w, issues)
		return core.Quota{}, false
	}
	return quota, true
}

// resolveNamespaceQuotaProfile wires the closed tenantlabels catalog into the
// apiserver namespace write path. A declared quota_profile must name a catalog
// entry and the declared quota (already converted to TENANT-011 units by
// resolveOptionalQuota) must fit the profile's requests.cpu/requests.memory
// limits. There is no implicit default: a missing declaration leaves the
// library check unapplied and does not mutate labels. A conflicting existing
// hnb.cloud/quota-profile label fails closed instead of being rewritten.
//
// This is a platform-side write guard, not an admission controller: it runs
// before the repository write, but neither Kyverno/OPA nor a live cluster has
// verified it. CheckCoreQuotaWithinProfile stays in handler code because the
// repository must remain a pure storage layer and pkg/network must stay a
// cluster-isolation path; both remain gate-locked as unwired consumers.
func resolveNamespaceQuotaProfile(w http.ResponseWriter, declaredProfile string, existingLabels map[string]string, quota core.Quota, quotaProvided bool) (map[string]string, bool) {
	labels := make(map[string]string, len(existingLabels)+1)
	for key, value := range existingLabels {
		labels[key] = value
	}
	declared := strings.TrimSpace(declaredProfile)
	// A profile already stored on the namespace is an explicit persisted
	// declaration, not an implicit default. Reuse it when the client sends a
	// quota without repeating the profile, but never invent one from scratch.
	effective := declared
	if effective == "" {
		effective = labels[tenantlabels.LabelQuotaProfile]
	}
	if effective == "" {
		if quotaProvided {
			response.ValidationFailed(w, []response.FieldError{{
				Field:  "quota_profile",
				Reason: "quota_profile is required when a namespace quota is provided",
			}})
			return nil, false
		}
		return labels, true
	}
	if _, err := tenantlabels.ResolveQuotaProfile(effective); err != nil {
		response.ValidationFailed(w, []response.FieldError{{
			Field:  "quota_profile",
			Reason: err.Error(),
		}})
		return nil, false
	}
	merged := labels
	if declared != "" {
		var err error
		merged, err = tenantlabels.WithQuotaProfile(labels, declared)
		if err != nil {
			response.ValidationFailed(w, []response.FieldError{{
				Field:  "quota_profile",
				Reason: err.Error(),
			}})
			return nil, false
		}
	}
	// Assigning a profile to a namespace that had none, or supplying numbers,
	// both need the unit-explicit check: a first assignment is checked against
	// the stored quota so a small profile cannot be put on an oversized
	// namespace. A declared profile that conflicts with an already-stored one
	// was rejected by WithQuotaProfile above — profiles are immutable because
	// the rendered ResourceQuota has no update path.
	if declared != "" || quotaProvided {
		if err := tenantlabels.CheckCoreQuotaWithinProfile(effective, quota.CPU, quota.Memory); err != nil {
			field := "quota_profile"
			if strings.Contains(err.Error(), core.QuotaFieldCPU) {
				field = "cpu"
			} else if strings.Contains(err.Error(), core.QuotaFieldMemory) {
				field = "memory"
			}
			response.ValidationFailed(w, []response.FieldError{{
				Field:  field,
				Reason: err.Error(),
			}})
			return nil, false
		}
	}
	return merged, true
}
