package spikes_test

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/database/factories"
	"app/models"
)

type centralKey struct{}

// enterTenant stands in for tenancy.Run: capture the central handle, then bind the tenant (D-3).
func enterTenant(ctx context.Context, id int64) (context.Context, error) {
	central := db.From(ctx)
	bound, err := tenantsOf(ctx).bind(ctx, id)
	if err != nil {
		return nil, err
	}
	return context.WithValue(bound, centralKey{}, central), nil
}

// centralOf stands in for tenancy.Central.
func centralOf(ctx context.Context) context.Context {
	return ctx.Value(centralKey{}).(*db.DB).Context(ctx)
}

// staffReport reads a central user through the captured handle from inside a tenant unit.
func staffReport(ctx context.Context, userID int64) (string, error) {
	user, err := model.Find[models.User](centralOf(ctx), userID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s|central=%s|tenant=%s", user.Name, currentDatabaseOr(centralOf(ctx)), currentDatabaseOr(ctx)), nil
}

type staffJob struct {
	TenantID int64 `json:"tenant_id"`
	UserID   int64 `json:"user_id"`
}

var staffJobReports = make(chan string, 4)

func (j staffJob) Middleware() []queue.Middleware {
	return []queue.Middleware{func(ctx context.Context, next func(ctx context.Context) error) error {
		ctx, err := enterTenant(ctx, j.TenantID)
		if err != nil {
			return queue.Fail(err)
		}
		return next(ctx)
	}}
}

func (j staffJob) Handle(ctx context.Context) error {
	report, err := staffReport(ctx, j.UserID)
	staffJobReports <- report
	return err
}

type staffCommand struct{ tenant, user int64 }

func (*staffCommand) Name() string        { return "spike:staff" }
func (*staffCommand) Description() string { return "Spike: read a central user from a tenant unit" }

func (c *staffCommand) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&c.tenant, "tenant", 0, "tenant `id`")
	flags.Int64Var(&c.user, "user", 0, "user `id`")
}

func (c *staffCommand) Run(ctx context.Context, out *console.Console) error {
	ctx, err := enterTenant(ctx, c.tenant)
	if err != nil {
		return err
	}
	report, err := staffReport(ctx, c.user)
	out.Line(report)
	return err
}

func b2Routes(route *routing.Router) {
	route.Get("/_b2/t/{tenant}/staff/{user}", func(r *web.Request) *web.Response {
		tenantID, _ := r.PathInt("tenant")
		userID, _ := r.PathInt("user")
		ctx, err := enterTenant(r, tenantID)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		var report string
		err = db.Transaction(ctx, func(ctx context.Context) error {
			report, err = staffReport(ctx, userID)
			return err
		})
		if err != nil {
			return web.Fail(err)
		}
		return web.Text(report)
	})
}

func b2Option() laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		configure, register := options.Configure, options.Register
		options.Configure = func(cfg *config.Config, env *config.Env) {
			if configure != nil {
				configure(cfg, env)
			}
			cfg.Database.Connections = map[string]config.Connection{
				"central":     {URL: env.String("DATABASE_URL", "")},
				"central_cfg": {URL: cfg.Database.URL},
			}
		}
		options.Register = func(app *laravel.Registrar) error {
			if register != nil {
				if err := register(app); err != nil {
					return err
				}
			}
			app.Commands(&staffCommand{})
			app.Jobs(staffJob{})
			return nil
		}
	})
}

// B2 (T-5): a named central connection in tests, configured as production would (from DATABASE_URL),
// or from the already-resolved config, compared with the test transaction.
func TestB2NamedCentralConnectionIsOutsideTheTestTransaction(t *testing.T) {
	client := newClient(t, spikeApp(b2Routes), b2Option())
	ctx := client.Context()
	staff := client.Create(factories.User)
	testDB := currentDatabase(t, ctx)

	for _, name := range []string{"central", "central_cfg"} {
		named := db.Connection(ctx, name)
		_, err := model.Find[models.User](named, staff.ID)
		t.Logf("connection %q: database=%s test-database=%s sees-test-transaction=%v", name, currentDatabase(t, named), testDB, err == nil)
		if err == nil {
			t.Errorf("connection %q sees the test transaction's user", name)
		}
	}
}

func TestB2CapturedCentralHandleWorksFromEveryEntryPoint(t *testing.T) {
	client := newClient(t, spikeApp(b2Routes), b2Option())
	ctx := client.Context()
	staff := client.Create(factories.User)
	pool := tenantDatabase(t, ctx, "b2", db.Config{MaxConnections: 2})
	_, tx := tenantTransaction(t, ctx, "b2tx")
	tenantsOf(ctx).set(1, pool)
	tenantsOf(ctx).set(2, tx)

	want := func(tenant *db.DB) string {
		return fmt.Sprintf("%s|central=%s|tenant=%s", staff.Name, currentDatabase(t, ctx), currentDatabase(t, tenant.Context(context.Background())))
	}

	for id, tenant := range map[int64]*db.DB{1: pool, 2: tx} {
		path := fmt.Sprintf("/_b2/t/%d/staff/%d", id, staff.ID)
		client.Get(path).AssertOK().AssertSee(want(tenant))

		client.Command(fmt.Sprintf("spike:staff --tenant=%d --user=%d", id, staff.ID)).
			AssertSuccessful().AssertOutputContains(want(tenant))

		client.Attempt(staffJob{TenantID: id, UserID: staff.ID}).AssertSucceeded()
		if got := <-staffJobReports; got != want(tenant) {
			t.Errorf("attempted job report = %q, want %q", got, want(tenant))
		}

		if _, err := queue.Dispatch(ctx, staffJob{TenantID: id, UserID: staff.ID}); err != nil {
			t.Fatalf("sync dispatch: %v", err)
		}
		if got := <-staffJobReports; got != want(tenant) {
			t.Errorf("sync job report = %q, want %q", got, want(tenant))
		}
	}
}
