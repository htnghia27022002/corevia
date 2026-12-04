// Package tenancytest creates test tenants with their own tenant databases (D-11, D-12).
//
// Each test binary keeps four tenant test databases beside RefreshDatabase's central copy,
// named <central test database>_t1 … _t4, migrated with the tenant set and the fixture table.
// By default each test tenant gets one of them and a transaction on it that rolls back at
// cleanup, so a test can create at most four tenants with a database (C-4). Committed mode uses
// the real pool registry on the same databases and truncates them at cleanup.
//
// Only _test.go files import this package.
package tenancytest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
)

const maxTenants = 4

// behindVersion is older than any tenant migration.
const behindVersion = "2000_01_01_000000_older_than_every_migration"

// Option changes a test tenant.
type Option func(*spec)

type spec struct {
	status       models.TenantStatus
	house        bool
	database     placement
	databaseName string
	slug         string
	name         string
}

type placement int

const (
	ownDatabase placement = iota
	unreachableDatabase
	behindDatabase
	noDatabase
	namedDatabase
)

var (
	// House marks the tenant as the house tenant.
	House Option = func(s *spec) { s.house = true }
	// Unreachable registers a ready database that does not exist, so entering fails with ErrUnavailable.
	Unreachable Option = func(s *spec) { s.database = unreachableDatabase }
	// Behind registers a database older than tenant.Required, so entering fails with ErrSchemaBehind.
	Behind Option = func(s *spec) { s.database = behindDatabase }
	// WithoutDatabase registers no database row, so entering fails with ErrNoTenantDatabase.
	WithoutDatabase Option = func(s *spec) { s.database = noDatabase }
)

// OnDatabase registers a ready database row at name, such as a scratch database, with no schema
// version yet, so tenants:migrate brings it up. It uses no tenant test database.
func OnDatabase(name string) Option {
	return func(s *spec) { s.database, s.databaseName = namedDatabase, name }
}

// Slug sets the tenant's slug, which is its subdomain (default: a unique factory slug).
func Slug(slug string) Option {
	return func(s *spec) { s.slug = slug }
}

// Named sets the tenant's display name.
func Named(name string) Option {
	return func(s *spec) { s.name = name }
}

// StorefrontURL is the absolute URL of path on tenant's storefront host, <slug>.<STOREFRONT_DOMAIN>.
func StorefrontURL(client *laraveltest.Client, tenant models.Tenant, path string) string {
	return "http://" + tenant.Slug + "." + services.From(client.Context()).Platform.StorefrontDomain + path
}

// WithStatus sets the tenant's lifecycle status (default active).
func WithStatus(status models.TenantStatus) Option {
	return func(s *spec) { s.status = status }
}

// NewTenant creates a tenant in the registry with its own tenant test database, then runs the
// self-check. Tenants made with Unreachable, Behind or WithoutDatabase use no test database.
func NewTenant(t testing.TB, client *laraveltest.Client, options ...Option) models.Tenant {
	t.Helper()

	s := spec{status: models.Active}
	for _, option := range options {
		option(&s)
	}
	ctx := client.Context()
	if err := tenancy.EnsureNotProduction(ctx); err != nil {
		t.Fatalf("tenancytest: %v (APP_ENV=production, BR-12)", err)
	}
	st := stateOf(t, client)

	tenant, err := factories.Tenant.Create(ctx, func(tenant *models.Tenant) {
		tenant.Status = s.status
		tenant.IsHouse = s.house
		if s.slug != "" {
			tenant.Slug = s.slug
		}
		if s.name != "" {
			tenant.Name = s.name
		}
	})
	if err != nil {
		t.Fatalf("tenancytest: creating a tenant: %v", err)
	}

	switch s.database {
	case ownDatabase:
		st.register(t, tenant, st.claim(t, tenant), new(st.version))
	case unreachableDatabase:
		st.register(t, tenant, fmt.Sprintf("%s_unreachable_%d", st.central, tenant.ID), new(st.version))
	case behindDatabase:
		st.register(t, tenant, fmt.Sprintf("%s_behind_%d", st.central, tenant.ID), new(string(behindVersion)))
	case namedDatabase:
		st.register(t, tenant, s.databaseName, nil)
	}

	SelfCheck(t, client)

	return tenant
}

// Committed switches the client to committed mode: the real pool registry on the tenant test
// databases, whose rows are truncated at cleanup. Call it before NewTenant.
func Committed(t testing.TB, client *laraveltest.Client) {
	t.Helper()

	st := stateOf(t, client)
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.slots) > 0 {
		t.Fatal("tenancytest: call Committed before NewTenant")
	}
	if st.committed {
		return
	}

	st.committed = true
	services.From(client.Context()).TenantPools = st.registry
	t.Cleanup(func() {
		st.registry.Close()
		st.truncate(t)
	})
}

// Context returns the client's context entered into tenant, for direct assertions in tests.
func Context(t testing.TB, client *laraveltest.Client, tenant models.Tenant) context.Context {
	t.Helper()

	var bound context.Context
	err := tenancy.Run(client.Context(), tenancy.ID(tenant.ID), func(ctx context.Context) error {
		bound = ctx
		return nil
	})
	if err != nil {
		t.Fatalf("tenancytest: entering tenant %q: %v", tenant.Slug, err)
	}

	return bound
}

// state is one client's test tenants.
type state struct {
	client   *laraveltest.Client
	central  string
	version  string
	set      *databaseSet
	registry *pools.Registry
	cluster  models.DBCluster

	mu        sync.Mutex
	committed bool
	slots     []slot
	tenants   []models.Tenant
}

