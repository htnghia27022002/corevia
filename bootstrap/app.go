package bootstrap

import (
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/migrations/tenant"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/tenancy"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(tenancy.Realm{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Users: []laravel.UserProvider{laravel.Users[models.User](models.Users{})},

		Register: register,

		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			return services.New(env, app, TenantMigrations())
		}),
	}
}

// TenantMigrations returns the tenant migration set: Core's list plus each module's exported list.
// It is never passed to Options.Migrations; it reaches commands through services (ADR-0005 §3).
func TenantMigrations() []db.Migration {
	return slices.Concat(tenant.All)
}

// register wires what depends on the configured domains (ADR-0011): startup stops when they
// are invalid (AC-8.2), and the host gate runs first, before TrustHosts and the session (B1).
func register(app *laravel.Registrar) error {
	platform, err := services.LoadPlatform(app.Env())
	if err != nil {
		return err
	}

	hosts := tenancy.NewHosts(platform)
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(tenancy.ResolveHost{Lookup: hosts.Lookup})
		m.Replace(middleware.TrustHosts{Hosts: []string{platform.Domain, "*." + platform.Domain, "*." + platform.StorefrontDomain}})
	})
	app.Web(routes.Surfaces(platform))

	return nil
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}
