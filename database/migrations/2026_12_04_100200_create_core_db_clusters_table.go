package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreDBClustersTable(ctx context.Context) error {
	return schema.Create(ctx, "core_db_clusters", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("host")
		table.Integer("port")
		table.String("pooler_host").Nullable()
		table.Integer("pooler_port").Nullable()
		table.String("options").Default("")
		table.Boolean("accepting_new").Default(true)
		table.Integer("max_databases").Default(500)
		table.Timestamps()
	})
}
