package core

import (
	"errors"
	"math"
	"testing"
)

func TestParseQuotaSchemaVersionRequiresDeclaredVersion(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want QuotaSchemaVersion
	}{
		{"1", QuotaSchemaVersionLegacy},
		{"2", QuotaSchemaVersionTENANT011},
	} {
		got, err := ParseQuotaSchemaVersion(test.raw)
		if err != nil {
			t.Fatalf("ParseQuotaSchemaVersion(%q): %v", test.raw, err)
		}
		if got != test.want {
			t.Fatalf("ParseQuotaSchemaVersion(%q) = %d, want %d", test.raw, got, test.want)
		}
	}
	for _, raw := range []string{"", "  ", "0", "3", "1.0", "v1", "legacy", "2 "} {
		if _, err := ParseQuotaSchemaVersion(raw); !errors.Is(err, ErrUnknownQuotaSchemaVersion) {
			t.Fatalf("ParseQuotaSchemaVersion(%q) error = %v, want ErrUnknownQuotaSchemaVersion", raw, err)
		}
	}
}

func TestQuotaUnitsDeclareDistinctLegacyAndTenant011Units(t *testing.T) {
	legacy, err := QuotaUnit(QuotaSchemaVersionLegacy, QuotaFieldCPU)
	if err != nil || legacy != "cores" {
		t.Fatalf("legacy cpu unit = %q err=%v", legacy, err)
	}
	for field, want := range map[string]string{
		QuotaFieldCPU: "cores", QuotaFieldMemory: "Gi", QuotaFieldStorage: "Gi",
		QuotaFieldVGPU: "percent", QuotaFieldVRAM: "MB", QuotaFieldGPU: "cards",
	} {
		got, err := QuotaUnit(QuotaSchemaVersionLegacy, field)
		if err != nil || got != want {
			t.Fatalf("legacy %s unit = %q err=%v, want %q", field, got, err, want)
		}
	}
	for field, want := range map[string]string{
		QuotaFieldCPU: "millicores", QuotaFieldMemory: "MiB", QuotaFieldStorage: "MiB",
		QuotaFieldVGPU: "percent", QuotaFieldVRAM: "MiB", QuotaFieldGPU: "cards",
	} {
		got, err := QuotaUnit(QuotaSchemaVersionTENANT011, field)
		if err != nil || got != want {
			t.Fatalf("tenant-011 %s unit = %q err=%v, want %q", field, got, err, want)
		}
	}
	if _, err := QuotaUnit(QuotaSchemaVersion(3), QuotaFieldCPU); !errors.Is(err, ErrUnknownQuotaSchemaVersion) {
		t.Fatalf("unknown schema version error = %v", err)
	}
	if _, err := QuotaUnit(QuotaSchemaVersionTENANT011, "disk"); !errors.Is(err, ErrInvalidQuotaValue) {
		t.Fatalf("unknown quota field error = %v", err)
	}
}

func TestValidateQuotaRejectsNegativeAndOutOfRangeVGPU(t *testing.T) {
	if err := ValidateQuota(QuotaSchemaVersionTENANT011, Quota{}); err != nil {
		t.Fatalf("all-zero quota must be legal (0 = unlimited): %v", err)
	}
	if err := ValidateQuota(QuotaSchemaVersionTENANT011, Quota{CPU: 1000, VGPU: 100}); err != nil {
		t.Fatalf("boundary VGPU 100 must be legal: %v", err)
	}
	for _, quota := range []Quota{
		{CPU: -1}, {Memory: -1}, {Storage: -1}, {VGPU: -1}, {VRAM: -1}, {GPU: -1},
		{VGPU: 101},
	} {
		if err := ValidateQuota(QuotaSchemaVersionTENANT011, quota); !errors.Is(err, ErrInvalidQuotaValue) {
			t.Fatalf("ValidateQuota(%+v) error = %v, want ErrInvalidQuotaValue", quota, err)
		}
	}
	if err := ValidateQuota(QuotaSchemaVersion(0), Quota{}); !errors.Is(err, ErrUnknownQuotaSchemaVersion) {
		t.Fatalf("missing schema version error = %v", err)
	}
}

