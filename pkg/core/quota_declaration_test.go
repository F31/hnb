package core

import "testing"

func TestNewQuotaDeclarationFillsClosedUnitTable(t *testing.T) {
	decl, err := NewQuotaDeclaration(QuotaSchemaVersionTENANT011, Quota{CPU: 4000, Memory: 8192})
	if err != nil {
		t.Fatal(err)
	}
	if decl.SchemaVersion != "2" {
		t.Fatalf("schema_version = %q", decl.SchemaVersion)
	}
	want := map[string]string{
		"cpu": "millicores", "memory": "MiB", "storage": "MiB",
		"vgpu": "percent", "vram": "MiB", "gpu": "cards",
	}
	if len(decl.Units) != len(want) {
		t.Fatalf("units = %v", decl.Units)
	}
	for field, unit := range want {
		if decl.Units[field] != unit {
			t.Fatalf("units[%s] = %q, want %q", field, decl.Units[field], unit)
		}
	}
	if decl.CPU != 4000 || decl.Memory != 8192 {
		t.Fatalf("values lost: %+v", decl.Quota)
	}
	if _, err := NewQuotaDeclaration(QuotaSchemaVersion(0), Quota{}); err == nil {
		t.Fatal("unknown version accepted")
	}
}

func TestResolveQuotaDeclarationRejectsMissingVersionOrUnits(t *testing.T) {
	valid := func() QuotaDeclaration {
		decl, err := NewQuotaDeclaration(QuotaSchemaVersionTENANT011, Quota{CPU: 4000})
		if err != nil {
			t.Fatal(err)
		}
		return decl
	}
	cases := []struct {
		name  string
		edit  func(*QuotaDeclaration)
		field string
	}{
		{"missing version", func(d *QuotaDeclaration) { d.SchemaVersion = "" }, "schema_version"},
		{"unknown version", func(d *QuotaDeclaration) { d.SchemaVersion = "3" }, "schema_version"},
		{"missing units map", func(d *QuotaDeclaration) { d.Units = nil }, "units.cpu"},
		{"missing one unit", func(d *QuotaDeclaration) { delete(d.Units, "memory") }, "units.memory"},
		{"empty one unit", func(d *QuotaDeclaration) { d.Units["storage"] = "" }, "units.storage"},
		{"mismatched unit", func(d *QuotaDeclaration) { d.Units["cpu"] = "cores" }, "units.cpu"},
		{"unknown unit field", func(d *QuotaDeclaration) { d.Units["disk"] = "Gi" }, "units.disk"},
		{"negative value", func(d *QuotaDeclaration) { d.Memory = -1 }, "memory"},
		{"vgpu out of range", func(d *QuotaDeclaration) { d.VGPU = 101 }, "vgpu"},
		{"legacy vram ambiguous", func(d *QuotaDeclaration) {
			legacy, err := NewQuotaDeclaration(QuotaSchemaVersionLegacy, Quota{VRAM: 1024})
			if err != nil {
				t.Fatal(err)
			}
			*d = legacy
		}, "vram"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decl := valid()
			tc.edit(&decl)
			_, converted, issues := ResolveQuotaDeclaration(decl)
			if converted != (Quota{}) {
				t.Fatalf("converted quota returned despite issues: %+v", converted)
			}
			found := false
			for _, issue := range issues {
				if issue.Field == tc.field {
					found = true
				}
			}
			if !found {
				t.Fatalf("issues %+v do not mention %s", issues, tc.field)
			}
		})
	}
}

func TestResolveQuotaDeclarationConvertsByDeclaredVersion(t *testing.T) {
	legacy, err := NewQuotaDeclaration(QuotaSchemaVersionLegacy, Quota{CPU: 4, Memory: 8, Storage: 16, VGPU: 50, GPU: 2})
	if err != nil {
		t.Fatal(err)
	}
	version, converted, issues := ResolveQuotaDeclaration(legacy)
	if len(issues) != 0 {
		t.Fatalf("legacy issues: %+v", issues)
	}
	if version != QuotaSchemaVersionLegacy {
		t.Fatalf("version = %d", version)
	}
	want := Quota{CPU: 4000, Memory: 8192, Storage: 16384, VGPU: 50, GPU: 2}
	if converted != want {
		t.Fatalf("converted = %+v, want %+v", converted, want)
	}

	v2, err := NewQuotaDeclaration(QuotaSchemaVersionTENANT011, Quota{CPU: 1500, Memory: 512})
	if err != nil {
		t.Fatal(err)
	}
	version, converted, issues = ResolveQuotaDeclaration(v2)
	if len(issues) != 0 || version != QuotaSchemaVersionTENANT011 || converted != (Quota{CPU: 1500, Memory: 512}) {
		t.Fatalf("v2 resolve = version %d quota %+v issues %+v", version, converted, issues)
	}

	// Zero is legal and stays zero (unlimited), never "not allowed".
	zero, err := NewQuotaDeclaration(QuotaSchemaVersionTENANT011, Quota{})
	if err != nil {
		t.Fatal(err)
	}
	if _, converted, issues := ResolveQuotaDeclaration(zero); len(issues) != 0 || converted != (Quota{}) {
		t.Fatalf("zero resolve = %+v issues %+v", converted, issues)
	}
}
