package core

import (
	"errors"
	"fmt"
	"math"
)

// QuotaSchemaVersion identifies the units in which a persisted Quota row is
// written. TENANT-011 requires every quota field to declare its unit and
// requires stored data to carry a schema-version marker so a row written
// under old units is never silently interpreted under new units.
type QuotaSchemaVersion int

const (
	// QuotaSchemaVersionLegacy is version 1: the historic API units documented
	// in docs/api-quota-system.md (CPU cores, Memory/Storage Gi, VGPU percent,
	// VRAM MB, GPU cards). Every pre-122 row and pre-122 writer is version 1.
	QuotaSchemaVersionLegacy QuotaSchemaVersion = 1

	// QuotaSchemaVersionTENANT011 is version 2: the explicit internal storage
	// units required by TENANT-011 (CPU millicores where 1000m = 1 core,
	// Memory/Storage/VRAM MiB, GPU whole cards, VGPU 1-100 percent).
	QuotaSchemaVersionTENANT011 QuotaSchemaVersion = 2
)

// Quota field names shared by the schema unit table.
const (
	QuotaFieldCPU     = "cpu"
	QuotaFieldMemory  = "memory"
	QuotaFieldStorage = "storage"
	QuotaFieldVGPU    = "vgpu"
	QuotaFieldVRAM    = "vram"
	QuotaFieldGPU     = "gpu"
)

var (
	// ErrUnknownQuotaSchemaVersion is returned when a quota row or request
	// carries no version or a version outside the closed set {1, 2}. There is
	// no implicit default: a missing declaration is rejected.
	ErrUnknownQuotaSchemaVersion = errors.New("core: unknown quota schema version")
	// ErrQuotaUnitNotConvertible is returned when a conversion would require
	// guessing a unit (for example legacy decimal MB vs TENANT-011 MiB) or
	// when a value is not exactly representable in the target unit.
	ErrQuotaUnitNotConvertible = errors.New("core: quota unit is not convertible without evidence")
	// ErrInvalidQuotaValue is returned for negative values or a VGPU value
	// outside the TENANT-011 percent range. Zero keeps the "unlimited" meaning.
	ErrInvalidQuotaValue = errors.New("core: invalid quota value")
	// ErrQuotaValueOverflow is returned when a conversion would overflow int64.
	ErrQuotaValueOverflow = errors.New("core: quota conversion overflow")
)

// ParseQuotaSchemaVersion parses the declared schema version. Only the exact
// decimal strings "1" and "2" are accepted; an empty, padded or unknown value
// fails closed instead of being given a default unit.
func ParseQuotaSchemaVersion(raw string) (QuotaSchemaVersion, error) {
	switch raw {
	case "1":
		return QuotaSchemaVersionLegacy, nil
	case "2":
		return QuotaSchemaVersionTENANT011, nil
	default:
		return 0, fmt.Errorf("%w: %q", ErrUnknownQuotaSchemaVersion, raw)
	}
}

// QuotaUnit returns the unit declared for one quota field under a schema
// version. Both the version and the field are closed sets: anything else is
// rejected rather than guessing a unit.
func QuotaUnit(version QuotaSchemaVersion, field string) (string, error) {
	units := map[QuotaSchemaVersion]map[string]string{
		QuotaSchemaVersionLegacy: {
			QuotaFieldCPU:     "cores",
			QuotaFieldMemory:  "Gi",
			QuotaFieldStorage: "Gi",
			QuotaFieldVGPU:    "percent",
			QuotaFieldVRAM:    "MB",
			QuotaFieldGPU:     "cards",
		},
		QuotaSchemaVersionTENANT011: {
			QuotaFieldCPU:     "millicores",
			QuotaFieldMemory:  "MiB",
			QuotaFieldStorage: "MiB",
			QuotaFieldVGPU:    "percent",
			QuotaFieldVRAM:    "MiB",
			QuotaFieldGPU:     "cards",
		},
	}
	table, ok := units[version]
	if !ok {
		return "", fmt.Errorf("%w: %d", ErrUnknownQuotaSchemaVersion, int(version))
	}
	unit, ok := table[field]
	if !ok {
		return "", fmt.Errorf("%w: unknown quota field %q", ErrInvalidQuotaValue, field)
	}
	return unit, nil
}

// ValidateQuotaSchemaVersion reports whether version is one of the declared
// schema versions. A zero or unknown version is rejected rather than given an
// implicit default unit.
func ValidateQuotaSchemaVersion(version QuotaSchemaVersion) error {
	if version != QuotaSchemaVersionLegacy && version != QuotaSchemaVersionTENANT011 {
		return fmt.Errorf("%w: %d", ErrUnknownQuotaSchemaVersion, int(version))
	}
	return nil
}

