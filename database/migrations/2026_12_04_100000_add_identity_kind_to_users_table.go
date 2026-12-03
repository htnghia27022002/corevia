package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Central users are operators and staff; end users live in each tenant's database (D-6, BR-10).
func addIdentityKindToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("kind").Length(16).Default("staff")
		table.Timestamp("deactivated_at").Nullable()

		table.DropUnique("users_email_unique")
		table.Unique("kind", "email").Name("users_kind_email_unique")
		table.Check("users_kind_check", "kind in ('operator', 'staff')")
	})
}
