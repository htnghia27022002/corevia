package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/backofficehome"
	"app/handlers/storefronthome"
	"app/handlers/welcome"
	"app/services"
	"app/tenancy"
)

// Surfaces registers the host-dependent web routes in their surface groups (ADR-0011 §3). A
// route without a domain answers on every host, tenant hosts included, so new routes go into one
// of these groups: platform hosts, the back office on app.P under /t/{tenant}, or the storefront
// on {tenant}.S.
func Surfaces(platform services.Platform) func(route *routing.Router, cfg *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		for _, host := range platformHosts(platform) {
			route.Domain(host).Get("/", welcome.Show)
		}

		route.Domain("app."+platform.Domain).Middleware(tenancy.Scope{}).
			Get("/t/{tenant}", backofficehome.Show).Name("backoffice.home")

		Storefront(route, platform).Get("/", storefronthome.Show).Name("storefront.home")
	}
}

// Storefront returns the storefront group, {tenant}.S behind tenancy.Storefront.
func Storefront(route *routing.Router, platform services.Platform) *routing.Router {
	return route.Domain("{tenant}." + platform.StorefrontDomain).Middleware(tenancy.Storefront{})
}

func platformHosts(platform services.Platform) []string {
	hosts := []string{platform.Domain}
	for _, label := range tenancy.PlatformLabels {
		hosts = append(hosts, label+"."+platform.Domain)
	}

	return hosts
}
