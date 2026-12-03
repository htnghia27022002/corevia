package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreTenantMigrationRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "core_tenant_migration_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").References("core_tenants").RestrictOnDelete()
		table.String("release").Nullable()
		table.String("from_version").Nullable()
		table.String("to_version").Nullable()
		table.String("failed_migration").Nullable()
		table.String("status").Length(16)
		table.Text("error").Nullable()
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()

		table.Index("tenant_id", "started_at")
		table.Check("core_tenant_migration_runs_status_check", "status in ('running', 'succeeded', 'failed')")
	})
}
