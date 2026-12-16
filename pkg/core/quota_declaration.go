package core

import (
	"fmt"
	"strconv"
)

// QuotaDeclaration is the explicit wire representation of a quota: the schema
// version and the unit declared for every field, plus the values themselves.
// Values are flattened into the same JSON object so quota consumers keep
// reading cpu/memory/... while schema_version and units make the unit explicit.
type QuotaDeclaration struct {
	SchemaVersion string            `json:"schema_version"`
	Units         map[string]string `json:"units"`
	Quota
}

// QuotaIssue is a field-level quota declaration problem. Field uses the JSON
// field path (schema_version, units.cpu, cpu, ...) so callers can return it
// directly as a field error.
type QuotaIssue struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

var quotaDeclarationFields = []string{
	QuotaFieldCPU,
	QuotaFieldMemory,
	QuotaFieldStorage,
	QuotaFieldVGPU,
	QuotaFieldVRAM,
	QuotaFieldGPU,
}

func isQuotaDeclarationField(field string) bool {
	for _, candidate := range quotaDeclarationFields {
		if field == candidate {
			return true
		}
	}
	return false
}

// NewQuotaDeclaration builds an explicit declaration for version with every
// field unit filled from the closed unit table. An unknown version is rejected
// rather than paired with guessed units.
func NewQuotaDeclaration(version QuotaSchemaVersion, quota Quota) (QuotaDeclaration, error) {
	if err := ValidateQuotaSchemaVersion(version); err != nil {
		return QuotaDeclaration{}, err
	}
	units := make(map[string]string, len(quotaDeclarationFields))
	for _, field := range quotaDeclarationFields {
		unit, err := QuotaUnit(version, field)
		if err != nil {
			return QuotaDeclaration{}, err
		}
		units[field] = unit
	}
	return QuotaDeclaration{
		SchemaVersion: strconv.Itoa(int(version)),
		Units:         units,
		Quota:         quota,
	}, nil
}

func quotaValueIssues(quota Quota) []QuotaIssue {
	var issues []QuotaIssue
	values := []struct {
		field string
		value int64
	}{
		{QuotaFieldCPU, quota.CPU},
		{QuotaFieldMemory, quota.Memory},
		{QuotaFieldStorage, quota.Storage},
		{QuotaFieldVGPU, quota.VGPU},
		{QuotaFieldVRAM, quota.VRAM},
		{QuotaFieldGPU, quota.GPU},
	}
	for _, item := range values {
		if item.value < 0 {
			issues = append(issues, QuotaIssue{Field: item.field, Reason: "quota must not be negative"})
		}
	}
	if quota.VGPU > 100 {
		issues = append(issues, QuotaIssue{Field: QuotaFieldVGPU, Reason: "vgpu must be between 1 and 100 percent when set"})
	}
	return issues
}

// ResolveQuotaDeclaration validates a declaration and returns its schema
// version plus the values converted to TENANT-011 storage units. Every problem
// is reported as a field-level issue; a missing schema version or a missing or
// mismatched unit is never defaulted. Zero keeps the "unlimited" meaning.
func ResolveQuotaDeclaration(decl QuotaDeclaration) (QuotaSchemaVersion, Quota, []QuotaIssue) {
	var issues []QuotaIssue
	version, err := ParseQuotaSchemaVersion(decl.SchemaVersion)
	if err != nil {
		issues = append(issues, QuotaIssue{
			Field:  "schema_version",
			Reason: "missing or unknown quota schema version; units are not defaulted",
		})
		if len(decl.Units) == 0 {
			for _, field := range quotaDeclarationFields {
				issues = append(issues, QuotaIssue{Field: "units." + field, Reason: "missing unit declaration and schema version"})
			}
		}
		issues = append(issues, quotaValueIssues(decl.Quota)...)
		return 0, Quota{}, issues
	}
	for field := range decl.Units {
		if !isQuotaDeclarationField(field) {
			issues = append(issues, QuotaIssue{Field: "units." + field, Reason: "unknown quota field"})
		}
	}
	for _, field := range quotaDeclarationFields {
		expected, unitErr := QuotaUnit(version, field)
		if unitErr != nil {
			issues = append(issues, QuotaIssue{Field: "units." + field, Reason: unitErr.Error()})
			continue
		}
		declared := decl.Units[field]
		if declared == "" {
			issues = append(issues, QuotaIssue{
				Field:  "units." + field,
				Reason: fmt.Sprintf("missing unit declaration (schema version %s requires %s)", decl.SchemaVersion, expected),
			})
			continue
		}
		if declared != expected {
			issues = append(issues, QuotaIssue{
				Field:  "units." + field,
				Reason: fmt.Sprintf("unit %q does not match schema version %s (%s)", declared, decl.SchemaVersion, expected),
			})
		}
	}
	issues = append(issues, quotaValueIssues(decl.Quota)...)
	if len(issues) > 0 {
		return version, Quota{}, issues
	}
	converted, convertErr := ConvertQuotaToTENANT011(version, decl.Quota)
	if convertErr != nil {
		// Validation passed, so only conversion-specific failures remain
		// (legacy VRAM is declared in decimal MB and cannot become MiB).
		return version, Quota{}, []QuotaIssue{{Field: QuotaFieldVRAM, Reason: convertErr.Error()}}
	}
	return version, converted, nil
}
