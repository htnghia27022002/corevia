package feature_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/tenancytest"
	"app/tests"
)

func demoClient(t *testing.T, env ...string) *laraveltest.Client {
	values := map[string]string{"TENANT_DB_SECRET_V1": "demo-test-key"}
	for i := 0; i+1 < len(env); i += 2 {
		values[env[i]] = env[i+1]
	}

	return tests.New(t, laraveltest.Env(values))
}

// dropDemoDatabases drops the demo tenants' real databases and roles at cleanup.
func dropDemoDatabases(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	rows, err := model.Query[models.TenantDatabase]().Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin := open(t, client.Context(), "postgres")
	t.Cleanup(func() {
		defer admin.Close()
		ctx := admin.Context(context.Background())
		for _, row := range rows {
			if _, err := db.Exec(ctx, fmt.Sprintf(`drop database if exists %q with (force)`, row.Database)); err != nil {
				t.Errorf("dropping %s: %v", row.Database, err)
			}
			if _, err := db.Exec(ctx, fmt.Sprintf(`drop role if exists %q`, row.Role)); err != nil {
				t.Errorf("dropping %s: %v", row.Role, err)
			}
		}
	})
}

func demoTenants(t *testing.T, client *laraveltest.Client) []models.Tenant {
	t.Helper()

	tenants, err := model.Query[models.Tenant]().With("database").WhereIn("slug", []any{"demo", "house"}).OrderBy("slug").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return tenants
}

func serverDatabases(t *testing.T, client *laraveltest.Client, names []string) int {
	t.Helper()

	n, err := db.SelectOne[int](client.Context(), "select count(*) from pg_database where datname in (?)", db.In(names))
	if err != nil {
		t.Fatal(err)
	}

	return n
}

// AC-21.8
func TestTheDemoCommandIsIdempotent(t *testing.T) {
	client := demoClient(t)

	client.Command("tenants:demo").AssertSuccessful()
	dropDemoDatabases(t, client)

	tenants := demoTenants(t, client)
	if len(tenants) != 2 || tenants[0].Slug != "demo" || tenants[1].Slug != "house" || !tenants[1].IsHouse || tenants[1].RolloutCohort != "canary" {
		t.Fatalf("demo tenants = %+v, want demo and the house tenant (canary)", tenants)
	}
	newest := slices.Max(names(services.From(client.Context()).TenantMigrations))
	var databases []string
	for _, demo := range tenants {
		row := demo.Database
		if row == nil || row.Status != models.DatabaseReady || row.SecretRef != "derived:v1" || row.SchemaStatus != models.SchemaCurrent ||
			row.SchemaVersion == nil || *row.SchemaVersion != newest {
			t.Fatalf("tenant %q database row = %+v, want ready, derived:v1 and current", demo.Slug, row)
		}
		databases = append(databases, row.Database)

		public, err := db.SelectOne[bool](client.Context(), `select exists (select 1 from pg_database d, aclexplode(d.datacl) a where d.datname = ? and a.grantee = 0 and a.privilege_type = 'CONNECT') or exists (select 1 from pg_database where datname = ? and datacl is null)`, row.Database, row.Database)
		if err != nil || public {
			t.Errorf("tenant %q: PUBLIC may still connect to %s (%v)", demo.Slug, row.Database, err)
		}

		// The tenant's own derived role reads its migrated, empty database through the real registry...
		err = tenancy.Run(client.Context(), tenancy.ID(demo.ID), func(ctx context.Context) error {
			n, err := db.Table("users").Count(ctx)
			if err == nil && n != 0 {
				err = fmt.Errorf("%d users, want an empty database", n)
			}
			return err
		})
		if err != nil {
			t.Errorf("tenant %q: %v", demo.Slug, err)
		}
	}
	if databases[0] == databases[1] || serverDatabases(t, client, databases) != 2 {
		t.Errorf("demo databases %v are not two distinct databases on the server", databases)
	}

	client.Command("tenants:demo").AssertSuccessful()

	if again := demoTenants(t, client); len(again) != 2 || again[0].ID != tenants[0].ID || again[1].ID != tenants[1].ID {
		t.Errorf("the second run changed the demo tenants: %+v", again)
	}
	client.AssertDatabaseCount("core_tenant_databases", 2)
	if serverDatabases(t, client, databases) != 2 {
		t.Error("the second run changed the demo databases")
	}
}

// AC-21.4
func TestTestTenantCreationRefusesProduction(t *testing.T) {
	client := demoClient(t, productionDomains("APP_ENV", "production")...)
	central := currentDatabase(t, client.Context())

	client.Command("tenants:demo").AssertFailed().AssertErrorOutputContains("production")

	failures := record(t, func(t testing.TB) { tenancytest.NewTenant(t, client) })
	if !containsAll(failures, "production") {
		t.Errorf("NewTenant in production: failures %v, want a refusal that names production", failures)
	}

	client.AssertDatabaseCount("core_tenants", 0)
	client.AssertDatabaseCount("core_tenant_databases", 0)
	n, err := db.SelectOne[int](client.Context(), "select count(*) from pg_database where datname like ?", central+"_tenant_%")
	if err != nil || n != 0 {
		t.Errorf("%d tenant databases created in production (%v)", n, err)
	}
	if err := tenancy.EnsureNotProduction(client.Context()); err == nil {
		t.Error("EnsureNotProduction accepted production")
	}
	if err := tenancy.EnsureNotProduction(demoClient(t).Context()); err != nil {
		t.Errorf("EnsureNotProduction refused testing: %v", err)
	}
}

// AC-7.2
func TestTheDemoCommandPrintsEachTenantsAddresses(t *testing.T) {
	client := demoClient(t, "APP_URL", "http://localhost:8000", "PLATFORM_DOMAIN", "")

	client.Command("tenants:demo").
		AssertSuccessful().
		AssertOutputContains("http://demo.localhost:8000/").
		AssertOutputContains("http://app.localhost:8000/t/demo").
		AssertOutputContains("http://house.localhost:8000/").
		AssertOutputContains("http://app.localhost:8000/t/house")
	dropDemoDatabases(t, client)

	// A rerun creates nothing and still lists the addresses.
	client.Command("tenants:demo").AssertSuccessful().AssertOutputContains("http://demo.localhost:8000/")
}

// AC-7.1: under the true local defaults (both domains localhost) the demo storefront answers on
// demo.localhost, through its real database.
func TestTheDemoStorefrontAnswersOnItsLocalHost(t *testing.T) {
	client := demoClient(t, "PLATFORM_DOMAIN", "", "STOREFRONT_DOMAIN", "", "APP_URL", "http://localhost:8000")

	client.Command("tenants:demo").AssertSuccessful()
	dropDemoDatabases(t, client)

	client.Get("http://demo.localhost:8000/").AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", "Demo")
	client.Get("http://house.localhost:8000/").AssertOK().AssertProp("tenant.name", "House")
	client.Get("http://localhost:8000/").AssertOK().AssertInertia("Welcome")
	client.Get("http://app.localhost:8000/t/demo").AssertNotFound()
}
