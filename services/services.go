package services

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"app/database/migrations/tenant"
	"app/tenancy/pools"
)

type Services struct {
	// TenantPools leases tenant databases: the Registry, or tenancytest's fake in tests.
	TenantPools pools.Source
	// TenantMigrations is the tenant migration set from bootstrap.TenantMigrations().
	TenantMigrations []db.Migration
	// TenantAdmin holds the migrator and provisioner credentials, for tenants:migrate and tenants:demo.
	TenantAdmin pools.Admin
}

func New(env *config.Env, app *laravel.App, tenantMigrations []db.Migration) Services {
	return Services{
		TenantPools:      pools.NewRegistry(tenantPools(env)),
		TenantMigrations: tenantMigrations,
		TenantAdmin:      tenantAdmin(env),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func tenantPools(env *config.Env) pools.Config {
	return pools.Config{
		Required:       tenant.Required,
		Env:            env.String("APP_ENV", "production"),
		LocalURL:       env.String("DATABASE_URL", ""),
		MaxConnections: env.Int("TENANT_DB_MAX_CONNECTIONS", 3),
		MaxPools:       env.Int("TENANT_POOLS_MAX", 100),
		IdleTimeout:    time.Minute,
		MaxLifetime:    30 * time.Minute,
		PoolIdle:       env.Value("TENANT_POOL_IDLE", 5*time.Minute, time.ParseDuration),
		RegistryTTL:    env.Value("TENANT_REGISTRY_TTL", 30*time.Second, time.ParseDuration),
		Secrets:        tenantSecrets(env),
	}
}

func tenantAdmin(env *config.Env) pools.Admin {
	return pools.Admin{
		Env:              env.String("APP_ENV", "production"),
		LocalURL:         env.String("DATABASE_URL", ""),
		MigratorUser:     env.String("TENANT_MIGRATOR_USER", ""),
		MigratorPassword: env.String("TENANT_MIGRATOR_PASSWORD", ""),
		Provisioner:      env.String("TENANT_PROVISIONER_URL", ""),
		Secrets:          tenantSecrets(env),
	}
}

// tenantSecrets reads TENANT_DB_SECRET_V1, V2, … up to the first missing version.
func tenantSecrets(env *config.Env) map[int][]byte {
	secrets := map[int][]byte{}
	for version := 1; ; version++ {
		secret := env.String(fmt.Sprintf("TENANT_DB_SECRET_V%d", version), "")
		if secret == "" {
			return secrets
		}
		secrets[version] = []byte(secret)
	}
}
