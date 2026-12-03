package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreMembershipsTable(ctx context.Context) error {
	return schema.Create(ctx, "core_memberships", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").References("core_tenants").RestrictOnDelete()
		table.ForeignID("user_id").References("users").RestrictOnDelete()
		table.String("role").Length(16)
		table.String("status").Length(16).Default("invited")
		table.BigInteger("invited_by").Nullable()
		table.Timestamp("joined_at").Nullable()
		table.Timestamps()

		table.Unique("tenant_id", "user_id")
		table.Index("user_id")
		table.Check("core_memberships_role_check", "role in ('owner', 'admin')")
		table.Check("core_memberships_status_check", "status in ('invited', 'active', 'deactivated')")
	})
}
