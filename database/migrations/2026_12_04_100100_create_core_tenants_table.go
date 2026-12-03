package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreTenantsTable(ctx context.Context) error {
	return schema.Create(ctx, "core_tenants", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Length(63).Unique()
		table.String("name")
		table.String("status").Length(32).Default("provisioning")
		table.String("status_reason").Nullable()
		table.Boolean("is_house").Default(false)
		table.String("rollout_cohort").Length(16).Default("rest")
		table.Timestamps()

		table.Check("core_tenants_status_check", "status in ('pending_verification', 'pending_approval', 'pending_payment', 'provisioning', 'trial', 'active', 'past_due', 'suspended', 'cancelled', 'purged')")
		table.Check("core_tenants_rollout_cohort_check", "rollout_cohort in ('canary', 'rest')")
	})
}