// ValidateQuota checks a quota value against TENANT-011 semantics: no field
// may be negative, VGPU must stay in 1..100 when set, and zero keeps the
// "unlimited" meaning (never "not allowed"). The schema version must be one
// of the declared versions.
func ValidateQuota(version QuotaSchemaVersion, quota Quota) error {
	if err := ValidateQuotaSchemaVersion(version); err != nil {
		return err
	}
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
			return fmt.Errorf("%w: %s=%d is negative", ErrInvalidQuotaValue, item.field, item.value)
		}
	}
	if quota.VGPU > 100 {
		return fmt.Errorf("%w: vgpu=%d exceeds 100 percent", ErrInvalidQuotaValue, quota.VGPU)
	}
	return nil
}

func checkedQuotaMul(field string, value, factor int64) (int64, error) {
	if value > math.MaxInt64/factor {
		return 0, fmt.Errorf("%w: %s=%d * %d", ErrQuotaValueOverflow, field, value, factor)
	}
	return value * factor, nil
}

// ConvertQuotaToTENANT011 interprets a quota written under a declared schema
// version and returns it in TENANT-011 storage units. Version 2 is already in
// those units; version 1 is converted with the explicit mapping above. An
// unknown version fails closed, and a legacy value that cannot be converted
// without guessing (non-zero VRAM) is rejected.
func ConvertQuotaToTENANT011(version QuotaSchemaVersion, quota Quota) (Quota, error) {
	switch version {
	case QuotaSchemaVersionTENANT011:
		if err := ValidateQuota(version, quota); err != nil {
			return Quota{}, err
		}
		return quota, nil
	case QuotaSchemaVersionLegacy:
		return ConvertLegacyQuotaToTENANT011(quota)
	default:
		return Quota{}, fmt.Errorf("%w: %d", ErrUnknownQuotaSchemaVersion, int(version))
	}
}

// ConvertLegacyQuotaToTENANT011 converts a schema version 1 quota into the
// explicit TENANT-011 storage units. The mapping is explicit: CPU cores ->
// millicores (x1000), Memory/Storage Gi -> MiB (x1024), GPU cards and VGPU
// percent unchanged. Legacy VRAM is documented as "MB" while TENANT-011 fixes
// MiB; decimal MB vs binary MiB cannot be converted without evidence, so a
// non-zero legacy VRAM fails closed instead of being guessed.
func ConvertLegacyQuotaToTENANT011(legacy Quota) (Quota, error) {
	if err := ValidateQuota(QuotaSchemaVersionLegacy, legacy); err != nil {
		return Quota{}, err
	}
	if legacy.VRAM != 0 {
		return Quota{}, fmt.Errorf("%w: legacy vram is declared in MB and TENANT-011 requires MiB", ErrQuotaUnitNotConvertible)
	}
	cpu, err := checkedQuotaMul(QuotaFieldCPU, legacy.CPU, 1000)
	if err != nil {
		return Quota{}, err
	}
	memory, err := checkedQuotaMul(QuotaFieldMemory, legacy.Memory, 1024)
	if err != nil {
		return Quota{}, err
	}
	storage, err := checkedQuotaMul(QuotaFieldStorage, legacy.Storage, 1024)
	if err != nil {
		return Quota{}, err
	}
	converted := Quota{
		CPU:     cpu,
		Memory:  memory,
		Storage: storage,
		VGPU:    legacy.VGPU,
		VRAM:    0,
		GPU:     legacy.GPU,
	}
	if err := ValidateQuota(QuotaSchemaVersionTENANT011, converted); err != nil {
		return Quota{}, err
	}
	return converted, nil
}

// ConvertTENANT011QuotaToLegacy converts a schema version 2 quota back into
// the legacy display/API units without guessing: a value that is not exactly
// representable (CPU not divisible by 1000, Memory/Storage not divisible by
// 1024) or a non-zero VRAM (MiB -> legacy MB ambiguity) is rejected. This
// keeps the conversion explicitly reversible for exactly representable values.
func ConvertTENANT011QuotaToLegacy(quota Quota) (Quota, error) {
	if err := ValidateQuota(QuotaSchemaVersionTENANT011, quota); err != nil {
		return Quota{}, err
	}
	if quota.VRAM != 0 {
		return Quota{}, fmt.Errorf("%w: TENANT-011 vram is MiB and legacy api declares MB", ErrQuotaUnitNotConvertible)
	}
	if quota.CPU%1000 != 0 {
		return Quota{}, fmt.Errorf("%w: cpu=%d millicores is not a whole number of cores", ErrQuotaUnitNotConvertible, quota.CPU)
	}
	if quota.Memory%1024 != 0 {
		return Quota{}, fmt.Errorf("%w: memory=%d MiB is not a whole number of Gi", ErrQuotaUnitNotConvertible, quota.Memory)
	}
	if quota.Storage%1024 != 0 {
		return Quota{}, fmt.Errorf("%w: storage=%d MiB is not a whole number of Gi", ErrQuotaUnitNotConvertible, quota.Storage)
	}
	legacy := Quota{
		CPU:     quota.CPU / 1000,
		Memory:  quota.Memory / 1024,
		Storage: quota.Storage / 1024,
		VGPU:    quota.VGPU,
		VRAM:    0,
		GPU:     quota.GPU,
	}
	if err := ValidateQuota(QuotaSchemaVersionLegacy, legacy); err != nil {
		return Quota{}, err
	}
	return legacy, nil
}
