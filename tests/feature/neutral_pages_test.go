package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

const (
	notFoundMessage    = "This page could not be found."
	unavailableMessage = "This site is temporarily unavailable. Please try again later."
)

// assertNeutral checks the shape every neutral page shares (BR-6, AC-2.7): its status and copy,
// noindex, no caching, a title and one heading, no link, script or session, and no tenant detail.
func assertNeutral(t *testing.T, res *webtest.Response, status int, title, message string, forbidden ...string) {
	t.Helper()

	res.AssertStatus(status).
		AssertHeader("X-Robots-Tag", "noindex").
		AssertHeaderContains("Cache-Control", "no-store").
		AssertHeaderMissing("Set-Cookie").
		AssertMeta("robots", "noindex").
		AssertTitle(title).
		AssertSee(message)
	if n := strings.Count(res.Body, "<h1"); n != 1 {
		t.Errorf("the page has %d headings, want 1", n)
	}
	for _, markup := range []string{"<a ", "<script", "<link", "@vite", "data-page"} {
		if strings.Contains(res.Body, markup) {
			t.Errorf("the neutral page contains %q", markup)
		}
	}
	for _, detail := range forbidden {
		if strings.Contains(strings.ToLower(res.Body), strings.ToLower(detail)) {
			t.Errorf("the neutral page contains %q", detail)
		}
	}
}

func assertNotFoundPage(t *testing.T, res *webtest.Response, forbidden ...string) {
	t.Helper()

	assertNeutral(t, res, http.StatusNotFound, "Page not found", notFoundMessage, forbidden...)
}

func assertUnavailablePage(t *testing.T, res *webtest.Response, forbidden ...string) {
	t.Helper()

	assertNeutral(t, res, http.StatusServiceUnavailable, "Temporarily unavailable", unavailableMessage, forbidden...)
}

func assertSameBody(t *testing.T, got, want *webtest.Response, what string) {
	t.Helper()

	if got.Status != want.Status || got.Body != want.Body {
		t.Errorf("%s answers %d\n%s\nwant %d\n%s", what, got.Status, got.Body, want.Status, want.Body)
	}
}

// AC-2.1
func TestAnUnknownSubdomainGetsTheNeutralNotFoundPage(t *testing.T) {
	client := tests.New(t)

	assertNotFoundPage(t, client.Get("http://nosuch.localhost/"), "nosuch", "localhost")
	assertNotFoundPage(t, client.Get("http://nosuch.localhost/some/deep/path?q=1"), "nosuch")
}

// AC-2.2
func TestTheNeutralNotFoundPageIsIdenticalForEveryUnknownHost(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)
	database := currentDatabaseOf(t, tenancytest.Context(t, client, a))

	nosuch := client.Get("http://nosuch.localhost/")
	other := client.Get("http://other.localhost/")

	assertNotFoundPage(t, nosuch, "nosuch", "other", "Acme Shop", "Beta Academy", "acme", "beta", "localhost", "example.com", database)
	assertSameBody(t, other, nosuch, "other.localhost")
}

// AC-2.3
func TestForeignHostsAndIPAddressesGetTheNeutralNotFoundPage(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	leases := countLeases(client)
	unknown := client.Get("http://nosuch.localhost/")

	for _, target := range []string{"http://evil.example/", "http://acme.localhost.evil.example/", "http://127.0.0.1/", "http://127.0.0.1:8000/", "http://[::1]/", "http://[::1]:8000/"} {
		res := client.Get(target)
		assertNotFoundPage(t, res, "evil", "127.0.0.1", "::1")
		assertSameBody(t, res, unknown, target)
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("foreign hosts entered a tenant %d times", n)
	}
}

// AC-2.4
func TestAPurgedTenantLooksUnknown(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.Tenant, func(tenant *models.Tenant) {
		tenant.Slug, tenant.Name, tenant.Status = "acme", "Acme Shop", models.Purged
	})

	assertSameBody(t, client.Get("http://acme.localhost/"), client.Get("http://nosuch.localhost/"), "a purged tenant")
}

// AC-2.5
func TestPendingTenantsLookUnknown(t *testing.T) {
	for _, status := range []models.TenantStatus{models.PendingVerification, models.PendingApproval, models.PendingPayment} {
		t.Run(string(status), func(t *testing.T) {
			client := tests.New(t)
			client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Name, tenant.Status = "acme", "Acme Shop", status })

			assertSameBody(t, client.Get("http://acme.localhost/"), client.Get("http://nosuch.localhost/"), string(status))
		})
	}
}

// AC-2.6
func TestTheNeutralNotFoundAnswersJSONClients(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)

	res := client.GetJSON("http://nosuch.localhost/").AssertNotFound().
		AssertExactJSON(map[string]string{"message": notFoundMessage}).
		AssertHeader("X-Robots-Tag", "noindex").
		AssertHeaderContains("Cache-Control", "no-store")
	if strings.Contains(res.Body, "nosuch") || strings.Contains(res.Body, "Acme") {
		t.Errorf("the JSON answer names a host or tenant: %s", res.Body)
	}

	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "closed", models.Suspended })
	client.GetJSON("http://closed.localhost/").AssertServiceUnavailable().AssertExactJSON(map[string]string{"message": unavailableMessage})
}

