package spikes_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"app/database/factories"
	"app/models"
)

var tenantUserMigrations = []db.Migration{
	{Name: "2026_12_04_900100_create_users_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "users", func(table *schema.Blueprint) {
			table.ID()
			table.String("kind").Length(16).Default("end_user")
			table.String("name")
			table.String("email").Unique()
			table.Timestamp("email_verified_at").Nullable()
			table.String("password")
			table.RememberToken()
			table.Timestamp("deactivated_at").Nullable()
			table.Timestamps()
		})
	}},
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

func realmOf(ctx context.Context) string {
	if realm, ok := ctx.Value(realmKey{}).(string); ok {
		return realm
	}
	return "central"
}

// realmCheck stands in for tenancy.Realm.
func realmCheck(r *web.Request, next web.Next) *web.Response {
	marked, _ := r.Session().Get("realm").(string)
	if marked == "" {
		marked = "central"
	}
	if marked != realmOf(r) {
		if err := auth.Logout(r); err != nil {
			return web.Fail(err)
		}
		r = r.WithContext(auth.WithUser[models.User](r, nil))
	}

	return next(r)
}

type spikeLogin struct {
	ID int64 `json:"id"`
}

func spikeLoginHandler(r *web.Request) *web.Response {
	form, err := r.Bind[spikeLogin]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := model.Find[models.User](r, form.ID)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Put("realm", realmOf(r))

	return web.JSON(map[string]any{"name": user.Name})
}

func spikeMeHandler(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusNotFound)
	}
	database, err := db.SelectOne[string](r, "select current_database()")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"name": user.Name, "database": database})
}

func b1Option(pools map[string]*db.DB) laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		middleware, routes := options.Middleware, options.Routes.Web
		options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
			middleware(m, cfg)
			m.Global.Prepend(hostBinding(pools))
		}
		options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
			route.Post("/_spike/login", spikeLoginHandler)
			route.Get("/_spike/me", spikeMeHandler)
			route.Get("/_spike/me-checked", spikeMeHandler).Middleware(web.MiddlewareFunc(realmCheck))
			routes(route, cfg)
		}
	})
}

// B1 (T-1): a global middleware prepended before StartSession binds the tenant pool,
// so auth.Session's provider loads end users from the tenant database.
func TestB1SessionLoadsEndUsersFromTheBoundTenantDatabase(t *testing.T) {
	pools := map[string]*db.DB{}
	client := newClient(t, b1Option(pools))
	ctx := client.Context()

	for _, slug := range []string{"a", "b"} {
		name := freshDatabase(t, ctx, "b1"+slug)
		t.Cleanup(func() { dropDatabase(t, ctx, name) })
		pool := openPool(t, ctx, name, db.Config{MaxConnections: 2})
		if _, err := (db.Migrator{DB: pool, Migrations: tenantUserMigrations}).Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(pool.Context(ctx), "insert into users (id, name, email, password, created_at, updated_at) values (100, ?, 'same@example.com', 'same-hash', now(), now())", "end user of "+slug); err != nil {
			t.Fatal(err)
		}
		pools[slug] = pool
	}
	aDatabase := currentDatabase(t, pools["a"].Context(ctx))

	client.PostJSON("http://a.tenant.test/_spike/login", map[string]any{"id": 100}).
		AssertOK().AssertJSONPath("name", "end user of a")

	client.GetJSON("http://a.tenant.test/_spike/me").
		AssertOK().AssertJSONPath("name", "end user of a").AssertJSONPath("database", aDatabase)
	client.GetJSON("http://a.tenant.test/_spike/me-checked").AssertOK()

	// Without the realm check the replayed session resolves B's user with the same ID and hash...
	client.GetJSON("http://b.tenant.test/_spike/me").AssertOK().AssertJSONPath("name", "end user of b")

	// ...with it, the request continues as a guest and the session is dropped.
	client.GetJSON("http://b.tenant.test/_spike/me-checked").AssertNotFound().AssertGuest()
	client.GetJSON("http://a.tenant.test/_spike/me").AssertNotFound()
}

func TestB1PlatformHostsStillLoadCentralUsers(t *testing.T) {
	client := newClient(t, b1Option(map[string]*db.DB{}))
	staff := client.Create(factories.User)

	client.PostJSON("/_spike/login", map[string]any{"id": staff.ID}).AssertOK()
	client.GetJSON("/_spike/me-checked").AssertOK().AssertJSONPath("name", staff.Name)

	// A central session replayed on a tenant host is refused by the realm check too.
	pools := map[string]*db.DB{}
	other := newClient(t, b1Option(pools))
	ctx := other.Context()
	name := freshDatabase(t, ctx, "b1c")
	t.Cleanup(func() { dropDatabase(t, ctx, name) })
	pools["c"] = openPool(t, ctx, name, db.Config{MaxConnections: 2})
	if _, err := (db.Migrator{DB: pools["c"], Migrations: tenantUserMigrations}).Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	other.ActingAs(&staff).GetJSON("http://c.tenant.test/_spike/me-checked").AssertNotFound()
}
