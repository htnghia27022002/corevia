package feature_test

import (
	"net/url"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// acmeAndBeta creates tenant A (acme, "Acme Shop") and tenant B (beta, "Beta Academy"), the
// requirements' conventions (§5).
func acmeAndBeta(t *testing.T, client *laraveltest.Client, options ...tenancytest.Option) (models.Tenant, models.Tenant) {
	t.Helper()

	a := tenancytest.NewTenant(t, client, append([]tenancytest.Option{tenancytest.Slug("acme"), tenancytest.Named("Acme Shop")}, options...)...)
	b := tenancytest.NewTenant(t, client, tenancytest.Slug("beta"), tenancytest.Named("Beta Academy"))

	return a, b
}

// storefront is the absolute URL of path on <slug>.<STOREFRONT_DOMAIN>, for hosts that may have no tenant.
func storefront(client *laraveltest.Client, slug, path string) string {
	return tenancytest.StorefrontURL(client, models.Tenant{Slug: slug}, path)
}

func assertStorefrontHome(t *testing.T, client *laraveltest.Client, target, name string) {
	t.Helper()

	client.Get(target).AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", name).AssertTitle(name + " · " + config.From(client.Context()).App.Name)
}

// AC-1.1
func TestTheStorefrontHomeShowsTheTenantOfTheHost(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, b := acmeAndBeta(t, client)

	assertStorefrontHome(t, client, "http://acme.localhost/", "Acme Shop")

	client.PostJSON(tenancytest.StorefrontURL(client, a, "/_fixture/storefront-probes"), fixture.NewProbe{Slug: "written", Name: "by a guest"}).AssertCreated()
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 1 {
		t.Errorf("A has %d probes, want the request's 1", n)
	}
	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 0 {
		t.Errorf("B has %d probes, want 0", n)
	}
}

// AC-1.2
func TestEachTenantHostShowsOnlyItsOwnTenant(t *testing.T) {
	client := tests.New(t)
	a, b := acmeAndBeta(t, client)

	acme := client.Get(tenancytest.StorefrontURL(client, a, "/")).AssertOK().AssertProp("tenant.name", "Acme Shop")
	beta := client.Get(tenancytest.StorefrontURL(client, b, "/")).AssertOK().AssertProp("tenant.name", "Beta Academy")

	for _, leak := range []string{"Beta Academy", "beta"} {
		if strings.Contains(acme.Body, leak) {
			t.Errorf("acme's page contains %q", leak)
		}
	}
	for _, leak := range []string{"Acme Shop", "acme"} {
		if strings.Contains(beta.Body, leak) {
			t.Errorf("beta's page contains %q", leak)
		}
	}
}

// AC-1.3 (also pins V-1: the router matches the normalised host)
func TestHostMatchingIgnoresCasePortAndTrailingDot(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)

	for _, target := range []string{"http://ACME.localhost/", "http://Acme.LocalHost:8000/", "http://acme.localhost./", "http://acme.localhost.:8000/"} {
		assertStorefrontHome(t, client, target, "Acme Shop")
	}
}

// AC-1.4
func TestTrialAndPastDueTenantsAreServed(t *testing.T) {
	for _, status := range []models.TenantStatus{models.Trial, models.PastDue} {
		t.Run(string(status), func(t *testing.T) {
			client := tests.New(t)
			acmeAndBeta(t, client, tenancytest.WithStatus(status))

			assertStorefrontHome(t, client, "http://acme.localhost/", "Acme Shop")
		})
	}
}

// AC-1.5
func TestNestedLabelsAreNotTenantHosts(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)

	nested := client.Get("http://shop.acme.localhost/").AssertNotFound()
	unknown := client.Get("http://nosuch.localhost/").AssertNotFound()
	if nested.Body != unknown.Body {
		t.Errorf("nested labels answer\n%s\nwant the unknown host's\n%s", nested.Body, unknown.Body)
	}
	if strings.Contains(nested.Body, "Acme Shop") {
		t.Error("the nested host's page names tenant A")
	}
}

// AC-1.7: one tenant's unreachable or behind database never changes another host's response.
func TestAnUnavailableTenantDatabaseDoesNotAffectAnother(t *testing.T) {
	for name, broken := range map[string]tenancytest.Option{"unreachable": tenancytest.Unreachable, "behind": tenancytest.Behind} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			tenancytest.Committed(t, client)
			tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"), broken)
			tenancytest.NewTenant(t, client, tenancytest.Slug("beta"), tenancytest.Named("Beta Academy"))

			var wg sync.WaitGroup
			for range 5 {
				wg.Go(func() {
					assertUnavailablePage(t, client.Get("http://acme.localhost/"), "Acme Shop", "acme")
				})
				wg.Go(func() {
					client.Get("http://beta.localhost/").AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", "Beta Academy")
				})
			}
			wg.Wait()
		})
	}
}

// AC-1.8
func TestStorefrontRedirectsStayOnTheTenantHost(t *testing.T) {
	client := tests.New(t, fixture.Option)
	acmeAndBeta(t, client)

	for target, wantHost := range map[string]string{
		"http://acme.localhost/_fixture/to-home":      "acme.localhost",
		"http://acme.localhost:8000/_fixture/to-home": "acme.localhost:8000",
	} {
		res := client.WithoutRedirects().WithHeader("X-Forwarded-Host", "evil.example").Get(target).AssertFound()

		location, err := url.Parse(res.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		if location.Host != wantHost || (location.Path != "" && location.Path != "/") {
			t.Errorf("%s redirected to %s, want the home page on %s", target, location, wantHost)
		}
	}
}

// AC-6.9, BR-10
func TestASubdomainReservedLaterStillResolves(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	client.Create(factories.ReservedSlug, func(r *models.ReservedSlug) { r.Slug = "acme" })

	assertStorefrontHome(t, client, "http://acme.localhost/", "Acme Shop")
}

// AC-1.6, BR-12: the end user's session cookie is host-only, so a browser sends it to acme.S
// alone; other hosts see a guest, and a replayed cookie is refused by the realm check.
func TestAnEndUserSessionStaysOnItsOwnHost(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, b := acmeAndBeta(t, client)
	tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of A" })
	cookie := config.From(client.Context()).Session.Cookie

	login := client.PostJSON(tenancytest.StorefrontURL(client, a, "/_fixture/login"), fixture.Credentials{Email: "lan@example.com", Password: "password"}).AssertOK()
	session := login.Cookie(cookie)
	if session == nil {
		t.Fatalf("signing in set no %s cookie", cookie)
	}
	if session.Domain != "" {
		t.Errorf("the session cookie's Domain is %q, want a host-only cookie", session.Domain)
	}

	elsewhere := []string{tenancytest.StorefrontURL(client, b, "/_fixture/me"), "http://app.example.com/_fixture/me", "http://admin.example.com/_fixture/me"}
	for _, target := range elsewhere {
		client.NewBrowser().GetJSON(target).AssertNotFound().AssertGuest()
	}
	client.GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertOK().AssertJSONPath("name", "Lan of A")

	for _, target := range elsewhere {
		replay := client.NewBrowser()
		replay.PostJSON(tenancytest.StorefrontURL(client, a, "/_fixture/login"), fixture.Credentials{Email: "lan@example.com", Password: "password"}).AssertOK()
		replay.GetJSON(target).AssertNotFound().AssertGuest()
	}
	client.GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertOK().AssertJSONPath("name", "Lan of A")
}