type slot struct {
	database string
	pool     *db.DB
	tx       *db.DB
}

var states sync.Map

func stateOf(t testing.TB, client *laraveltest.Client) *state {
	t.Helper()

	if st, ok := states.Load(client); ok {
		return st.(*state)
	}

	ctx := client.Context()
	registry, ok := services.From(ctx).TenantPools.(*pools.Registry)
	if !ok {
		t.Fatalf("tenancytest: services.TenantPools is %T, want the *pools.Registry that services.New builds", services.From(ctx).TenantPools)
	}
	central := currentDatabase(t, ctx)
	production := services.From(ctx).TenantMigrations

	st := &state{
		client:   client,
		central:  central,
		version:  newest(production),
		set:      acquireSet(t, ctx, central, production),
		registry: registry,
		cluster:  localCluster(t, ctx),
	}
	services.From(ctx).TenantPools = &fakeSource{st}
	states.Store(client, st)
	t.Cleanup(func() { states.Delete(client) })

	return st
}

// claim gives the tenant the next tenant test database. In transaction mode it begins the
// transaction the tenant's units run in.
func (st *state) claim(t testing.TB, tenant models.Tenant) string {
	t.Helper()

	st.mu.Lock()
	defer st.mu.Unlock()

	if len(st.slots) == maxTenants {
		t.Fatalf("tenancytest: a test can create at most %d tenants with a database (C-4); tenant %q is one more", maxTenants, tenant.Slug)
	}
	s := slot{database: st.set.names[len(st.slots)], pool: st.set.pools[len(st.slots)]}
	if !st.committed {
		tx, err := s.pool.Begin(context.Background())
		if err != nil {
			t.Fatalf("tenancytest: beginning the transaction on %s: %v", s.database, err)
		}
		t.Cleanup(func() { tx.Rollback(context.Background()) })
		// As RefreshDatabase does for the central transaction, so after-commit work runs (DV-1)...
		s.tx = tx.AsCommitted()
	}
	st.slots = append(st.slots, s)
	st.tenants = append(st.tenants, tenant)

	return s.database
}

// register records the tenant's ready database. A nil version is a database no rollout has reached.
func (st *state) register(t testing.TB, tenant models.Tenant, database string, version *string) {
	t.Helper()

	ctx := st.client.Context()
	_, err := factories.TenantDatabase.Create(ctx, func(d *models.TenantDatabase) {
		d.TenantID, d.ClusterID = tenant.ID, st.cluster.ID
		d.Database, d.Role, d.SecretRef = database, "local", "local"
		d.Status, d.SchemaStatus = models.DatabaseReady, models.SchemaCurrent
		d.SchemaVersion, d.MigratedAt = version, new(date.Now(ctx))
		if version == nil {
			d.SchemaStatus, d.MigratedAt = models.SchemaBehind, nil
		}
	})
	if err != nil {
		t.Fatalf("tenancytest: registering the database of tenant %q: %v", tenant.Slug, err)
	}
}

// ownTenants returns the tenants that have a tenant test database.
func (st *state) ownTenants() []models.Tenant {
	st.mu.Lock()
	defer st.mu.Unlock()

	return slices.Clone(st.tenants)
}

func (st *state) transactionOn(database string) (*db.DB, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()

	for _, s := range st.slots {
		if s.database == database && s.tx != nil {
			return s.tx, true
		}
	}

	return nil, false
}

func (st *state) truncate(t testing.TB) {
	st.mu.Lock()
	defer st.mu.Unlock()

	for _, s := range st.slots {
		if err := truncate(s.pool.Context(context.Background())); err != nil {
			t.Errorf("tenancytest: truncating %s: %v", s.database, err)
		}
	}
}

// fakeSource leases each test tenant's transaction, after the real registry gates (D-2).
type fakeSource struct {
	st *state
}

func (f *fakeSource) Acquire(ctx context.Context, tenantID int64) (pools.Lease, error) {
	target, err := pools.Resolve(ctx, f.st.registry.Config(), tenantID)
	if err != nil {
		return pools.Lease{}, err
	}

	tx, ok := f.st.transactionOn(target.Database.Database)
	if !ok {
		return pools.Lease{}, pools.ErrUnavailable
	}

	return pools.Lease{DB: tx, Tenant: target.Tenant, Release: func() {}}, nil
}

func localCluster(t testing.TB, ctx context.Context) models.DBCluster {
	t.Helper()

	u := parseURL(t, ctx)
	port := int64(5432)
	if p := u.Port(); p != "" {
		fmt.Sscan(p, &port)
	}
	cluster, err := factories.DBCluster.Create(ctx, func(c *models.DBCluster) {
		c.Name, c.Host, c.Port, c.Options = "tenancytest-local", u.Hostname(), port, u.RawQuery
	})
	if err != nil {
		t.Fatalf("tenancytest: creating the local cluster row: %v", err)
	}

	return cluster
}

func newest(set []db.Migration) string {
	if len(set) == 0 {
		return ""
	}

	return slices.MaxFunc(set, func(a, b db.Migration) int { return strings.Compare(a.Name, b.Name) }).Name
}

func currentDatabase(t testing.TB, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatalf("tenancytest: reading the current database: %v", err)
	}

	return name
}

func registryRow(ctx context.Context, tenant models.Tenant) (models.TenantDatabase, error) {
	return model.Query[models.TenantDatabase]().WhereEq("tenant_id", tenant.ID).First(ctx)
}
