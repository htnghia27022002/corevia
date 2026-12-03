package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
)

type Services struct {
	// TenantMigrations is the tenant migration set from bootstrap.TenantMigrations().
	TenantMigrations []db.Migration
}

func New(env *config.Env, app *laravel.App, tenantMigrations []db.Migration) Services {
	return Services{
		TenantMigrations: tenantMigrations,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
