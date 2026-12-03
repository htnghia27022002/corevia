package feature_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// AC-21.1
func TestNewTenantCreatesAnActiveRegistryEntry(t *testing.T) {
	client := tests.New(t)

	tenant := tenancytest.NewTenant(t, client)

	if tenant.ID == 0 || tenant.Slug == "" || tenant.Status != models.Active || tenant.IsHouse {
		t.Errorf("tenant = %+v, want an active, non-house entry with an ID and a slug", tenant)
	}
	client.AssertDatabaseHas("core_tenants", db.Values{"id": tenant.ID, "slug": tenant.Slug, "status": "active"})
}

// AC-21.2
func TestTwoTenantsHaveDifferentIDsAndSlugs(t *testing.T) {
	client := tests.New(t)

	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	if a.ID == b.ID || a.Slug == b.Slug {
		t.Errorf("A = %d %q, B = %d %q", a.ID, a.Slug, b.ID, b.Slug)
	}
}

// AC-21.3
func TestNewTenantCanBeTheHouseTenant(t *testing.T) {
	client := tests.New(t)

	house := tenancytest.NewTenant(t, client, tenancytest.House)

	if !house.IsHouse {
		t.Error("the tenant is not marked as the house tenant")
	}
	client.AssertDatabaseHas("core_tenants", db.Values{"id": house.ID, "is_house": true})
}

// AC-21.5
func TestNoTenantCreatedForTestsEqualsNone(t *testing.T) {
	client := tests.New(t)

	for _, tenant := range []models.Tenant{
		tenancytest.NewTenant(t, client),
		tenancytest.NewTenant(t, client, tenancytest.House),
		tenancytest.NewTenant(t, client, tenancytest.WithoutDatabase),
	} {
		if tenancy.ID(tenant.ID) == tenancy.None {
			t.Errorf("tenant %q has the ID None", tenant.Slug)
		}
	}
}

// AC-21.6
func TestANewTenantHasAnEmptyDatabaseAtTheCurrentSchema(t *testing.T) {
	client := tests.New(t)
	set := services.From(client.Context()).TenantMigrations
	newest := slices.MaxFunc(set, func(a, b db.Migration) int { return strings.Compare(a.Name, b.Name) }).Name

	tenant := tenancytest.NewTenant(t, client)

	client.AssertDatabaseHas("core_tenant_databases", db.Values{
		"tenant_id": tenant.ID, "status": "ready", "schema_version": newest, "schema_status": "current",
	})
	ctx := tenancytest.Context(t, client, tenant)
	applied, err := db.Select[string](ctx, "select migration from migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range set {
		if !slices.Contains(applied, m.Name) {
			t.Errorf("tenant database lacks migration %s", m.Name)
		}
	}
	for _, table := range []string{"users", fixture.Table} {
		if n, err := db.Table(table).Count(ctx); err != nil || n != 0 {
			t.Errorf("%s: %d rows, %v; want 0", table, n, err)
		}
	}
}

// AC-21.7
func TestTwoTenantsPointToTwoDatabases(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	rowA, rowB := databaseRow(t, client.Context(), a), databaseRow(t, client.Context(), b)
	if rowA.Database == rowB.Database {
		t.Errorf("A and B both point to %s", rowA.Database)
	}
	for tenant, row := range map[*models.Tenant]models.TenantDatabase{&a: rowA, &b: rowB} {
		if got := currentDatabase(t, tenancytest.Context(t, client, *tenant)); got != row.Database {
			t.Errorf("tenant %q runs on %s, its registry row says %s", tenant.Slug, got, row.Database)
		}
	}
}

// AC-4.6
func TestTheSelfCheckFailsWhenTwoTenantsShareADatabase(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	honest := services.From(client.Context()).TenantPools
	services.From(client.Context()).TenantPools = sharedSource{honest, a.ID}

	failures := record(t, func(t testing.TB) { tenancytest.SelfCheck(t, client) })

	if !containsAll(failures, a.Slug, b.Slug) {
		t.Errorf("self-check failures %q do not name both tenants", failures)
	}
}

