package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreReservedSlugsTable(ctx context.Context) error {
	return schema.Create(ctx, "core_reserved_slugs", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Length(63).Unique()
		table.String("reason").Length(16)
		table.Timestamps()

		table.Check("core_reserved_slugs_slug_lower_check", "slug = lower(slug)")
		table.Check("core_reserved_slugs_reason_check", "reason in ('platform_host', 'future_feature', 'brand', 'abuse')")
	})
}
