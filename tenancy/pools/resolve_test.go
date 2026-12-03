package pools_test

import (
	"errors"
	"testing"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tenancy/pools"
	"app/tests"
)

const required = "2026_12_04_200000_create_users_table"

func registered(t *testing.T, client *laraveltest.Client, tenant models.Tenant, change func(d *models.TenantDatabase)) models.TenantDatabase {
	t.Helper()

	cluster := client.Create(factories.DBCluster)
	database := models.TenantDatabase{
		TenantID:      tenant.ID,
		ClusterID:     cluster.ID,
		Database:      "t_" + tenant.Slug,
		Role:          "t_" + tenant.Slug + "_app",
		SecretRef:     "derived:v1",
		Status:        models.DatabaseReady,
		SchemaVersion: new(required),
		SchemaStatus:  models.SchemaCurrent,
	}
	if change != nil {
		change(&database)
	}

	return client.Create(factories.TenantDatabase, func(d *models.TenantDatabase) { *d = database })
}

func TestResolveReturnsTheTenantItsDatabaseAndCluster(t *testing.T) {
	client := tests.New(t)
	tenant := client.Create(factories.Tenant)
	database := registered(t, client, tenant, nil)

	target, err := pools.Resolve(client.Context(), pools.Config{Required: required}, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}

	if target.Tenant.ID != tenant.ID || target.Tenant.Slug != tenant.Slug || target.Tenant.Status != models.Active {
		t.Errorf("tenant = %+v, want %+v", target.Tenant, tenant)
	}
	if target.Database.ID != database.ID || target.Database.Database != database.Database || target.Database.SecretRef != "derived:v1" {
		t.Errorf("database = %+v, want %+v", target.Database, database)
	}
	if target.Cluster.ID != database.ClusterID || target.Cluster.Host == "" || target.Cluster.Port == 0 {
		t.Errorf("cluster = %+v", target.Cluster)
	}
}

func TestResolveAppliesItsGatesInOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cfg := pools.Config{Required: required}

	unknown := func(*testing.T) int64 { return 0 }
	withStatus := func(status models.TenantStatus) func(*testing.T) int64 {
		return func(t *testing.T) int64 {
			tenant := client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Status = status })
			registered(t, client, tenant, nil)
			return tenant.ID
		}
	}
	withDatabase := func(change func(d *models.TenantDatabase)) func(*testing.T) int64 {
		return func(t *testing.T) int64 {
			tenant := client.Create(factories.Tenant)
			if change != nil {
				registered(t, client, tenant, change)
			}
			return tenant.ID
		}
	}

	for _, tc := range []struct {
		name   string
		tenant func(*testing.T) int64
		want   error
	}{
		{"not in the registry", unknown, pools.ErrUnknownTenant},
		{"pending verification", withStatus(models.PendingVerification), pools.ErrUnknownTenant},
		{"pending approval", withStatus(models.PendingApproval), pools.ErrUnknownTenant},
		{"pending payment", withStatus(models.PendingPayment), pools.ErrUnknownTenant},
		{"provisioning", withStatus(models.Provisioning), pools.ErrUnknownTenant},
		{"purged", withStatus(models.Purged), pools.ErrUnknownTenant},
		{"no database row", withDatabase(nil), pools.ErrNoTenantDatabase},
		{"database still creating", withDatabase(func(d *models.TenantDatabase) { d.Status = models.DatabaseCreating }), pools.ErrNoTenantDatabase},
		{"database dropped", withDatabase(func(d *models.TenantDatabase) { d.Status = models.DatabaseDropped }), pools.ErrNoTenantDatabase},
		{"never migrated", withDatabase(func(d *models.TenantDatabase) { d.SchemaVersion = nil }), pools.ErrSchemaBehind},
		{"older than required", withDatabase(func(d *models.TenantDatabase) { d.SchemaVersion = new("2026_01_01_000000_older") }), pools.ErrSchemaBehind},
		{"suspended", withStatus(models.Suspended), nil},
		{"cancelled", withStatus(models.Cancelled), nil},
		{"trial", withStatus(models.Trial), nil},
		{"past due", withStatus(models.PastDue), nil},
		{"newer than required", withDatabase(func(d *models.TenantDatabase) { d.SchemaVersion = new("2099_01_01_000000_newer") }), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pools.Resolve(ctx, cfg, tc.tenant(t))
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Errorf("Resolve = %v, want %v", err, tc.want)
			}
		})
	}
}
