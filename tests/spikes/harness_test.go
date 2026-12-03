// Package spikes_test holds the F-001a verification spikes (architecture.md §11, D-14).
// Each test proves or refutes one framework behaviour that the tenancy design relies on.
// They are promoted into feature tests or deleted before review.
package spikes_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"app/tests"
)

type probe struct {
	ID        int64     `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (probe) TableName() string { return "spike_probes" }

var probeMigrations = []db.Migration{
	{Name: "2026_12_04_900000_create_spike_probes_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "spike_probes", func(table *schema.Blueprint) {
			table.ID()
			table.String("slug").Unique()
			table.String("name")
			table.Timestamps()
		})
	}},
}

func newClient(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return tests.New(t, with...)
}

func currentDatabase(t testing.TB, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatalf("current_database: %v", err)
	}

	return name
}

// databaseURL returns the application's DATABASE_URL with its path replaced by name.
func databaseURL(t testing.TB, ctx context.Context, name string) string {
	t.Helper()

	u, err := url.Parse(config.From(ctx).Database.URL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	u.Path = "/" + name

	return u.String()
}

func adminPool(t testing.TB, ctx context.Context) *db.DB {
	t.Helper()

	admin, err := db.Open(db.Config{URL: databaseURL(t, ctx, "postgres"), MaxConnections: 2}, postgres.Driver)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	return admin
}

// freshDatabase drops and recreates a database named after the central test database plus suffix,
// so parallel test binaries never share one.
func freshDatabase(t testing.TB, ctx context.Context, suffix string) string {
	t.Helper()

	name := currentDatabase(t, ctx) + "_" + suffix
	admin := adminPool(t, ctx)
	bg := admin.Context(context.Background())

	if _, err := db.Exec(bg, fmt.Sprintf(`drop database if exists %q with (force)`, name)); err != nil {
		t.Fatalf("drop %s: %v", name, err)
	}
	if _, err := db.Exec(bg, fmt.Sprintf(`create database %q`, name)); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}

	return name
}

func dropDatabase(t testing.TB, ctx context.Context, name string) {
	t.Helper()

	admin, err := db.Open(db.Config{URL: databaseURL(t, ctx, "postgres"), MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Errorf("open admin pool: %v", err)
		return
	}
	defer admin.Close()

	if _, err := db.Exec(admin.Context(context.Background()), fmt.Sprintf(`drop database if exists %q with (force)`, name)); err != nil {
		t.Errorf("drop %s: %v", name, err)
	}
}

func openPool(t testing.TB, ctx context.Context, name string, cfg db.Config) *db.DB {
	t.Helper()

	cfg.URL = databaseURL(t, ctx, name)
	pool, err := db.Open(cfg, postgres.Driver)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	t.Cleanup(func() { pool.Close() })

	return pool
}

// tenantDatabase creates, migrates and opens a spike tenant database, dropped at cleanup.
func tenantDatabase(t testing.TB, ctx context.Context, suffix string, cfg db.Config) *db.DB {
	t.Helper()

	name := freshDatabase(t, ctx, suffix)
	t.Cleanup(func() { dropDatabase(t, ctx, name) })

	pool := openPool(t, ctx, name, cfg)
	if _, err := (db.Migrator{DB: pool, Migrations: probeMigrations}).Migrate(ctx); err != nil {
		t.Fatalf("migrate %s: %v", name, err)
	}

	return pool
}

func count(t testing.TB, ctx context.Context, table string) int {
	t.Helper()

	n, err := db.Table(table).Count(ctx)
	if err != nil {
		t.Fatalf("count %s: %v", table, err)
	}

	return n
}
