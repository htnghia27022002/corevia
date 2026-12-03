package pools_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tenancy/pools"
	"app/tests"
)

// registryFor builds a Registry whose tenants point at databases of the local test server
// with the "local" secret form, as tenancytest's committed mode does.
func registryFor(t testing.TB, client *laraveltest.Client, change func(cfg *pools.Config)) *pools.Registry {
	t.Helper()

	cfg := pools.Config{
		Required:       required,
		Env:            "testing",
		LocalURL:       config.From(client.Context()).Database.URL,
		MaxConnections: 2,
		MaxPools:       100,
		IdleTimeout:    time.Minute,
		MaxLifetime:    30 * time.Minute,
		PoolIdle:       5 * time.Minute,
		RegistryTTL:    30 * time.Second,
	}
	if change != nil {
		change(&cfg)
	}
	registry := pools.NewRegistry(cfg)
	t.Cleanup(func() { registry.Close() })

	return registry
}

// tenantOn registers a ready tenant whose database row names database on the local server.
func tenantOn(t testing.TB, client *laraveltest.Client, database, secretRef string) models.Tenant {
	t.Helper()

	u, err := url.Parse(config.From(client.Context()).Database.URL)
	if err != nil {
		t.Fatal(err)
	}
	port := int64(5432)
	if p := u.Port(); p != "" {
		fmt.Sscan(p, &port)
	}
	tenant := client.Create(factories.Tenant)
	cluster := client.Create(factories.DBCluster, func(c *models.DBCluster) { c.Host, c.Port = u.Hostname(), port })
	client.Create(factories.TenantDatabase, func(d *models.TenantDatabase) {
		d.TenantID, d.ClusterID, d.Database, d.SecretRef = tenant.ID, cluster.ID, database, secretRef
		d.SchemaVersion = new(required)
	})

	return tenant
}

func testDatabase(t testing.TB, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatal(err)
	}

	return name
}

func acquire(t *testing.T, ctx context.Context, registry *pools.Registry, tenant models.Tenant) pools.Lease {
	t.Helper()

	lease, err := registry.Acquire(ctx, tenant.ID)
	if err != nil {
		t.Fatalf("acquire tenant %d: %v", tenant.ID, err)
	}

	return lease
}

func ping(lease pools.Lease) error {
	_, err := db.SelectOne[int](lease.DB.Context(context.Background()), "select 1")

	return err
}

func TestTheRegistryLeasesTheTenantsDatabase(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, nil)
	tenant := tenantOn(t, client, testDatabase(t, ctx), "local")

	lease := acquire(t, ctx, registry, tenant)
	defer lease.Release()

	if lease.Tenant.ID != tenant.ID || lease.Tenant.Slug != tenant.Slug {
		t.Errorf("lease tenant = %+v, want %+v", lease.Tenant, tenant)
	}
	if got := testDatabase(t, lease.DB.Context(context.Background())); got != testDatabase(t, ctx) {
		t.Errorf("leased database = %s", got)
	}
	if lease.DB.InTransaction() {
		t.Error("a production lease is a transaction")
	}
}

func TestAWarmPoolIsReusedWithoutReadingTheRegistryUntilTheTTL(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, nil)
	tenant := tenantOn(t, client, testDatabase(t, ctx), "local")

	first := acquire(t, ctx, registry, tenant)
	first.Release()
	client.AssertDatabaseCount("core_tenant_databases", 1)
	if _, err := db.Exec(ctx, "update core_tenant_databases set status = 'dropping'"); err != nil {
		t.Fatal(err)
	}

	warm := acquire(t, ctx, registry, tenant)
	warm.Release()
	if warm.DB.Pool() != first.DB.Pool() {
		t.Error("the warm path opened a second pool")
	}

	client.Travel(31 * time.Second)
	if _, err := registry.Acquire(ctx, tenant.ID); !errors.Is(err, pools.ErrNoTenantDatabase) {
		t.Errorf("acquire after the TTL = %v, want ErrNoTenantDatabase from a fresh registry read", err)
	}
}

