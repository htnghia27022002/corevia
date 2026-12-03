package tenant

import (
	"context"

	"go.laravel.com/schema"
)

// The tenant users table holds end users and keeps the central table's columns (D-6).
func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
		table.String("kind").Length(16).Default("end_user")
		table.Timestamp("deactivated_at").Nullable()

		table.Check("users_kind_check", "kind = 'end_user'")
	})
}
