package commands

import (
	"context"

	"go.laravel.com/console"

	"app/models"
	"app/services"
)

// TenantsMigrateStatus lists every tenant database with its schema version and rollout state
// (AC-24.3). It exits with status 3 when any is behind or failed, for the post-deploy check.
type TenantsMigrateStatus struct{}

func (*TenantsMigrateStatus) Name() string { return "tenants:migrate-status" }

func (*TenantsMigrateStatus) Description() string {
	return "Show the schema version of every tenant database"
}

func (*TenantsMigrateStatus) Run(ctx context.Context, c *console.Console) error {
	targets, err := tenantDatabases(ctx)
	if err != nil {
		return err
	}
	newest := newestMigration(services.From(ctx).TenantMigrations)

	rows := make([][]string, len(targets))
	pending := 0
	for i, target := range targets {
		state := schemaState(target.Database, newest)
		if state != models.SchemaCurrent {
			pending++
		}
		rows[i] = []string{tenantID(target), target.Tenant.Slug, versionOf(target.Database.SchemaVersion), string(state)}
	}
	c.Table([]string{"Tenant", "Slug", "Version", "Status"}, rows)

	if pending > 0 {
		c.Errorf("%d of %d tenant databases are behind or failed.", pending, len(targets))
		return console.Exit(3)
	}

	return nil
}
