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
		WithArgs(tenant.ID, tenant.Name, tenant.DisplayName, tenant.Status, []byte(`{"cpu":4,"memory":8}`), now, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO workspaces`).
		WithArgs(sqlmock.AnyArg(), tenant.ID, now).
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
