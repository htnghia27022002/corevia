package fixture

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/routes"
	"app/services"
	"app/tenancy"
)

// Option installs the fixture's test-only routes on a test application. None of it is part of
// bootstrap.Options(). Routes without a domain answer on every host, so on a tenant host the
// application's own host gate binds them to that tenant (F-002 §3.8).
var Option laraveltest.Option = laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
	register, appRoutes := options.Register, options.Routes.Web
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

		platform, err := services.LoadPlatform(app.Env())
		if err != nil {
			return err
		}
		app.Web(func(route *routing.Router, cfg *config.Config) {
			routes.Storefront(route, platform).Get("/_fixture/to-home", redirectHome)
		})

		return nil
	}
	options.Workflows = append(options.Workflows, ProbeFlow{})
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

		route.Post("/_fixture/storefront-probes", storeProbe)
		route.Post("/_fixture/login", storeSession)
		route.Get("/_fixture/me", showCurrentUser)

		appRoutes(route, cfg)
	}
})

// redirectHome sends a storefront request to its home, built from the resolved tenant's slug
// rather than from request headers (AC-1.8).
func redirectHome(r *web.Request) *web.Response {
	tenant, err := tenancy.Current(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("storefront.home", "tenant", tenant.Slug)
}
