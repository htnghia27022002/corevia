package fixture

import (
	"context"
	"net"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/models"
	"app/tenancy"
)

// TenantHostSuffix makes <slug>.tenant.test a tenant host in fixture applications.
const TenantHostSuffix = ".tenant.test"

// Option installs the fixture's test-only routes on a test application, and tenancy.ResolveHost
// with a lookup for <slug>.tenant.test hosts. None of it is part of bootstrap.Options().
var Option laraveltest.Option = laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
	register, middleware, routes := options.Register, options.Middleware, options.Routes.Web
	options.Register = func(app *laravel.Registrar) error {
		if register != nil {
			if err := register(app); err != nil {
				return err
			}
		}
		app.Services(&Observations{seen: map[string]string{}, done: make(chan string, 16)})
		app.Jobs(TouchProbes{})
		app.Commands(&TouchProbesCommand{})
		app.Schedule(Schedule)
		app.Listeners(laravel.ListenQueued(QueueAudit))

		return nil
	}
	options.Workflows = append(options.Workflows, ProbeFlow{})
	options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		middleware(m, cfg)
		m.Global.Prepend(tenancy.ResolveHost{Lookup: lookupTenantHost})
	}
	options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		scoped := route.Prefix("/_fixture/t/{tenant}").Middleware(auth.Authenticate{}, tenancy.Scope{})
		scoped.Get("/probes", indexProbes)
		scoped.Post("/probes", storeProbe)
		scoped.Get("/probes/{probe}", showProbe)
		scoped.Put("/probes/{probe}", updateProbe)
		scoped.Delete("/probes/{probe}", destroyProbe)
		scoped.Post("/failing-probes", storeFailingProbe)
		scoped.Get("/leaky-probes/{probe}", showLeakyProbe)
		scoped.Post("/background-work", startBackgroundWork)

		route.Post("/_fixture/login", storeSession)
		route.Get("/_fixture/me", showCurrentUser)

		routes(route, cfg)
	}
})

func lookupTenantHost(ctx context.Context, host string) (tenancy.ID, error) {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	slug, ok := strings.CutSuffix(host, TenantHostSuffix)
	if !ok {
		return tenancy.None, tenancy.ErrNotTenantHost
	}

	tenant, err := model.Query[models.Tenant]().WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return tenancy.None, tenancy.ErrUnknownTenant
	}
	if err != nil {
		return tenancy.None, err
	}

	return tenancy.ID(tenant.ID), nil
}
