package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreTenantDatabasesTable(ctx context.Context) error {
	return schema.Create(ctx, "core_tenant_databases", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Unique().References("core_tenants").RestrictOnDelete()
		table.ForeignID("cluster_id").References("core_db_clusters").RestrictOnDelete()
		table.String("database").Length(63)
		table.String("role").Length(63)
		table.String("secret_ref")
		table.String("status").Length(16).Default("creating")
		table.String("schema_version").Nullable()
		table.String("schema_status").Length(16).Default("behind")
		table.Text("schema_error").Nullable()
		table.Timestamp("migrated_at").Nullable()
		table.Timestamps()

		// Two tenants can never point at the same database (AC-21.7, BR-13)...
		table.Unique("cluster_id", "database")
		table.Check("core_tenant_databases_status_check", "status in ('creating', 'ready', 'restoring', 'dropping', 'dropped')")
		table.Check("core_tenant_databases_schema_status_check", "schema_status in ('current', 'behind', 'failed')")
	})
}
