package spikes_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// failingTenantJob binds its tenant, then fails permanently, so the worker writes failed_jobs.
type failingTenantJob struct {
	TenantID int64 `json:"tenant_id"`
}

func (j failingTenantJob) Middleware() []queue.Middleware {
	return touchJob{TenantID: j.TenantID}.Middleware()
}

func (j failingTenantJob) Handle(ctx context.Context) error {
	if _, err := db.Table("spike_probes").Count(ctx); err != nil {
		return err
	}
	return queue.Fail(errors.New("spike: tenant job failed on purpose"))
}

func b10Routes(route *routing.Router) {
	route.Get("/_b10/stores", func(r *web.Request) *web.Response {
		r.Session().Put("b10", "tenant-bound")
		if err := cache.Put(r, "b10-key", "value", time.Minute); err != nil {
			return web.Fail(err)
		}
		if _, err := cache.Add(r, "b10-counter", 1, time.Minute); err != nil {
			return web.Fail(err)
		}
		if _, _, err := cache.Increment(r, "b10-counter", 1); err != nil {
			return web.Fail(err)
		}
		lock := cache.Lock(r, "b10-lock", time.Minute)
		if ok, err := lock.Acquire(r); err != nil || !ok {
			return web.Fail(errors.Join(err, errors.New("lock not acquired")))
		}
		if _, err := queue.Dispatch(r, failingTenantJob{TenantID: 1}); err != nil {
			return web.Fail(err)
		}
		return web.Text(currentDatabaseOr(r))
	})
}

func b10Option(pools map[string]*db.DB) laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		middleware, register := options.Middleware, options.Register
		options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
			middleware(m, cfg)
			m.Global.Prepend(hostBinding(pools))
		}
		options.Register = func(app *laravel.Registrar) error {
			if register != nil {
				if err := register(app); err != nil {
					return err
				}
			}
			app.Jobs(failingTenantJob{})
			return nil
		}
	})
}

// B10 (T-7): with a tenant bound before the session, the database session, cache, lock,
// queue and failed-job stores still write their own central tables.
func TestB10DatabaseStoresIgnoreTheTenantBinding(t *testing.T) {
	pools := map[string]*db.DB{}
	client := newClient(t,
		spikeApp(b10Routes),
		b10Option(pools),
		laraveltest.Env(map[string]string{"SESSION_DRIVER": "database", "CACHE_STORE": "database"}),
		laraveltest.Queue("database"),
	)
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b10", db.Config{MaxConnections: 3})
	pools["a"] = pool
	tenantsOf(ctx).set(1, pool)
	tenantDB := currentDatabase(t, pool.Context(context.Background()))

	before := map[string]int{}
	tables := []string{"sessions", "cache", "cache_locks", "jobs", "failed_jobs"}
	for _, table := range tables {
		before[table] = count(t, ctx, table)
	}

	client.Get("http://a.tenant.test/_b10/stores").AssertOK().AssertSee(tenantDB)

	for _, table := range []string{"sessions", "cache", "cache_locks", "jobs"} {
		if n := count(t, ctx, table); n <= before[table] {
			t.Errorf("central %s rows = %d, want more than %d", table, n, before[table])
		}
	}

	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if n := count(t, ctx, "failed_jobs"); n != before["failed_jobs"]+1 {
		t.Errorf("central failed_jobs rows = %d, want %d", n, before["failed_jobs"]+1)
	}

	outside := openPool(t, ctx, currentDatabase(t, ctx), db.Config{MaxConnections: 1}).Context(context.Background())
	for _, table := range tables {
		if n := count(t, outside, table); n != 0 {
			t.Errorf("central %s has %d rows committed outside the test transaction", table, n)
		}
	}
	for _, table := range tables {
		if has, _ := schemaHasTable(pool, table); has {
			t.Errorf("tenant database has a %s table", table)
		}
	}
}

func schemaHasTable(pool *db.DB, table string) (bool, error) {
	return db.Table("information_schema.tables").WhereEq("table_name", table).WhereEq("table_schema", "public").Exists(pool.Context(context.Background()))
}

type realmKey struct{}

// hostBinding stands in for tenancy.ResolveHost: <slug>.tenant.test binds the slug's pool.
func hostBinding(pools map[string]*db.DB) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		slug, ok := strings.CutSuffix(r.Hostname(), ".tenant.test")
		if !ok {
			return next(r)
		}
		pool, ok := pools[slug]
		if !ok {
			return web.Abort(http.StatusNotFound)
		}

		ctx := context.WithValue(pool.Context(r), realmKey{}, "tenant:"+slug)
		return next(r.WithContext(ctx))
	})
}
