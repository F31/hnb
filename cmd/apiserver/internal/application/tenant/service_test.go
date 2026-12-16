package tenant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/F31/hnb/pkg/core"
)

func TestSQLRepositoryCreateTenantCreatesDefaultWorkspaceAtomically(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	tenant := TenantRecord{
		ID: "tenant-a", Name: "tenant-a", DisplayName: "Tenant A",
		Status: "active", Quota: core.Quota{CPU: 4, Memory: 8}, CreatedAt: now, UpdatedAt: now,
	}
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO tenants`).
		WithArgs(tenant.ID, tenant.Name, tenant.DisplayName, tenant.Status, []byte(`{"cpu":4,"memory":8}`), int16(2), now, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO workspaces`).
		WithArgs(sqlmock.AnyArg(), tenant.ID, int16(2), now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := NewSQLRepository(db).CreateTenant(context.Background(), tenant); err != nil {
		t.Fatalf("CreateTenant: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepositoryCreateTenantRollsBackWhenWorkspaceFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now().UTC()
	tenant := TenantRecord{ID: "tenant-b", Name: "tenant-b", DisplayName: "Tenant B", Status: "active", CreatedAt: now, UpdatedAt: now}
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO tenants`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO workspaces`).WillReturnError(errors.New("workspace insert failed"))
	mock.ExpectRollback()

	if err := NewSQLRepository(db).CreateTenant(context.Background(), tenant); err == nil {
		t.Fatal("CreateTenant succeeded despite workspace failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMarshalCanonicalQuotaRejectsInvalidValues(t *testing.T) {
	for _, quota := range []core.Quota{{CPU: -1}, {VGPU: 101}, {VRAM: -1}} {
		if raw, err := marshalCanonicalQuota(quota); err == nil {
			t.Fatalf("invalid quota %+v marshalled to %s", quota, raw)
		}
	}
	if raw, err := marshalCanonicalQuota(core.Quota{CPU: 1500, Memory: 512}); err != nil || string(raw) != `{"cpu":1500,"memory":512}` {
		t.Fatalf("valid quota = %s, err=%v", raw, err)
	}
}

func TestDecodeStoredQuotaFailClosed(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		version int16
		want    core.Quota
		wantErr bool
	}{
		{"v1 legacy units converted", `{"cpu":4,"memory":8,"storage":16,"gpu":2}`, 1, core.Quota{CPU: 4000, Memory: 8192, Storage: 16384, GPU: 2}, false},
		{"v2 declared units passthrough", `{"cpu":1500,"memory":512}`, 2, core.Quota{CPU: 1500, Memory: 512}, false},
		{"empty quota is zero", ``, 2, core.Quota{}, false},
		{"unknown version rejected", `{}`, 3, core.Quota{}, true},
		{"zero version rejected", `{}`, 0, core.Quota{}, true},
		{"malformed json rejected", `{`, 2, core.Quota{}, true},
		{"v1 vram ambiguous rejected", `{"vram":1024}`, 1, core.Quota{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeStoredQuota([]byte(tc.raw), tc.version)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got quota %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestGetTenantQuotaInterpretsDeclaredVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"quota", "quota_schema_version"}).AddRow([]byte(`{"cpu":4,"memory":8}`), int16(1))
	mock.ExpectQuery(`SELECT quota, quota_schema_version FROM tenants`).WithArgs("tenant-a").WillReturnRows(rows)
	quota, err := NewSQLRepository(db).GetTenantQuota(context.Background(), "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if want := (core.Quota{CPU: 4000, Memory: 8192}); *quota != want {
		t.Fatalf("quota = %+v, want %+v", *quota, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetTenantQuotaRejectsUnknownStoredVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"quota", "quota_schema_version"}).AddRow([]byte(`{"cpu":4}`), int16(9))
	mock.ExpectQuery(`SELECT quota, quota_schema_version FROM tenants`).WithArgs("tenant-a").WillReturnRows(rows)
	if quota, err := NewSQLRepository(db).GetTenantQuota(context.Background(), "tenant-a"); err == nil {
		t.Fatalf("unknown version accepted: %+v", *quota)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateTenantQuotaStampsCanonicalVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectExec(`UPDATE tenants SET quota = \$2, quota_schema_version = \$3`).
		WithArgs("tenant-a", []byte(`{"cpu":1500,"memory":512}`), int16(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := NewSQLRepository(db).UpdateTenantQuota(context.Background(), "tenant-a", core.Quota{CPU: 1500, Memory: 512}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNamespaceQuotaFitsAllocationInterpretsDeclaredVersions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	allocRows := sqlmock.NewRows([]string{"quota", "quota_schema_version"}).AddRow([]byte(`{"cpu":8,"memory":16}`), int16(1))
	mock.ExpectQuery(`SELECT quota, quota_schema_version FROM tenant_cluster_allocations`).
		WithArgs("tenant-a", "cluster-a").WillReturnRows(allocRows)
	nsRows := sqlmock.NewRows([]string{"quota", "quota_schema_version"}).AddRow([]byte(`{"cpu":2,"memory":4}`), int16(1))
	mock.ExpectQuery(`SELECT quota, quota_schema_version FROM namespaces`).
		WithArgs("tenant-a", "cluster-a", "new-ns").WillReturnRows(nsRows)
	// Used = 2000m + 1000m = 3000m, 4096MiB + 1024MiB = 5120MiB; limit 8000m/16384MiB.
	fits, err := NewSQLRepository(db).NamespaceQuotaFitsAllocation(context.Background(), "tenant-a", "cluster-a", "new-ns", core.Quota{CPU: 1000, Memory: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if !fits {
		t.Fatal("legacy allocation and namespace were not compared in canonical units")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNamespaceQuotaFitsAllocationRejectsUnknownVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	allocRows := sqlmock.NewRows([]string{"quota", "quota_schema_version"}).AddRow([]byte(`{"cpu":8}`), int16(7))
	mock.ExpectQuery(`SELECT quota, quota_schema_version FROM tenant_cluster_allocations`).
		WithArgs("tenant-a", "cluster-a").WillReturnRows(allocRows)
	if fits, err := NewSQLRepository(db).NamespaceQuotaFitsAllocation(context.Background(), "tenant-a", "cluster-a", "new-ns", core.Quota{CPU: 1000}); err == nil || fits {
		t.Fatalf("unknown stored version accepted: fits=%v err=%v", fits, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
