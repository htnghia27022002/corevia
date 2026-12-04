package commands

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
)

// TenantsDemo creates the local demo tenants, each with a real database of its own at the
// current tenant schema (AC-21.8, D-15). It refuses production, and a rerun creates nothing new.
type TenantsDemo struct{}

func (*TenantsDemo) Name() string { return "tenants:demo" }

func (*TenantsDemo) Description() string {
	return "Create the local demo tenants and their databases"
}

var demoTenants = []models.Tenant{
	{Slug: "demo", Name: "Demo", Status: models.Active, RolloutCohort: "rest"},
	{Slug: "house", Name: "House", Status: models.Active, IsHouse: true, RolloutCohort: "canary"},
}

func (*TenantsDemo) Run(ctx context.Context, c *console.Console) error {
	return createLocalTenants(ctx, c, demoTenants, ensureTenant, "The demo tenants are ready.")
}

// createLocalTenants registers each tenant through register, gives each a database of its own,
// brings it to the current tenant schema and prints its addresses (AC-7.2). It refuses production
// (BR-12) before registering anything.
func createLocalTenants(ctx context.Context, c *console.Console, tenants []models.Tenant, register func(context.Context, models.Tenant) (models.Tenant, error), ready string) error {
	if err := tenancy.EnsureNotProduction(ctx); err != nil {
		return err
	}
	admin := services.From(ctx).TenantAdmin
	secret := admin.Secrets[1]
	if len(secret) == 0 {
		return errors.New("local tenants use derived passwords: set TENANT_DB_SECRET_V1 (scripts/setup.sh adds one)")
	}
	provisioner, err := admin.ProvisionerURL()
	if err != nil {
		return err
	}

	central, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		return err
	}
	cluster, err := localCluster(ctx)
	if err != nil {
		return err
	}

	var ids []int64
	var registered []models.Tenant
	for _, want := range tenants {
		tenant, err := register(ctx, want)
		if err != nil {
			return err
		}
		registered = append(registered, tenant)
		// Named after the central database, so local environments and test binaries sharing a
		// server never collide...
		name := fmt.Sprintf("%s_tenant_%d", central, tenant.ID)
		spec := tenancy.DatabaseSpec{
			Database: name, Role: name + "_app",
			Password: pools.DerivedPassword(secret, tenant.ID), Owner: admin.MigratorName(),
		}
		if err := tenancy.CreateDatabase(ctx, provisioner, spec); err != nil {
			return fmt.Errorf("tenant %s: %w", tenant.Slug, err)
		}
		if err := ensureDatabaseRow(ctx, tenant, cluster, spec); err != nil {
			return fmt.Errorf("tenant %s: %w", tenant.Slug, err)
		}
		ids = append(ids, tenant.ID)
	}

	set := services.From(ctx).TenantMigrations
	targets, err := rolloutTargets(ctx, newestMigration(set), 0, "all")
	if err != nil {
		return err
	}
	targets = slices.DeleteFunc(targets, func(target pools.Target) bool { return !slices.Contains(ids, target.Tenant.ID) })
	if len(targets) == 0 {
		c.Info(ready)
	} else if err := migrateTenants(ctx, c, targets, set, len(targets)); err != nil {
		return err
	}

	printAddresses(ctx, c, registered)

	return nil
}

// ensureTenant keeps tenants:demo idempotent: an existing demo slug is reused, and only a missing
// one is created, through the shared availability check (BR-9).
func ensureTenant(ctx context.Context, demo models.Tenant) (models.Tenant, error) {
	tenants, err := model.Query[models.Tenant]().WhereEq("slug", demo.Slug).Get(ctx)
	if err != nil || len(tenants) > 0 {
		return first(tenants), err
	}

	return tenancy.CreateTenant(ctx, demo)
}

// printAddresses lists each tenant's storefront and back office for the current configuration.
func printAddresses(ctx context.Context, c *console.Console, tenants []models.Tenant) {
	platform, appURL := services.From(ctx).Platform, config.From(ctx).App.URL
	for _, tenant := range tenants {
		c.Linef("%s  storefront %s  back office %s", tenant.Slug, platform.StorefrontURL(appURL, tenant.Slug), platform.BackOfficeURL(appURL, tenant.Slug))
	}
}

func ensureDatabaseRow(ctx context.Context, tenant models.Tenant, cluster models.DBCluster, spec tenancy.DatabaseSpec) error {
	rows, err := model.Query[models.TenantDatabase]().WhereEq("tenant_id", tenant.ID).Get(ctx)
	if err != nil || len(rows) > 0 {
		return err
	}

	return model.Create(ctx, &models.TenantDatabase{
		TenantID: tenant.ID, ClusterID: cluster.ID, Database: spec.Database, Role: spec.Role,
		SecretRef: "derived:v1", Status: models.DatabaseReady, SchemaStatus: models.SchemaBehind,
	})
}

// localCluster is the cluster row of the DATABASE_URL server, which holds the demo databases.
func localCluster(ctx context.Context) (models.DBCluster, error) {
	clusters, err := model.Query[models.DBCluster]().WhereEq("name", "local").Get(ctx)
	if err != nil || len(clusters) > 0 {
		return first(clusters), err
	}

	u, err := url.Parse(config.From(ctx).Database.URL)
	if err != nil {
		return models.DBCluster{}, errors.New("DATABASE_URL is not a valid URL")
	}
	port := int64(5432)
	if p, err := strconv.ParseInt(u.Port(), 10, 64); err == nil {
		port = p
	}
	cluster := models.DBCluster{Name: "local", Host: u.Hostname(), Port: port, Options: u.RawQuery, AcceptingNew: true, MaxDatabases: 500}
	if err := model.Create(ctx, &cluster); err != nil {
		return models.DBCluster{}, fmt.Errorf("creating the local cluster row: %w", err)
	}

	return cluster, nil
}

func first[T any](items []T) T {
	var zero T
	if len(items) == 0 {
		return zero
	}

	return items[0]
}