// AC-2.7, §7 accessibility
func TestNeutralPagesAreNotIndexed(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "acme", models.Suspended })

	for _, res := range []*webtest.Response{client.Get("http://nosuch.localhost/"), client.Get("http://acme.localhost/")} {
		res.AssertHeader("X-Robots-Tag", "noindex").AssertMeta("robots", "noindex").AssertMeta("viewport", "width=device-width, initial-scale=1").AssertSee(`<html lang="en">`)
		if strings.Count(res.Body, "<title>") != 1 || strings.Count(res.Body, "<h1") != 1 || strings.Count(res.Body, "<main") != 1 {
			t.Errorf("the page needs one title, one main and one heading:\n%s", res.Body)
		}
	}
}

// AC-3.1
func TestASuspendedTenantGetsTheNeutralUnavailablePage(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)
	setStatus(t, client.Context(), &a, models.Suspended)
	leases := countLeases(client)

	assertUnavailablePage(t, client.Get("http://acme.localhost/"), "Acme Shop", "acme", "localhost")
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("a suspended tenant was entered %d times", n)
	}
}

// AC-3.2
func TestProvisioningAndCancelledTenantsAreUnavailable(t *testing.T) {
	client := tests.New(t)
	suspended := client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "acme", models.Suspended })
	want := client.Get(tenancytest.StorefrontURL(client, suspended, "/"))

	for _, status := range []models.TenantStatus{models.Provisioning, models.Cancelled} {
		tenant := client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Status = status })
		assertSameBody(t, client.Get(tenancytest.StorefrontURL(client, tenant, "/")), want, string(status))
	}
}

// AC-3.3
func TestSuspensionAndOutageLookTheSame(t *testing.T) {
	client := tests.New(t)
	tenancytest.Committed(t, client)
	a := tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"))
	tenancytest.NewTenant(t, client, tenancytest.Slug("beta"), tenancytest.Named("Beta Academy"), tenancytest.Unreachable)
	setStatus(t, client.Context(), &a, models.Suspended)

	suspended := client.Get("http://acme.localhost/")
	outage := client.Get("http://beta.localhost/")

	assertUnavailablePage(t, outage, "beta", "Beta Academy", "does not exist")
	assertSameBody(t, outage, suspended, "an unreachable tenant")
}

// AC-3.4
func TestASuspendedTenantWritesNothing(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, _ := acmeAndBeta(t, client)
	setStatus(t, client.Context(), &a, models.Suspended)
	want := client.Get("http://acme.localhost/")

	assertSameBody(t, client.Post("http://acme.localhost/_fixture/storefront-probes", nil), want, "a POST")
	client.PostJSON("http://acme.localhost/_fixture/storefront-probes", fixture.NewProbe{Slug: "written", Name: "x"}).AssertServiceUnavailable()
	assertSameBody(t, client.Post("http://acme.localhost/anything", nil), want, "a POST to an unknown path")

	setStatus(t, client.Context(), &a, models.Active)
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 0 {
		t.Errorf("A has %d probes, want 0", n)
	}
}

// BR-13
func TestARegistryOutageFailsClosed(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	leases := countLeases(client)
	if _, err := db.Exec(client.Context(), "alter table core_tenants rename to core_tenants_unreachable"); err != nil {
		t.Fatal(err)
	}

	res := client.Get("http://acme.localhost/")

	assertUnavailablePage(t, res, "core_tenants", "acme", "Acme Shop")
	res.AssertReportedWhere(func(err *db.QueryError) bool { return err.Code == "42P01" })
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("a tenant was entered %d times during the outage", n)
	}
}

// Q-11
func TestNeutralPagesFollowTheBrowserLanguage(t *testing.T) {
	client := tests.New(t)

	cases := map[string]string{
		"vi":                      "vi",
		"vi-VN,vi;q=0.9":          "vi",
		"fr-FR, vi;q=0.8":         "vi",
		"en-US,en;q=0.9,vi;q=0.8": "en",
		"vi;q=0.2, en;q=0.9":      "en",
		"fr":                      "en",
		"":                        "en",
	}
	for header, locale := range cases {
		res := client.WithHeader("Accept-Language", header).Get("http://nosuch.localhost/").AssertNotFound()
		res.AssertSee(`<html lang="` + locale + `">`)
		if locale == "vi" {
			res.AssertTitle("Không tìm thấy trang").AssertDontSee(notFoundMessage)
		} else {
			res.AssertTitle("Page not found")
		}
	}

	vietnamese := tests.New(t, laraveltest.Env(map[string]string{"PLATFORM_LOCALE": "vi"}))
	vietnamese.Get("http://nosuch.localhost/").AssertSee(`<html lang="vi">`)
	vietnamese.WithHeader("Accept-Language", "en").Get("http://nosuch.localhost/").AssertSee(`<html lang="en">`)
}

// V-2: the gate runs before TrustHosts and the session, and TrustHosts trusts both domains.
func TestTheGateRunsBeforeTrustedHostsInProduction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_DEBUG": "false", "PLATFORM_DOMAIN": "example.com", "STOREFRONT_DOMAIN": "shops.example"}))
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "closed", models.Suspended })

	assertNotFoundPage(t, client.Get("http://evil.example/"))
	assertNotFoundPage(t, client.Get("http://nosuch.shops.example/"))
	assertUnavailablePage(t, client.Get("http://closed.shops.example/"))
	client.Get("http://app.example.com/").AssertOK().AssertInertia("Welcome")
	client.Get("http://www.example.com/").AssertOK().AssertInertia("Welcome")
}
