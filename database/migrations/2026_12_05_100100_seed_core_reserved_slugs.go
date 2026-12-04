package migrations

import (
	"context"
	"strings"

	"go.laravel.com/db"
)

// reservedSlugs is the starting reserved list (F-002 BR-7). Later words are added by new
// migrations, never by editing this one.
var reservedSlugs = map[string][]string{
	"platform_host": {"admin", "app", "api", "www"},
	"brand":         {"corevia"},
	"abuse":         {"root", "system", "internal", "staging", "dev", "test"},
	"future_feature": {
		"ingest", "signup", "login", "auth", "sso", "account", "accounts", "billing", "pay", "checkout",
		"mail", "email", "smtp", "imap", "pop", "mx", "ftp", "support", "help", "status", "docs", "blog",
		"cdn", "static", "assets", "media", "files", "console", "dashboard",
	},
}

func seedCoreReservedSlugs(ctx context.Context) error {
	var rows []string
	var args []any
	for _, reason := range []string{"platform_host", "brand", "abuse", "future_feature"} {
		for _, slug := range reservedSlugs[reason] {
			rows = append(rows, "(?, ?, now(), now())")
			args = append(args, slug, reason)
		}
	}

	_, err := db.Exec(ctx, "insert into core_reserved_slugs (slug, reason, created_at, updated_at) values "+
		strings.Join(rows, ", ")+" on conflict (slug) do nothing", args...)

	return err
}