func TestAnUnreachableDatabaseIsNeutrallyUnavailableAndOthersWork(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, nil)
	missingName := testDatabase(t, ctx) + "_missing_tenant"
	missing := tenantOn(t, client, missingName, "local")
	reachable := tenantOn(t, client, testDatabase(t, ctx), "local")

	_, err := registry.Acquire(ctx, missing.ID)
	if !errors.Is(err, pools.ErrUnavailable) {
		t.Fatalf("acquire a missing database = %v, want ErrUnavailable", err)
	}
	if err.Error() != "Service temporarily unavailable." || errors.Unwrap(err) != nil {
		t.Errorf("error %q (unwraps to %v) is not neutral", err, errors.Unwrap(err))
	}

	lease := acquire(t, ctx, registry, reachable)
	defer lease.Release()
	if err := ping(lease); err != nil {
		t.Errorf("the reachable tenant failed: %v", err)
	}
}

func TestIdlePoolsAreEvictedAndBusyOnesKept(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, func(cfg *pools.Config) { cfg.MaxPools = 1 })
	a := tenantOn(t, client, testDatabase(t, ctx), "local")
	b := tenantOn(t, client, testDatabase(t, ctx), "local")
	c := tenantOn(t, client, testDatabase(t, ctx), "local")

	busy := acquire(t, ctx, registry, a)
	second := acquire(t, ctx, registry, b)
	if err := ping(busy); err != nil {
		t.Errorf("a pool with work in flight was closed over the cap: %v", err)
	}

	busy.Release()
	second.Release()
	third := acquire(t, ctx, registry, c)
	defer third.Release()

	if err := ping(busy); !errors.Is(err, sql.ErrConnDone) && (err == nil || !strings.Contains(err.Error(), "database is closed")) {
		t.Errorf("least recently used idle pool over the cap: ping = %v, want closed", err)
	}
	if err := ping(second); err == nil {
		t.Error("idle pool over the cap is still open")
	}
	if err := ping(third); err != nil {
		t.Errorf("the newest pool was closed: %v", err)
	}
}

func TestPoolsIdleLongerThanPoolIdleAreClosedOnTheNextColdPath(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, nil)
	a := tenantOn(t, client, testDatabase(t, ctx), "local")
	b := tenantOn(t, client, testDatabase(t, ctx), "local")

	idle := acquire(t, ctx, registry, a)
	idle.Release()
	held := acquire(t, ctx, registry, b)

	client.Travel(6 * time.Minute)
	fresh := acquire(t, ctx, registry, b)
	defer fresh.Release()

	if err := ping(idle); err == nil {
		t.Error("a pool idle for 6 minutes is still open")
	}
	if err := ping(held); err != nil {
		t.Errorf("a held pool was closed: %v", err)
	}
	held.Release()
}

func TestConcurrentColdAcquiresShareOnePool(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, nil)
	tenant := tenantOn(t, client, testDatabase(t, ctx), "local")

	var wg sync.WaitGroup
	leases := make([]pools.Lease, 20)
	errs := make([]error, 20)
	for i := range leases {
		wg.Go(func() { leases[i], errs[i] = registry.Acquire(db.Concurrent(ctx), tenant.ID) })
	}
	wg.Wait()

	for i, lease := range leases {
		if errs[i] != nil {
			t.Fatalf("acquire %d: %v", i, errs[i])
		}
		if lease.DB.Pool() != leases[0].DB.Pool() {
			t.Errorf("acquire %d got a different pool", i)
		}
		if err := ping(lease); err != nil {
			t.Errorf("lease %d: %v", i, err)
		}
		lease.Release()
		lease.Release()
	}
}

func TestDerivedCredentialsLogInAsTheTenantRole(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	secret := []byte("test-master-key")
	registry := registryFor(t, client, func(cfg *pools.Config) { cfg.Secrets = map[int][]byte{1: secret} })
	tenant := tenantOn(t, client, testDatabase(t, ctx), "derived:v1")
	role := testDatabase(t, ctx) + "_derived_role"
	if _, err := db.Exec(ctx, "update core_tenant_databases set role = ? where tenant_id = ?", role, tenant.ID); err != nil {
		t.Fatal(err)
	}
	createRole(t, ctx, role, pools.DerivedPassword(secret, tenant.ID))

	lease := acquire(t, ctx, registry, tenant)
	defer lease.Release()

	user, err := db.SelectOne[string](lease.DB.Context(context.Background()), "select current_user")
	if err != nil || user != role {
		t.Errorf("connected as %q, %v; want %q", user, err, role)
	}
}

