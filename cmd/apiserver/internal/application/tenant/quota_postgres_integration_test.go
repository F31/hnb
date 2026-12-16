package tenant

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/F31/hnb/pkg/core"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// TestPostgresQuotaSchemaVersionReadWrite exercises the real PostgreSQL read
// and write paths with rows that declare different quota unit schemas. It is
// deliberately skipped unless HNB_TEST_POSTGRES_DSN points at a database that
// has had the migrations (including 122_quota_schema_version) applied.
//
// Run with:
//
//	HNB_TEST_POSTGRES_DSN=postgresql://... go test ./cmd/apiserver/internal/application/tenant/ -run PostgresQuotaSchemaVersion -v
func TestPostgresQuotaSchemaVersionReadWrite(t *testing.T) {
	dsn := os.Getenv("HNB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("HNB_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	suffix := uuid.NewString()
	tenantID := "it-quota-" + suffix
	workspaceID := uuid.NewString()
	clusterID := uuid.NewString()
	legacyNamespaceID := "it-quota-ns-v1-" + suffix
	canonicalNamespaceID := "it-quota-ns-v2-" + suffix
	createdNamespaceID := "it-quota-ns-new-" + suffix
	legacyNamespaceName := "it-quota-name-v1-" + suffix
	canonicalNamespaceName := "it-quota-name-v2-" + suffix
	createdNamespaceName := "it-quota-name-new-" + suffix
	clusterName := "it-quota-target-" + suffix

	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM namespaces WHERE tenant_id=$1`, tenantID)
		_, _ = db.ExecContext(ctx, `DELETE FROM tenant_cluster_allocations WHERE tenant_id=$1`, tenantID)
		_, _ = db.ExecContext(ctx, `DELETE FROM runtime_targets WHERE id=$1`, clusterID)
		_, _ = db.ExecContext(ctx, `DELETE FROM workspaces WHERE id=$1`, workspaceID)
		_, _ = db.ExecContext(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
	})

	// Legacy (v1) rows: CPU cores, memory/storage Gi, vgpu percent, gpu cards.
	const tenantV1 = `{"cpu":4,"memory":8,"storage":16,"vgpu":50,"gpu":1}`
	const workspaceV1 = `{"cpu":2,"memory":4,"storage":8,"vgpu":25,"gpu":1}`
	const allocationV1 = `{"cpu":8,"memory":16,"storage":32,"vgpu":100,"gpu":2}`
	const legacyNamespaceV1 = `{"cpu":1,"memory":2,"storage":4,"vgpu":10}`
	// Canonical (v2) row: CPU millicores, memory/storage MiB.
	const canonicalNamespaceV2 = `{"cpu":1500,"memory":2048,"storage":4096,"vgpu":20,"gpu":1}`

	mustExec(t, db, ctx, `INSERT INTO tenants (id, name, display_name, quota, quota_schema_version) VALUES ($1,$2,$3,$4,1)`,
		tenantID, tenantID, tenantID, tenantV1)
	mustExec(t, db, ctx, `INSERT INTO workspaces (id, tenant_id, name, display_name, labels, quota, quota_schema_version) VALUES ($1,$2,'it-quota-ws','IT Quota','{}',$3,1)`,
		workspaceID, tenantID, workspaceV1)
	mustExec(t, db, ctx, `INSERT INTO runtime_targets (id, tenant_id, name, target_type) VALUES ($1,$2,$3,'kubernetes')`,
		clusterID, tenantID, clusterName)
	mustExec(t, db, ctx, `INSERT INTO tenant_cluster_allocations (tenant_id, cluster_id, quota, quota_schema_version, status, namespace_prefix, isolation_enabled) VALUES ($1,$2,$3,1,'active','it-quota',true)`,
		tenantID, clusterID, allocationV1)
	mustExec(t, db, ctx, `INSERT INTO namespaces (id, workspace_id, tenant_id, cluster_id, name, description, labels, quota, quota_schema_version, status) VALUES ($1,$2,$3,$4,$5,'legacy','{}',$6,1,'active')`,
		legacyNamespaceID, workspaceID, tenantID, clusterID, legacyNamespaceName, legacyNamespaceV1)
	mustExec(t, db, ctx, `INSERT INTO namespaces (id, workspace_id, tenant_id, cluster_id, name, description, labels, quota, quota_schema_version, status) VALUES ($1,$2,$3,$4,$5,'canonical','{}',$6,2,'active')`,
		canonicalNamespaceID, workspaceID, tenantID, clusterID, canonicalNamespaceName, canonicalNamespaceV2)

	repo := NewSQLRepository(db)
	service := NewService(repo)

	wantTenant := core.Quota{CPU: 4000, Memory: 8192, Storage: 16384, VGPU: 50, GPU: 1}
	wantWorkspace := core.Quota{CPU: 2000, Memory: 4096, Storage: 8192, VGPU: 25, GPU: 1}
	wantAllocation := core.Quota{CPU: 8000, Memory: 16384, Storage: 32768, VGPU: 100, GPU: 2}
	wantLegacyNamespace := core.Quota{CPU: 1000, Memory: 2048, Storage: 4096, VGPU: 10}
	wantCanonicalNamespace := core.Quota{CPU: 1500, Memory: 2048, Storage: 4096, VGPU: 20, GPU: 1}

	gotTenant, err := repo.GetTenantQuota(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "tenant quota", *gotTenant, wantTenant)
	gotViaService, err := service.GetTenantQuota(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "tenant quota via service", *gotViaService, wantTenant)

	tenant, err := repo.GetTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "tenant record", tenant.Quota, wantTenant)
	tenants, err := repo.ListTenants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	foundTenant := false
	for _, item := range tenants {
		if item.ID == tenantID {
			foundTenant = true
			assertQuotaEqual(t, "listed tenant", item.Quota, wantTenant)
		}
	}
	if !foundTenant {
		t.Fatal("tenant missing from ListTenants")
	}

	workspace, err := repo.GetWorkspace(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "workspace", workspace.Quota, wantWorkspace)
	workspaces, err := repo.ListWorkspaces(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	foundWorkspace := false
	for _, item := range workspaces {
		if item.ID == workspaceID {
			foundWorkspace = true
			assertQuotaEqual(t, "listed workspace", item.Quota, wantWorkspace)
		}
	}
	if !foundWorkspace {
		t.Fatal("workspace missing from ListWorkspaces")
	}
	gotWorkspace, err := repo.GetWorkspaceQuota(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "workspace quota", *gotWorkspace, wantWorkspace)

	allocations, err := repo.ListTenantClusterAllocations(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(allocations) != 1 {
		t.Fatalf("allocations = %d, want 1", len(allocations))
	}
	assertQuotaEqual(t, "allocation", allocations[0].Quota, wantAllocation)

	namespaces, err := repo.ListNamespaces(ctx, tenantID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]core.Quota{}
	for _, ns := range namespaces {
		byID[ns.ID] = ns.Quota
	}
	if len(byID) != 2 {
		t.Fatalf("namespaces = %d, want 2", len(byID))
	}
	assertQuotaEqual(t, "listed legacy namespace", byID[legacyNamespaceID], wantLegacyNamespace)
	assertQuotaEqual(t, "listed canonical namespace", byID[canonicalNamespaceID], wantCanonicalNamespace)
	legacyNS, err := repo.GetNamespace(ctx, tenantID, legacyNamespaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "legacy namespace", legacyNS.Quota, wantLegacyNamespace)
	canonicalNS, err := repo.GetNamespace(ctx, tenantID, canonicalNamespaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "canonical namespace", canonicalNS.Quota, wantCanonicalNamespace)

	// Used quota sums a v1 row and a v2 row in canonical units:
	// 1000 + 1500 + 5500 = 8000 millicores against a v1 allocation of 8 cores.
	fits, err := repo.NamespaceQuotaFitsAllocation(ctx, tenantID, clusterID, createdNamespaceID, core.Quota{CPU: 5500})
	if err != nil {
		t.Fatal(err)
	}
	if !fits {
		t.Fatal("mixed-version quota sum unexpectedly exceeded allocation")
	}
	fits, err = repo.NamespaceQuotaFitsAllocation(ctx, tenantID, clusterID, createdNamespaceID, core.Quota{CPU: 5501})
	if err != nil {
		t.Fatal(err)
	}
	if fits {
		t.Fatal("mixed-version quota sum did not exceed allocation")
	}

	// Writes must stamp canonical v2 and preserve the submitted canonical units.
	newTenantQuota := core.Quota{CPU: 6000, Memory: 4096, Storage: 8192, VGPU: 50, VRAM: 512, GPU: 1}
	if err := repo.UpdateTenantQuota(ctx, tenantID, newTenantQuota); err != nil {
		t.Fatal(err)
	}
	assertStoredQuota(t, db, ctx, "tenants", tenantID, newTenantQuota, canonicalQuotaSchemaVersion)

	newWorkspaceQuota := core.Quota{CPU: 4000, Memory: 8192, Storage: 16384}
	if err := repo.UpdateWorkspaceQuota(ctx, workspaceID, newWorkspaceQuota); err != nil {
		t.Fatal(err)
	}
	assertStoredQuota(t, db, ctx, "workspaces", workspaceID, newWorkspaceQuota, canonicalQuotaSchemaVersion)

	newAllocation := core.Quota{CPU: 8000, Memory: 16384, Storage: 32768, VGPU: 100, GPU: 2}
	if err := repo.UpsertTenantClusterAllocation(ctx, core.TenantClusterAllocation{
		TenantID: tenantID, ClusterID: clusterID, Quota: newAllocation, Status: "active",
		NamespacePrefix: "it-quota", IsolationEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	var allocationID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM tenant_cluster_allocations WHERE tenant_id=$1 AND cluster_id=$2`, tenantID, clusterID).Scan(&allocationID); err != nil {
		t.Fatal(err)
	}
	assertStoredQuota(t, db, ctx, "tenant_cluster_allocations", allocationID, newAllocation, canonicalQuotaSchemaVersion)

	createdQuota := core.Quota{CPU: 500, Memory: 1024, Storage: 2048}
	if err := repo.CreateNamespace(ctx, tenantID, core.Namespace{
		ID: createdNamespaceID, WorkspaceID: workspaceID, ClusterID: clusterID,
		Name: createdNamespaceName, Labels: map[string]string{"it-quota": "v2"},
		Quota: createdQuota, Status: "active",
	}); err != nil {
		t.Fatal(err)
	}
	assertStoredQuota(t, db, ctx, "namespaces", createdNamespaceID, createdQuota, canonicalQuotaSchemaVersion)

	updatedQuota := core.Quota{CPU: 750, Memory: 1536, Storage: 3072, VRAM: 256}
	if err := repo.UpdateNamespace(ctx, tenantID, core.Namespace{
		ID: createdNamespaceID, WorkspaceID: workspaceID, ClusterID: clusterID,
		Name: createdNamespaceName, Description: "updated",
		Labels: map[string]string{"it-quota": "v2"}, Quota: updatedQuota,
	}); err != nil {
		t.Fatal(err)
	}
	assertStoredQuota(t, db, ctx, "namespaces", createdNamespaceID, updatedQuota, canonicalQuotaSchemaVersion)
	readBack, err := repo.GetNamespace(ctx, tenantID, createdNamespaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "namespace read back", readBack.Quota, updatedQuota)

	// A negative quota never reaches the database, even at the repository layer.
	before := readStoredQuota(t, db, ctx, "tenants", tenantID)
	if err := repo.UpdateTenantQuota(ctx, tenantID, core.Quota{CPU: -1}); err == nil {
		t.Fatal("negative quota was accepted by the repository")
	}
	after := readStoredQuota(t, db, ctx, "tenants", tenantID)
	if after.Quota != before.Quota || after.Version != before.Version || string(after.Raw) != string(before.Raw) {
		t.Fatalf("negative quota changed stored row: before=%+v after=%+v", before, after)
	}

	// A JSON value that cannot be interpreted as core.Quota with a valid
	// version marker is refused, not defaulted. (JSONB itself rejects
	// syntactically invalid JSON, so the shape must be wrong instead.)
	mustExec(t, db, ctx, `UPDATE tenants SET quota=$2 WHERE id=$1`, tenantID, []byte(`{"cpu":"not-a-number"}`))
	if _, err := repo.GetTenantQuota(ctx, tenantID); err == nil {
		t.Fatal("malformed stored quota was silently accepted")
	}
	mustExec(t, db, ctx, `UPDATE tenants SET quota=$2 WHERE id=$1`, tenantID, before.Raw)
	restored, err := repo.GetTenantQuota(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	assertQuotaEqual(t, "restored tenant quota", *restored, newTenantQuota)
}

type storedQuotaRow struct {
	Quota   core.Quota
	Version int16
	Raw     []byte
}

func mustExec(t *testing.T, db *sql.DB, ctx context.Context, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func readStoredQuota(t *testing.T, db *sql.DB, ctx context.Context, table, id string) storedQuotaRow {
	t.Helper()
	query := fmt.Sprintf(`SELECT quota, quota_schema_version FROM %s WHERE id=$1`, table)
	var raw []byte
	var version int16
	if err := db.QueryRowContext(ctx, query, id).Scan(&raw, &version); err != nil {
		t.Fatalf("read stored quota from %s: %v", table, err)
	}
	var quota core.Quota
	if err := json.Unmarshal(raw, &quota); err != nil {
		t.Fatalf("stored quota in %s is not valid JSON: %v", table, err)
	}
	return storedQuotaRow{Quota: quota, Version: version, Raw: raw}
}

func assertStoredQuota(t *testing.T, db *sql.DB, ctx context.Context, table, id string, want core.Quota, wantVersion int16) {
	t.Helper()
	got := readStoredQuota(t, db, ctx, table, id)
	assertQuotaEqual(t, table+" stored quota", got.Quota, want)
	if got.Version != wantVersion {
		t.Fatalf("%s quota_schema_version = %d, want %d", table, got.Version, wantVersion)
	}
}

func assertQuotaEqual(t *testing.T, label string, got, want core.Quota) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %+v, want %+v", label, got, want)
	}
}
