package backofficehome

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/tenancy"
)

// Show is the back office's placeholder landing page, which shows only the tenant's display name
// until ADM-01 replaces it (F-002 Q-4).
func Show(r *web.Request) *web.Response {
	tenant, err := tenancy.Current(r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{Title: tenant.Name})

	return inertia.Render("BackOffice/Home", inertia.Props{"tenant": map[string]string{"name": tenant.Name}})
}