func TestNoErrorOrLogLineContainsCredentialsOrTheURL(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	records := &recorder{}
	previous := slog.Default()
	slog.SetDefault(slog.New(records))
	t.Cleanup(func() { slog.SetDefault(previous) })
	secret := []byte("wrong-master-key")
	registry := registryFor(t, client, func(cfg *pools.Config) { cfg.Secrets = map[int][]byte{1: secret} })
	missing := tenantOn(t, client, testDatabase(t, ctx)+"_absent", "local")
	wrongPassword := tenantOn(t, client, testDatabase(t, ctx), "derived:v1")
	reachable := tenantOn(t, client, testDatabase(t, ctx), "local")

	local, _ := url.Parse(config.From(ctx).Database.URL)
	secrets := []string{"postgres://", local.User.String() + "@", pools.DerivedPassword(secret, wrongPassword.ID), string(secret), testDatabase(t, ctx) + "_absent"}

	var messages []string
	for _, tenant := range []models.Tenant{missing, wrongPassword} {
		_, err := registry.Acquire(ctx, tenant.ID)
		if !errors.Is(err, pools.ErrUnavailable) {
			t.Errorf("tenant %d: %v, want ErrUnavailable", tenant.ID, err)
		}
		if err != nil {
			messages = append(messages, err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err))
		}
	}
	lease := acquire(t, ctx, registry, reachable)
	if err := ping(lease); err != nil {
		t.Fatal(err)
	}
	lease.Release()

	for _, line := range append(messages, records.all()...) {
		for _, secret := range secrets {
			if secret != "" && strings.Contains(line, secret) {
				t.Errorf("%q contains %q", line, secret)
			}
		}
	}
	if len(records.all()) == 0 {
		t.Error("the tenant pool logged no query (its logger should be slog.Default)")
	}
}

func createRole(t *testing.T, ctx context.Context, role, password string) {
	t.Helper()

	admin, err := db.Open(db.Config{URL: config.From(ctx).Database.URL, MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	bg := admin.Context(context.Background())
	drop := func() {
		if _, err := db.Exec(bg, fmt.Sprintf(`drop role if exists %q`, role)); err != nil {
			t.Errorf("drop role: %v", err)
		}
	}
	drop()
	if _, err := db.Exec(bg, fmt.Sprintf(`create role %q login password '%s'`, role, password)); err != nil {
		t.Fatalf("create role: %v", err)
	}
	t.Cleanup(drop)
}

type recorder struct {
	mu    sync.Mutex
	lines []string
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler       { return r }
func (r *recorder) WithGroup(string) slog.Handler            { return r }

func (r *recorder) Handle(_ context.Context, record slog.Record) error {
	line := record.Message
	record.Attrs(func(a slog.Attr) bool { line += " " + a.String(); return true })
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)

	return nil
}

func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.lines...)
}

type secretRow struct {
	ID     int64                   `json:"id"`
	Secret crypt.Encrypted[string] `json:"-"`
}

func (secretRow) TableName() string { return "lease_secrets" }

// B3, DV-4: an opened pool needs the application's encrypter for encrypted fields.
func TestLeasesCarryTheApplicationsEncrypter(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	registry := registryFor(t, client, func(cfg *pools.Config) { cfg.MaxConnections = 1 })
	tenant := tenantOn(t, client, testDatabase(t, ctx), "local")
	lease := acquire(t, ctx, registry, tenant)
	defer lease.Release()
	inTenant := lease.DB.Context(ctx)
	if _, err := db.Exec(inTenant, "create temporary table lease_secrets (id bigserial primary key, secret text not null)"); err != nil {
		t.Fatal(err)
	}

	saved := secretRow{Secret: crypt.Encrypted[string]{Value: "s3cret"}}
	if err := model.Create(inTenant, &saved); err != nil {
		t.Fatalf("writing an encrypted field through a lease: %v", err)
	}

	found, err := model.Find[secretRow](inTenant, saved.ID)
	if err != nil || found.Secret.Value != "s3cret" {
		t.Errorf("round trip = %q, %v", found.Secret.Value, err)
	}
	stored, err := db.SelectOne[string](inTenant, "select secret from lease_secrets where id = ?", saved.ID)
	if err != nil || strings.Contains(stored, "s3cret") {
		t.Errorf("stored %q, %v; want ciphertext", stored, err)
	}
}