// AC-4.6
func TestTheSelfCheckFailsWhenATenantDatabaseHasCentralTables(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	err := schema.Create(tenancytest.Context(t, client, a), "core_tenants", func(table *schema.Blueprint) { table.ID() })
	if err != nil {
		t.Fatal(err)
	}

	failures := record(t, func(t testing.TB) { tenancytest.SelfCheck(t, client) })

	if !containsAll(failures, "core_tenants", a.Slug) {
		t.Errorf("self-check failures %q do not name the central table and the tenant", failures)
	}
}

func TestAPassingSelfCheckReportsNothing(t *testing.T) {
	client := tests.New(t)
	tenancytest.NewTenant(t, client)
	tenancytest.NewTenant(t, client, tenancytest.House)

	if failures := record(t, func(t testing.TB) { tenancytest.SelfCheck(t, client) }); len(failures) != 0 {
		t.Errorf("self-check failed: %q", failures)
	}
}

// C-4
func TestAFifthTenantWithADatabaseFailsTheTest(t *testing.T) {
	client := tests.New(t)
	for range 4 {
		tenancytest.NewTenant(t, client)
	}
	tenancytest.NewTenant(t, client, tenancytest.WithoutDatabase)

	failures := record(t, func(t testing.TB) { tenancytest.NewTenant(t, client) })

	if !containsAll(failures, "at most 4") {
		t.Errorf("fifth tenant: failures %q", failures)
	}
}

