package feature_test

import (
	"strings"
	"testing"

	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// AC-7.4: under the default test configuration a test tenant answers on <slug>.localhost, the
// real host gate binds the request to it, and no DNS is configured.
func TestTestTenantsResolveByHostWithoutDNS(t *testing.T) {
	client := tests.New(t, fixture.Option)
	tenant := tenancytest.NewTenant(t, client)
	tenancytest.EndUser(t, client, tenant, func(u *models.User) { u.Email, u.Name = "an@example.com", "An" })
	database := currentDatabaseOf(t, tenancytest.Context(t, client, tenant))

	url := tenancytest.StorefrontURL(client, tenant, "/_fixture/me")
	if !strings.HasPrefix(url, "http://"+tenant.Slug+".localhost/") {
		t.Fatalf("the storefront URL is %s, want it on %s.localhost", url, tenant.Slug)
	}

	client.PostJSON(tenancytest.StorefrontURL(client, tenant, "/_fixture/login"), login("an@example.com")).AssertOK()
	client.GetJSON(url).AssertOK().AssertJSONPath("name", "An").AssertJSONPath("database", database)
}
