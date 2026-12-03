package fixture

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"app/tenancy"
)

// Option installs the fixture's test-only routes on a test application. They are never part of
// bootstrap.Options().
var Option laraveltest.Option = laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
	routes := options.Routes.Web
	options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		scoped := route.Prefix("/_fixture/t/{tenant}").Middleware(auth.Authenticate{}, tenancy.Scope{})
		scoped.Get("/probes", indexProbes)
		scoped.Post("/probes", storeProbe)
		scoped.Get("/probes/{probe}", showProbe)
		scoped.Put("/probes/{probe}", updateProbe)
		scoped.Delete("/probes/{probe}", destroyProbe)
		scoped.Post("/failing-probes", storeFailingProbe)
		scoped.Get("/leaky-probes/{probe}", showLeakyProbe)

		routes(route, cfg)
	}
})
