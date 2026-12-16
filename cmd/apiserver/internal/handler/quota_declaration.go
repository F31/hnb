package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/core"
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
