// Package tenant holds Core's tenant migration set. It runs on every tenant database through
// tenants:migrate, never on the central database (ADR-0008 §5).
package tenant

import "go.laravel.com/db"

// All is Core's tenant migration list. Every name starts with a YYYY_MM_DD_HHMMSS timestamp,
// so schema versions compare as strings.
var All = []db.Migration{
	{Name: "2026_12_04_200000_create_users_table", Run: createUsersTable},
}

// Required is the newest tenant migration this code needs. A tenant whose schema is older
// is refused with a neutral error (ADR-0008 §5.3, AC-24.5).
const Required = "2026_12_04_200000_create_users_table"
