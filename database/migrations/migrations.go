package migrations

import "go.laravel.com/db"

// All is the central migration set. Tenant migrations live in database/migrations/tenant
// and are never registered here (ADR-0008 §5).
var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_04_100000_add_identity_kind_to_users_table", Run: addIdentityKindToUsersTable},
	{Name: "2026_12_04_100100_create_core_tenants_table", Run: createCoreTenantsTable},
	{Name: "2026_12_04_100200_create_core_db_clusters_table", Run: createCoreDBClustersTable},
	{Name: "2026_12_04_100300_create_core_tenant_databases_table", Run: createCoreTenantDatabasesTable},
	{Name: "2026_12_04_100400_create_core_tenant_migration_runs_table", Run: createCoreTenantMigrationRunsTable},
	{Name: "2026_12_04_100500_create_core_memberships_table", Run: createCoreMembershipsTable},
	{Name: "2026_12_05_100000_create_core_reserved_slugs_table", Run: createCoreReservedSlugsTable},
	{Name: "2026_12_05_100100_seed_core_reserved_slugs", Run: seedCoreReservedSlugs},
}
