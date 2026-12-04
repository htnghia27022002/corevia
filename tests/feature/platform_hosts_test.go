package feature_test

import (
	"context"
	"sync/atomic"
	"testing"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tenancy/pools"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// countingSource counts tenant database leases, so a test can prove no tenant was entered.
type countingSource struct {
	pools.Source
	acquired atomic.Int64
}

func (s *countingSource) Acquire(ctx context.Context, tenantID int64) (pools.Lease, error) {
	s.acquired.Add(1)

	return s.Source.Acquire(ctx, tenantID)
}

func countLeases(client *laraveltest.Client) *countingSource {
	all := services.From(client.Context())
	source := &countingSource{Source: all.TenantPools}
	all.TenantPools = source

	return source
}

// AC-5.1
func TestPlatformHostsNeverResolveATenant(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug = "www" })
	leases := countLeases(client)

	for _, host := range []string{"example.com", "admin.example.com", "app.example.com", "api.example.com", "www.example.com", "APP.Example.com:8000"} {
		client.Get("http://" + host + "/").AssertOK().AssertInertia("Welcome")
		client.Get("http://" + host + "/nope").AssertNotFound().AssertInertia("Error").AssertHeaderMissing("X-Robots-Tag")
	}

	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("platform hosts entered a tenant %d times", n)
	}
}

// AC-5.2: with S = P, the platform labels win over a registry row, and storefront routes the
// router offers to a platform host are refused by tenancy.Storefront.
func TestPlatformHostsWinWhenBothDomainsAreEqual(t *testing.T) {
	client := tests.New(t, fixture.Option, laraveltest.Env(map[string]string{"STOREFRONT_DOMAIN": "example.com"}))
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Name = "app", "Hijacker" })
	acme := tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"))
	leases := countLeases(client)

	client.Get("http://app.example.com/").AssertOK().AssertInertia("Welcome").AssertDontSee("Hijacker")
	client.WithoutRedirects().Get("http://app.example.com/_fixture/to-home").AssertNotFound()
	client.Get("http://admin.example.com/").AssertOK().AssertInertia("Welcome")
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("platform hosts entered a tenant %d times", n)
	}

	client.Get(tenancytest.StorefrontURL(client, acme, "/")).AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", "Acme Shop")
	client.WithoutRedirects().Get(tenancytest.StorefrontURL(client, acme, "/_fixture/to-home")).AssertFound()
}

// AC-5.3
func TestPlatformNamesAreNeverStorefrontHosts(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug = "admin" })
	leases := countLeases(client)
	unknown := client.Get(storefront(client, "nosuch", "/")).AssertNotFound()

	for _, label := range []string{"admin", "app", "api", "www"} {
		res := client.Get(storefront(client, label, "/")).AssertNotFound()
		if res.Body != unknown.Body {
			t.Errorf("%s.localhost answers\n%s\nwant the unknown host's\n%s", label, res.Body, unknown.Body)
		}
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("platform names entered a tenant %d times", n)
	}
}