func TestTenantOptionsReachTheRegistryGates(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	for _, tc := range []struct {
		name   string
		option tenancytest.Option
		want   error
	}{
		{"unreachable", tenancytest.Unreachable, tenancy.ErrUnavailable},
		{"behind", tenancytest.Behind, tenancy.ErrSchemaBehind},
		{"without a database", tenancytest.WithoutDatabase, tenancy.ErrNoTenantDatabase},
		{"purged", tenancytest.WithStatus(models.Purged), tenancy.ErrUnknownTenant},
		{"provisioning", tenancytest.WithStatus(models.Provisioning), tenancy.ErrUnknownTenant},
		{"suspended", tenancytest.WithStatus(models.Suspended), nil},
	} {
		tenant := tenancytest.NewTenant(t, client, tc.option)
		err := tenancy.Run(ctx, tenancy.ID(tenant.ID), func(context.Context) error { return nil })
		if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s: Run = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestTenantTestTransactionsRollBackAfterEachTest(t *testing.T) {
	var database string
	t.Run("writes", func(t *testing.T) {
		client := tests.New(t)
		tenant := tenancytest.NewTenant(t, client)
		ctx := tenancytest.Context(t, client, tenant)
		database = currentDatabase(t, ctx)
		if err := model.Create(ctx, &fixture.Probe{Slug: "rolled-back", Name: "tx"}); err != nil {
			t.Fatal(err)
		}
		if n := committedProbes(t, client.Context(), database); n != 0 {
			t.Errorf("%d probes visible outside the tenant test transaction, want 0", n)
		}
	})

	client := tests.New(t)
	if n := committedProbes(t, client.Context(), database); n != 0 {
		t.Errorf("%d probes left after the test, want 0", n)
	}
}

func TestCommittedModeUsesRealPoolsAndTruncatesAtCleanup(t *testing.T) {
	var database string
	t.Run("writes", func(t *testing.T) {
		client := tests.New(t)
		tenancytest.Committed(t, client)
		tenant := tenancytest.NewTenant(t, client)
		ctx := tenancytest.Context(t, client, tenant)
		database = currentDatabase(t, ctx)

		if db.From(ctx).InTransaction() {
			t.Error("committed mode bound a transaction")
		}
		if err := model.Create(ctx, &fixture.Probe{Slug: "committed", Name: "committed"}); err != nil {
			t.Fatal(err)
		}
		if n := committedProbes(t, client.Context(), database); n != 1 {
			t.Errorf("%d committed probes, want 1", n)
		}
	})

	client := tests.New(t)
	if n := committedProbes(t, client.Context(), database); n != 0 {
		t.Errorf("%d probes left after the committed test, want 0", n)
	}
}

func TestScratchDatabasesAreEmptyAndDroppedAtCleanup(t *testing.T) {
	var names []string
	t.Run("uses", func(t *testing.T) {
		client := tests.New(t)
		names = tenancytest.ScratchDatabases(t, client, 2)

		if len(names) != 2 || names[0] == names[1] {
			t.Fatalf("names = %v", names)
		}
		for _, name := range names {
			pool := open(t, client.Context(), name)
			tables, err := schema.Tables(pool.Context(context.Background()))
			if err != nil || len(tables) != 0 {
				t.Errorf("%s: %d tables, %v; want an empty database", name, len(tables), err)
			}
			pool.Close()
		}
	})

	client := tests.New(t)
	left, err := db.Select[string](client.Context(), "select datname from pg_database where datname in (?)", db.In(names))
	if err != nil || len(left) != 0 {
		t.Errorf("scratch databases left after the test: %v, %v", left, err)
	}
}

// sharedSource leases one tenant's database for every tenant, like a broken pool registry.
type sharedSource struct {
	pools.Source
	everyone int64
}

func (s sharedSource) Acquire(ctx context.Context, _ int64) (pools.Lease, error) {
	return s.Source.Acquire(ctx, s.everyone)
}

func databaseRow(t *testing.T, ctx context.Context, tenant models.Tenant) models.TenantDatabase {
	t.Helper()

	row, err := model.Query[models.TenantDatabase]().WhereEq("tenant_id", tenant.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return row
}

func currentDatabase(t *testing.T, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatal(err)
	}

	return name
}

func open(t *testing.T, ctx context.Context, database string) *db.DB {
	t.Helper()

	url := config.From(ctx).Database.URL
	url = url[:strings.LastIndex(url, "/")+1] + database
	pool, err := db.Open(db.Config{URL: url, MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}

	return pool
}

func committedProbes(t *testing.T, ctx context.Context, database string) int {
	t.Helper()

	pool := open(t, ctx, database)
	defer pool.Close()
	n, err := db.Table(fixture.Table).Count(pool.Context(context.Background()))
	if err != nil {
		t.Fatal(err)
	}

	return n
}

// record runs check with a testing.TB that records failures instead of failing t.
func record(t *testing.T, check func(t testing.TB)) []string {
	t.Helper()

	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		check(r)
	}()
	<-done

	return r.failures
}

type recorder struct {
	testing.TB
	mu       sync.Mutex
	failures []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) Error(args ...any) { r.Errorf("%s", fmt.Sprint(args...)) }

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtime.Goexit()
}

func (r *recorder) Fatal(args ...any) {
	r.Error(args...)
	runtime.Goexit()
}

func (r *recorder) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.failures) > 0
}

func containsAll(failures []string, words ...string) bool {
	text := strings.Join(failures, "\n")
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}

	return len(failures) > 0
}

// DV-1: after-commit work, such as a queue push, runs inside a tenant test transaction.
func TestAfterCommitWorkRunsInATenantTestTransaction(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)

	ran := false
	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		return db.Transaction(ctx, func(ctx context.Context) error {
			return db.AfterCommit(ctx, func(context.Context) error { ran = true; return nil })
		})
	})

	if err != nil || !ran {
		t.Errorf("after-commit work ran %v, err %v", ran, err)
	}
}

// DV-2: concurrent units on one test tenant share its transaction and take turns.
func TestConcurrentUnitsShareATenantTestTransaction(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Go(func() {
			errs <- tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
				return db.Transaction(ctx, func(ctx context.Context) error {
					return model.Create(ctx, &fixture.Probe{Slug: fmt.Sprintf("concurrent-%d", i), Name: "concurrent"})
				})
			})
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 20 {
		t.Errorf("A has %d probes, want 20", n)
	}
}

