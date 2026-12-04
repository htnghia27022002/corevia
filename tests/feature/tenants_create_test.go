package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tenancy"
)

func TestTheCreateCommandCreatesAMigratedTenant(t *testing.T) {
	client := demoClient(t)

	client.CommandArgs([]string{"tenants:create", "--slug", "acme", "--name", "Acme Corp", "--cohort", "canary"}).AssertSuccessful()
	dropDemoDatabases(t, client)

	tenants, err := model.Query[models.Tenant]().With("database").WhereEq("slug", "acme").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(tenants) != 1 {
		t.Fatalf("got %d acme tenants, want 1", len(tenants))
	}
	acme := tenants[0]
	if acme.Name != "Acme Corp" || acme.Status != models.Active || acme.RolloutCohort != "canary" || acme.IsHouse {
		t.Errorf("tenant = %+v, want an active canary tenant named Acme Corp", acme)
	}
	if row := acme.Database; row == nil || row.Status != models.DatabaseReady || row.SchemaStatus != models.SchemaCurrent {
		t.Fatalf("database row = %+v, want ready and current", row)
	}

	err = tenancy.Run(client.Context(), tenancy.ID(acme.ID), func(ctx context.Context) error {
		_, err := db.Table("users").Count(ctx)
		return err
	})
	if err != nil {
		t.Errorf("the tenant's database is not usable: %v", err)
	}

	// D-9: a rerun is no longer "ready"; the name is taken.
	client.CommandArgs([]string{"tenants:create", "--slug", "acme"}).AssertFailed().AssertErrorOutputContains(`"acme" is already taken`)
	client.AssertDatabaseCount("core_tenants", 1)
	client.AssertDatabaseCount("core_tenant_databases", 1)
}

func TestTheCreateCommandDefaultsTheNameToTheSlug(t *testing.T) {
	client := demoClient(t)

	client.CommandArgs([]string{"tenants:create", "--slug", "globex"}).AssertSuccessful()
	dropDemoDatabases(t, client)

	tenants, err := model.Query[models.Tenant]().WhereEq("slug", "globex").Get(client.Context())
	if err != nil || len(tenants) != 1 || tenants[0].Name != "globex" || tenants[0].RolloutCohort != "rest" {
		t.Fatalf("tenants = %+v (%v), want one rest-cohort tenant named globex", tenants, err)
	}
}

func TestTheCreateCommandLowercasesTheName(t *testing.T) {
	client := demoClient(t)

	client.CommandArgs([]string{"tenants:create", "--slug", "NewShop"}).AssertSuccessful()
	dropDemoDatabases(t, client)

	client.AssertDatabaseHas("core_tenants", db.Values{"slug": "newshop", "name": "newshop"})
}

func TestTheCreateCommandRejectsInvalidInput(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"missing slug":      {[]string{"tenants:create"}, "--slug"},
		"leading hyphen":    {[]string{"tenants:create", "--slug=-acme"}, "not a valid subdomain"},
		"underscore slug":   {[]string{"tenants:create", "--slug", "ac_me"}, "not a valid subdomain"},
		"unknown cohort":    {[]string{"tenants:create", "--slug", "acme", "--cohort", "all"}, "unknown cohort"},
		"missing secret":    {[]string{"tenants:create", "--slug", "acme"}, "TENANT_DB_SECRET_V1"},
		"production refuse": {[]string{"tenants:create", "--slug", "acme"}, "production"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var env []string
			switch name {
			case "missing secret":
				env = []string{"TENANT_DB_SECRET_V1", ""}
			case "production refuse":
				env = productionDomains("APP_ENV", "production")
			}
			client := demoClient(t, env...)

			client.CommandArgs(tc.args).AssertFailed().AssertErrorOutputContains(tc.want)
			client.AssertDatabaseCount("core_tenants", 0)
		})
	}
}

// AC-6.1
func TestTheCreateCommandRefusesPlatformHostNames(t *testing.T) {
	assertCreateRefused(t, "reserved", "admin", "app", "api", "www")
}

// AC-6.2
func TestTheCreateCommandRefusesReservedWords(t *testing.T) {
	assertCreateRefused(t, "reserved", "signup", "mail", "status")
}

// AC-6.3
func TestTheCreateCommandRefusesReservedNamesInAnyCase(t *testing.T) {
	assertCreateRefused(t, "reserved", "Admin", "ADMIN", "Signup")
}

// AC-6.4
func TestTheCreateCommandExplainsTheNameFormat(t *testing.T) {
	assertCreateRefused(t, "use 1 to 63 lowercase letters, digits and hyphens, not starting or ending with a hyphen, and not starting with xn--",
		"ac_me", "-acme", "acme-", strings.Repeat("a", 64), "xn--acme")
}

// AC-6.5
func TestTheCreateCommandRefusesATakenName(t *testing.T) {
	client := demoClient(t)
	acme, err := factories.Tenant.Create(client.Context(), func(tenant *models.Tenant) { tenant.Slug, tenant.Name = "acme", "Acme Shop" })
	if err != nil {
		t.Fatal(err)
	}

	client.CommandArgs([]string{"tenants:create", "--slug", "acme", "--name", "Impostor"}).AssertFailed().AssertErrorOutputContains("taken")

	after, err := model.Find[models.Tenant](client.Context(), acme.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Name != "Acme Shop" || !after.UpdatedAt.Equal(acme.UpdatedAt) || after.Status != acme.Status {
		t.Errorf("tenant A changed: %+v, was %+v", after, acme)
	}
	client.AssertDatabaseCount("core_tenants", 1)
	client.AssertDatabaseCount("core_tenant_databases", 0)
}

// AC-7.2
func TestTheCreateCommandPrintsTheTenantAddresses(t *testing.T) {
	client := demoClient(t, "APP_URL", "http://localhost:8000", "PLATFORM_DOMAIN", "")

	client.CommandArgs([]string{"tenants:create", "--slug", "globex"}).
		AssertSuccessful().
		AssertOutputContains("http://globex.localhost:8000/").
		AssertOutputContains("http://app.localhost:8000/t/globex")
	dropDemoDatabases(t, client)
}

func assertCreateRefused(t *testing.T, want string, names ...string) {
	t.Helper()

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			client := demoClient(t)

			client.CommandArgs([]string{"tenants:create", "--slug=" + name}).AssertFailed().AssertErrorOutputContains(want)
			client.AssertDatabaseCount("core_tenants", 0)
			client.AssertDatabaseCount("core_tenant_databases", 0)
		})
	}
}
