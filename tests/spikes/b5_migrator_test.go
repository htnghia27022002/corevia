package spikes_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// B5 (T-2): db.Migrator on a pool opened with db.Open.
func TestB5MigratorRunsATenantSetOnAnOpenedPool(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	centralMigrations := count(t, ctx, "migrations")

	name := freshDatabase(t, ctx, "b5")
	t.Cleanup(func() { dropDatabase(t, ctx, name) })
	pool := openPool(t, ctx, name, db.Config{MaxConnections: 3})
	tenant := pool.Context(context.Background())
	admin := adminPool(t, ctx).Context(context.Background())

	var advisoryLocks int64
	errBoom := errors.New("boom")
	set := []db.Migration{
		{Name: "2026_12_04_000001_create_alpha", Run: func(ctx context.Context) error {
			n, err := db.SelectOne[int64](admin, "select count(*) from pg_locks where locktype = 'advisory' and database = (select oid from pg_database where datname = ?)", name)
			advisoryLocks = n
			if err != nil {
				return err
			}
			return schema.Create(ctx, "alpha", func(table *schema.Blueprint) { table.ID(); table.String("slug") })
		}},
		{Name: "2026_12_04_000002_index_alpha_concurrently", NoTransaction: true, Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, "create index concurrently if not exists alpha_slug_index on alpha (slug)")
			return err
		}},
		{Name: "2026_12_04_000003_create_beta_then_fail", Run: func(ctx context.Context) error {
			if err := schema.Create(ctx, "beta", func(table *schema.Blueprint) { table.ID() }); err != nil {
				return err
			}
			return errBoom
		}},
		{Name: "2026_12_04_000004_create_gamma", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "gamma", func(table *schema.Blueprint) { table.ID() })
		}},
	}

	var started []string
	ran, err := db.Migrator{DB: pool, Migrations: set, Starting: func(name string) { started = append(started, name) }}.Migrate(ctx)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Migrate error = %v, want the failing migration's error", err)
	}
	t.Logf("Migrate on failure: ran=%d err=%q", ran, err)
	if want := []string{set[0].Name, set[1].Name, set[2].Name}; !slices.Equal(started, want) {
		t.Errorf("Starting saw %v, want %v", started, want)
	}
	if advisoryLocks == 0 {
		t.Error("no advisory lock held on the tenant database while migrating")
	}
	for table, want := range map[string]bool{"alpha": true, "beta": false, "gamma": false, "migrations": true} {
		if has, _ := schema.HasTable(tenant, table); has != want {
			t.Errorf("tenant HasTable(%s) = %v, want %v", table, has, want)
		}
	}
	if has, _ := schema.HasIndex(tenant, "alpha", "alpha_slug_index"); !has {
		t.Error("NoTransaction migration did not build the concurrent index")
	}
	if n := count(t, tenant, "migrations"); n != 2 {
		t.Errorf("tenant migrations rows = %d, want 2", n)
	}
	if n := count(t, ctx, "migrations"); n != centralMigrations {
		t.Errorf("central migrations rows changed: %d -> %d", centralMigrations, n)
	}

	status, err := db.Migrator{DB: pool, Migrations: set[1:]}.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	byName := map[string]db.MigrationStatus{}
	for _, s := range status {
		byName[s.Name] = s
	}
	if s := byName[set[0].Name]; s.Registered || s.Batch == 0 {
		t.Errorf("removed but applied migration: %+v, want Registered=false and a batch", s)
	}
	if s := byName[set[2].Name]; !s.Registered || s.Batch != 0 {
		t.Errorf("failed migration: %+v, want pending", s)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := (db.Migrator{DB: tx, Migrations: set}).Migrate(ctx); err == nil {
		t.Error("Migrate on a transaction succeeded, want an error")
	}
}

func TestB5ConcurrentMigratorsApplyEachMigrationOnce(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()

	name := freshDatabase(t, ctx, "b5c")
	t.Cleanup(func() { dropDatabase(t, ctx, name) })

	var mu sync.Mutex
	runs := 0
	set := []db.Migration{{Name: "2026_12_04_000001_slow", Run: func(ctx context.Context) error {
		mu.Lock()
		runs++
		mu.Unlock()
		_, err := db.Exec(ctx, "select pg_sleep(0.3)")
		return err
	}}}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		pool := openPool(t, ctx, name, db.Config{MaxConnections: 2})
		wg.Go(func() { _, errs[i] = (db.Migrator{DB: pool, Migrations: set}).Migrate(ctx) })
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatalf("concurrent Migrate: %v", err)
	}
	if runs != 1 {
		t.Errorf("migration ran %d times, want 1", runs)
	}
}
