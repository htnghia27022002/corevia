package spikes_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"sync"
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
	"go.laravel.com/workflow"
)

// spikeTenants stands in for pools.Source: tenant ID to *db.DB (a pool or a test transaction).
type spikeTenants struct {
	mu  sync.Mutex
	dbs map[int64]*db.DB
}

func tenantsOf(ctx context.Context) *spikeTenants {
	return laravel.ServicesOf[*spikeTenants](ctx)
}

func (s *spikeTenants) set(id int64, conn *db.DB) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dbs == nil {
		s.dbs = map[int64]*db.DB{}
	}
	s.dbs[id] = conn
}

var errSpikeNoTenant = errors.New("spike: no tenant")

// bind stands in for tenancy.Run's binding step.
func (s *spikeTenants) bind(ctx context.Context, id int64) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conn, ok := s.dbs[id]
	if !ok {
		return nil, errSpikeNoTenant
	}

	// Concurrent requests share one tenant test transaction; their nested transactions must take turns...
	return db.Concurrent(conn.Context(ctx)), nil
}

type newProbe struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func storeProbe(r *web.Request) *web.Response {
	id, err := r.PathInt("tenant")
	if err != nil {
		return web.Fail(err)
	}
	ctx, err := tenantsOf(r).bind(r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Bind[newProbe]()
	if err != nil {
		return web.Fail(err)
	}

	p := probe{Slug: form.Slug, Name: form.Name}
	err = db.Transaction(ctx, func(ctx context.Context) error { return model.Create(ctx, &p) })
	if db.IsUniqueViolation(err) {
		return web.Invalid("slug", "taken")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(p)
}

func countProbes(r *web.Request) *web.Response {
	id, err := r.PathInt("tenant")
	if err != nil {
		return web.Fail(err)
	}
	ctx, err := tenantsOf(r).bind(r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	n, err := db.Table("spike_probes").Count(ctx)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"total": n, "database": currentDatabaseOr(ctx)})
}

func currentDatabaseOr(ctx context.Context) string {
	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		return "error: " + err.Error()
	}
	return name
}

// touchProbes stands in for a tenant command with --tenant.
type touchProbes struct{ tenant int64 }

func (*touchProbes) Name() string        { return "spike:touch" }
func (*touchProbes) Description() string { return "Spike: insert a probe in one tenant" }

func (c *touchProbes) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&c.tenant, "tenant", 0, "tenant `id`")
}

func (c *touchProbes) Run(ctx context.Context, out *console.Console) error {
	ctx, err := tenantsOf(ctx).bind(ctx, c.tenant)
	if err != nil {
		return err
	}
	out.Linef("touched %s", currentDatabaseOr(ctx))

	return model.Create(ctx, &probe{Slug: fmt.Sprintf("command-%d", c.tenant), Name: "command"})
}

// touchJob stands in for a tenant job with tenancy.Job middleware.
type touchJob struct {
	TenantID int64  `json:"tenant_id"`
	Slug     string `json:"slug"`
}

func (j touchJob) Middleware() []queue.Middleware {
	return []queue.Middleware{func(ctx context.Context, next func(ctx context.Context) error) error {
		ctx, err := tenantsOf(ctx).bind(ctx, j.TenantID)
		if err != nil {
			return queue.Fail(err)
		}
		return next(ctx)
	}}
}

func (j touchJob) Handle(ctx context.Context) error {
	return model.Create(ctx, &probe{Slug: j.Slug, Name: "job"})
}

var probeFlowToken = workflow.Token[string]("spike.probe-flow.go")

// probeFlow stands in for a tenant workflow whose steps re-enter the tenant.
type probeFlow struct {
	TenantID int64 `json:"tenant_id"`
}

func (w probeFlow) Handle(run *workflow.Run) error {
	if err := run.Do("before wait", w.touch("flow-before")); err != nil {
		return err
	}
	if _, err := run.WaitFor(probeFlowToken); err != nil {
		return err
	}

	return run.Do("after wait", w.touch("flow-after"))
}

func (w probeFlow) touch(slug string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		ctx, err := tenantsOf(ctx).bind(ctx, w.TenantID)
		if err != nil {
			return err
		}
		return model.Create(ctx, &probe{Slug: slug, Name: "workflow"})
	}
}

// spikeApp registers the stand-ins above on the test application.
func spikeApp(routes func(route *routing.Router)) laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		register, web := options.Register, options.Routes.Web
		options.Register = func(app *laravel.Registrar) error {
			if register != nil {
				if err := register(app); err != nil {
					return err
				}
			}
			app.Services(&spikeTenants{})
			app.Commands(&touchProbes{})
			app.Jobs(touchJob{})
			return nil
		}
		options.Workflows = append(options.Workflows, probeFlow{})
		options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
			route.Post("/_spike/t/{tenant}/probes", storeProbe)
			route.Get("/_spike/t/{tenant}/probes/count", countProbes)
			if routes != nil {
				routes(route)
			}
			web(route, cfg)
		}
	})
}
