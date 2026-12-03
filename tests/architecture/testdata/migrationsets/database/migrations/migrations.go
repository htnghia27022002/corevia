package migrations

import "go.laravel.com/db"

// A central list that registers a migration whose file sits in the tenant directory.
var All = []db.Migration{
	{Name: "2026_01_01_000001_create_widgets", Run: createWidgets},
}