// probeResource is the fixture's probes with every HTTP check.
func probeResource() tenancytest.Resource {
	return tenancytest.Resource{
		Table:      "isolation_probes",
		Create:     fixture.CreateProbe,
		Index:      "/_fixture/t/{tenant}/probes",
		Show:       "/_fixture/t/{tenant}/probes/{id}",
		Update:     "/_fixture/t/{tenant}/probes/{id}",
		Destroy:    "/_fixture/t/{tenant}/probes/{id}",
		UpdateBody: fixture.ProbeChanges{Name: "changed by the other tenant"},
	}
}

// AC-19.1
func TestAssertIsolatedPassesForAnIsolatedResource(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, probeResource(), tenancytest.Between(a, b))
	})

	if len(failures) > 0 {
		t.Errorf("AssertIsolated failed for an isolated resource:\n%s", strings.Join(failures, "\n"))
	}
	for _, tenant := range []models.Tenant{a, b} {
		if n := probeCount(t, tenancytest.Context(t, client, tenant)); n != 2 {
			t.Errorf("tenant %q has %d probes, want 2 (its own record and the raw write)", tenant.Slug, n)
		}
	}
}

// AC-19.2
func TestAssertIsolatedNamesTheLeakingAction(t *testing.T) {
	client := tests.New(t, fixture.Option)
	leaky := probeResource()
	leaky.Show = "/_fixture/t/{tenant}/leaky-probes/{id}"

	failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, leaky)
	})

	if !containsAll(failures, "show of tenant") || len(failures) != 1 {
		t.Errorf("failures = %q, want exactly one, naming the show action", failures)
	}
}

// AC-19.3
func TestAssertIsolatedNamesBothTenantsWhenTheyShareADatabase(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	ctx := client.Context()
	honest := services.From(ctx).TenantPools
	services.From(ctx).TenantPools = sharedSource{honest, a.ID}

	failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, probeResource(), tenancytest.Between(a, b))
	})

	if !containsAll(failures, "share the database", a.Slug, b.Slug) {
		t.Errorf("failures = %q, want them to name A (%s) and B (%s) sharing a database", failures, a.Slug, b.Slug)
	}
}

// AC-19.4
func TestAssertIsolatedDatabaseOnlyForm(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	users := tenancytest.Resource{Table: "users", Create: createEndUser}

	if failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, users, tenancytest.Between(a, b))
	}); len(failures) > 0 {
		t.Errorf("database-only form failed for users:\n%s", strings.Join(failures, "\n"))
	}

	// A write that lands in A whichever tenant it is called in...
	inA := tenancytest.Context(t, client, a)
	crossWriting := tenancytest.Resource{Table: "users", Create: func(context.Context) (int64, error) { return createEndUser(inA) }}
	failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, crossWriting, tenancytest.Between(a, b))
	})
	if !containsAll(failures, "raw write in tenant "+fmt.Sprintf("%q", b.Slug)) {
		t.Errorf("failures = %q, want the injected cross-write named", failures)
	}
}

var endUsers atomic.Int64

func createEndUser(ctx context.Context) (int64, error) {
	user := models.User{
		Kind: models.EndUser, Name: "End user", Password: "not-a-real-hash",
		Email: fmt.Sprintf("end-user-%d@example.com", endUsers.Add(1)),
	}
	err := model.Create(ctx, &user)

	return user.ID, err
}

// AC-23.2
func TestAssertIsolatedRunsBothDirections(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	leaky := probeResource()
	leaky.Show = "/_fixture/t/{tenant}/leaky-probes/{id}"

	// The leaky show reads the oldest tenant (A), so it leaks only when B is the other tenant:
	// in the second direction when B is passed as the owner first...
	failures := record(t, func(t testing.TB) {
		tenancytest.AssertIsolated(t, client, leaky, tenancytest.Between(b, a))
	})

	if !containsAll(failures, fmt.Sprintf("owner %q, other %q", a.Slug, b.Slug), "show of tenant") {
		t.Errorf("failures = %q, want the second direction (owner A, other B) to name the leak", failures)
	}
}