func TestConvertLegacyQuotaToTenant011IsExplicitAndReversible(t *testing.T) {
	legacy := Quota{CPU: 4, Memory: 8, Storage: 16, VGPU: 50, GPU: 2}
	converted, err := ConvertLegacyQuotaToTENANT011(legacy)
	if err != nil {
		t.Fatalf("ConvertLegacyQuotaToTENANT011: %v", err)
	}
	want := Quota{CPU: 4000, Memory: 8192, Storage: 16384, VGPU: 50, GPU: 2}
	if converted != want {
		t.Fatalf("converted = %+v, want %+v", converted, want)
	}
	back, err := ConvertTENANT011QuotaToLegacy(converted)
	if err != nil {
		t.Fatalf("ConvertTENANT011QuotaToLegacy: %v", err)
	}
	if back != legacy {
		t.Fatalf("round-trip = %+v, want %+v", back, legacy)
	}
	if zero, err := ConvertLegacyQuotaToTENANT011(Quota{}); err != nil || zero != (Quota{}) {
		t.Fatalf("zero quota conversion = %+v err=%v", zero, err)
	}
}

func TestConvertQuotaToTENANT011InterpretsByDeclaredVersion(t *testing.T) {
	if err := ValidateQuotaSchemaVersion(QuotaSchemaVersionLegacy); err != nil {
		t.Fatalf("legacy version rejected: %v", err)
	}
	if err := ValidateQuotaSchemaVersion(QuotaSchemaVersionTENANT011); err != nil {
		t.Fatalf("TENANT-011 version rejected: %v", err)
	}
	for _, unknown := range []QuotaSchemaVersion{0, 3, -1, 99} {
		if err := ValidateQuotaSchemaVersion(unknown); !errors.Is(err, ErrUnknownQuotaSchemaVersion) {
			t.Fatalf("version %d: err = %v, want ErrUnknownQuotaSchemaVersion", unknown, err)
		}
	}

	legacy := Quota{CPU: 4, Memory: 8, Storage: 16, VGPU: 50, GPU: 2}
	converted, err := ConvertQuotaToTENANT011(QuotaSchemaVersionLegacy, legacy)
	if err != nil {
		t.Fatalf("convert legacy: %v", err)
	}
	if converted != (Quota{CPU: 4000, Memory: 8192, Storage: 16384, VGPU: 50, GPU: 2}) {
		t.Fatalf("legacy conversion = %+v", converted)
	}

	// Version 2 is already in the internal units: it must pass through
	// unchanged rather than being multiplied a second time.
	v2 := Quota{CPU: 1500, Memory: 512, Storage: 4096, VGPU: 25, VRAM: 1024, GPU: 1}
	same, err := ConvertQuotaToTENANT011(QuotaSchemaVersionTENANT011, v2)
	if err != nil || same != v2 {
		t.Fatalf("v2 passthrough = %+v, %v", same, err)
	}

	if _, err := ConvertQuotaToTENANT011(QuotaSchemaVersion(0), legacy); !errors.Is(err, ErrUnknownQuotaSchemaVersion) {
		t.Fatalf("unknown version err = %v", err)
	}
	if _, err := ConvertQuotaToTENANT011(QuotaSchemaVersionTENANT011, Quota{CPU: -1}); !errors.Is(err, ErrInvalidQuotaValue) {
		t.Fatalf("invalid v2 err = %v", err)
	}
	if _, err := ConvertQuotaToTENANT011(QuotaSchemaVersionLegacy, Quota{VRAM: 1024}); !errors.Is(err, ErrQuotaUnitNotConvertible) {
		t.Fatalf("legacy vram err = %v", err)
	}
}

func TestConvertLegacyQuotaRefusesAmbiguousOrLossyValues(t *testing.T) {
	// Legacy VRAM is documented as "MB" while TENANT-011 requires MiB: no
	// silent decimal/binary conversion is allowed.
	if _, err := ConvertLegacyQuotaToTENANT011(Quota{VRAM: 1024}); !errors.Is(err, ErrQuotaUnitNotConvertible) {
		t.Fatalf("legacy VRAM conversion error = %v, want ErrQuotaUnitNotConvertible", err)
	}
	// Reverse conversion must reject values that are not exactly representable.
	for _, quota := range []Quota{
		{CPU: 1500}, {Memory: 512}, {Storage: 2048 + 1}, {VRAM: 1024},
	} {
		if _, err := ConvertTENANT011QuotaToLegacy(quota); !errors.Is(err, ErrQuotaUnitNotConvertible) {
			t.Fatalf("ConvertTENANT011QuotaToLegacy(%+v) error = %v, want ErrQuotaUnitNotConvertible", quota, err)
		}
	}
	if _, err := ConvertLegacyQuotaToTENANT011(Quota{CPU: -1}); !errors.Is(err, ErrInvalidQuotaValue) {
		t.Fatalf("negative conversion error = %v", err)
	}
	if _, err := ConvertLegacyQuotaToTENANT011(Quota{CPU: math.MaxInt64/1000 + 1}); !errors.Is(err, ErrQuotaValueOverflow) {
		t.Fatalf("overflow conversion error = %v", err)
	}
}
