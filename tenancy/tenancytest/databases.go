package tenancytest

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"app/tenancy/tenancytest/fixture"
)

// databaseSet is a test binary's four tenant test databases. RefreshDatabase locks the
// central copy per binary, so the databases named after it belong to this binary alone.
type databaseSet struct {
	once  sync.Once
	names []string
	pools []*db.DB
	err   error
}

var sets sync.Map

func acquireSet(t testing.TB, ctx context.Context, central string, production []db.Migration) *databaseSet {
	t.Helper()

	value, _ := sets.LoadOrStore(central, &databaseSet{})
	set := value.(*databaseSet)
	set.once.Do(func() {
		set.err = set.build(ctx, central, slices.Concat(production, fixture.Migrations))
	})
	if set.err != nil {
		t.Fatalf("tenancytest: preparing the tenant test databases: %v", set.err)
	}

	return set
}

// build creates and migrates the databases. Like RefreshDatabase's copies they persist between
// runs, and are rebuilt when they hold a migration the set no longer registers. Rows a crashed
// committed test left behind are truncated.
func (set *databaseSet) build(ctx context.Context, central string, migrations []db.Migration) error {
	admin, err := openDatabase(ctx, "postgres", 1)
	if err != nil {
		return err
	}
	defer admin.Close()

	for i := 1; i <= maxTenants; i++ {
		name := fmt.Sprintf("%s_t%d", central, i)
		pool, err := prepare(ctx, admin, name, migrations)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if problems := isolationProblems(pool.Context(ctx)); len(problems) > 0 {
			return fmt.Errorf("%s: %s", name, strings.Join(problems, "; "))
		}
		set.names = append(set.names, name)
		set.pools = append(set.pools, pool)
	}

	return nil
}

func prepare(ctx context.Context, admin *db.DB, name string, migrations []db.Migration) (*db.DB, error) {
	if err := createDatabase(ctx, admin, name, false); err != nil {
		return nil, err
	}
	pool, err := openDatabase(ctx, name, 2)
	if err != nil {
		return nil, err
	}

	statuses, err := db.Migrator{DB: pool, Migrations: migrations}.Status(ctx)
	if err != nil {
		pool.Close()
		return nil, err
	}
	if slices.ContainsFunc(statuses, func(s db.MigrationStatus) bool { return s.Batch > 0 && !s.Registered }) {
		pool.Close()
		if err := createDatabase(ctx, admin, name, true); err != nil {
			return nil, err
		}
		if pool, err = openDatabase(ctx, name, 2); err != nil {
			return nil, err
		}
	}

	if _, err := (db.Migrator{DB: pool, Migrations: migrations}).Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := truncate(pool.Context(ctx)); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}

// ScratchDatabases creates n empty databases for tests that need real, unmigrated databases,
// such as tenant schema rollouts. They are dropped at cleanup.
func ScratchDatabases(t testing.TB, client *laraveltest.Client, n int) []string {
	t.Helper()

	ctx := client.Context()
	admin, err := openDatabase(ctx, "postgres", 1)
	if err != nil {
		t.Fatalf("tenancytest: %v", err)
	}
	defer admin.Close()

	central := currentDatabase(t, ctx)
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("%s_s%d", central, i+1)
		if err := createDatabase(ctx, admin, names[i], true); err != nil {
			t.Fatalf("tenancytest: creating %s: %v", names[i], err)
		}
		t.Cleanup(func() { dropDatabase(t, ctx, names[i]) })
	}

	return names
}

func dropDatabase(t testing.TB, ctx context.Context, name string) {
	admin, err := openDatabase(ctx, "postgres", 1)
	if err != nil {
		t.Errorf("tenancytest: %v", err)
		return
	}
	defer admin.Close()

	if _, err := db.Exec(admin.Context(context.Background()), fmt.Sprintf(`drop database if exists %q with (force)`, name)); err != nil {
		t.Errorf("tenancytest: dropping %s: %v", name, err)
	}
}

// createDatabase creates name unless it exists. With fresh, it drops an existing one first.
func createDatabase(ctx context.Context, admin *db.DB, name string, fresh bool) error {
	bg := admin.Context(context.Background())
	if fresh {
		if _, err := db.Exec(bg, fmt.Sprintf(`drop database if exists %q with (force)`, name)); err != nil {
			return err
		}
	}

	exists, err := db.SelectOne[bool](bg, "select exists (select 1 from pg_database where datname = ?)", name)
	if err != nil || exists {
		return err
	}
	_, err = db.Exec(bg, fmt.Sprintf(`create database %q`, name))

	return err
}

// openDatabase opens the database name on the central test database's server and credentials.
func openDatabase(ctx context.Context, name string, connections int) (*db.DB, error) {
	u, err := url.Parse(config.From(ctx).Database.URL)
	if err != nil {
		return nil, fmt.Errorf("parsing the database URL: %w", err)
	}
	u.Path = "/" + name

	pool, err := db.Open(db.Config{URL: u.String(), MaxConnections: connections, StatementSavepoints: true}, postgres.Driver)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", name, err)
	}

	return pool, nil
}

func parseURL(t testing.TB, ctx context.Context) *url.URL {
	t.Helper()

	u, err := url.Parse(config.From(ctx).Database.URL)
	if err != nil {
		t.Fatalf("tenancytest: parsing the database URL: %v", err)
	}

	return u
}

// truncate empties every table of the database bound to ctx except its migration history.
func truncate(ctx context.Context) error {
	tables, err := schema.Tables(ctx)
	if err != nil {
		return err
	}

	var names []string
	for _, table := range tables {
		if table.Name != "migrations" {
			names = append(names, fmt.Sprintf("%q", table.Name))
		}
	}
	if len(names) == 0 {
		return nil
	}
	_, err = db.Exec(ctx, "truncate table "+strings.Join(names, ", ")+" restart identity cascade")

	return err
}
