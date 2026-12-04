package feature_test

// QA tests for F-002 (tenant resolution). They attack the edges of the requirements: forged and
// malformed hosts, writes on closed hosts, identities that must not enter a back office, the full
// reserved list, production domain validation, and TrustHosts on a served production storefront.

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// AC-1.8, AC-2.3, BR-12, §7 security: forwarded host headers from an untrusted client never pick
// a tenant, and never move a request from one tenant to another.
func TestQAForgedForwardedHostsNeverPickATenant(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	unknown := client.Get("http://nosuch.localhost/")
	leases := countLeases(client)

	forged := map[string]string{
		"X-Forwarded-Host": "acme.localhost",
		"Forwarded":        "host=acme.localhost;proto=http",
	}
	for header, value := range forged {
		for _, target := range []string{"http://evil.example/", "http://nosuch.localhost/", "http://127.0.0.1/"} {
			res := client.WithHeader(header, value).Get(target)
			assertNotFoundPage(t, res, "Acme Shop")
			assertSameBody(t, res, unknown, header+" on "+target)
		}
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("a forged forwarded host entered a tenant %d times", n)
	}

	client.WithHeader("X-Forwarded-Host", "beta.localhost").Get("http://acme.localhost/").
		AssertOK().AssertProp("tenant.name", "Acme Shop").AssertDontSee("Beta Academy")
}

// AC-1.5, AC-2.3, BR-3, NFR performance: malformed and look-alike hosts are unknown, answer the
// same neutral page, and never touch a tenant database.
func TestQAMalformedHostsAreUnknownAndCostNoTenantDatabase(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	unknown := client.Get("http://nosuch.localhost/")
	leases := countLeases(client)

	hosts := []string{
		"acme..localhost",
		"-acme.localhost",
		"acme-.localhost",
		"xn--acme.localhost",
		"ac_me.localhost",
		"acmelocalhost",
		"localhost.acme",
		strings.Repeat("a", 64) + ".localhost",
		strings.Repeat("acme.", 40) + "localhost",
	}
	for _, host := range hosts {
		res := client.Get("http://" + host + "/")
		assertNotFoundPage(t, res, "acme", "Acme Shop")
		assertSameBody(t, res, unknown, host)
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("malformed hosts entered a tenant %d times", n)
	}
}

// QA-BUG-1 regression. BR-3 ignores one trailing dot, and AC-2.3 gives every other host the
// neutral page. The router and the lookup must see the same single normalisation: a host that is
// still not clean after it (two trailing dots, a leading dot) is unknown, on tenant and platform
// hosts alike, while one trailing dot still serves.
func TestQAAHostWithTwoTrailingDotsIsUnknown(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)
	unknown := client.Get("http://nosuch.localhost/")
	leases := countLeases(client)

	hosts := []string{
		"acme.localhost..", "acme.localhost..:8000", "ACME.LocalHost..", "acme.localhost...",
		".acme.localhost", "app.example.com..", "example.com..", "www.example.com..:8000",
	}
	for _, host := range hosts {
		res := client.Get("http://" + host + "/")
		assertNotFoundPage(t, res, "Acme Shop")
		assertSameBody(t, res, unknown, host)
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("unclean hosts entered a tenant %d times", n)
	}

	assertStorefrontHome(t, client, "http://ACME.localhost.:8000/", "Acme Shop")
	client.Get("http://app.example.com./").AssertOK().AssertInertia("Welcome")
}

// BR-1, BR-3, AC-8.1: when the domains differ, a tenant is served only on <slug>.S. The same
// label under P, the bare S, and the local default are unknown hosts.
func TestQAOnlyTheStorefrontDomainServesTenantsWhenDomainsDiffer(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLATFORM_DOMAIN": "platform.example", "STOREFRONT_DOMAIN": "shops.example"}))
	tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"))
	unknown := client.Get("http://nosuch.shops.example/")
	leases := countLeases(client)

	for _, host := range []string{"acme.platform.example", "shops.example", "acme.shops.example.platform.example", "acme.localhost", "app.shops.example"} {
		res := client.Get("http://" + host + "/")
		assertNotFoundPage(t, res, "acme", "Acme Shop", "shops.example", "platform.example")
		assertSameBody(t, res, unknown, host)
	}
	if n := leases.acquired.Load(); n != 0 {
		t.Errorf("hosts outside <slug>.S entered a tenant %d times", n)
	}

	client.Get("http://ACME.shops.example:8443/").AssertOK().AssertProp("tenant.name", "Acme Shop")
}

// AC-2.1, AC-3.4, BR-6: every write method on an unknown or closed host gets the neutral page
// from the gate, never a CSRF error or a session cookie, and writes nothing.
func TestQAWritesOnUnknownAndClosedHostsGetTheNeutralPage(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, _ := acmeAndBeta(t, client)
	setStatus(t, client.Context(), &a, models.Suspended)
	notFound := client.Get("http://nosuch.localhost/")
	unavailable := client.Get("http://acme.localhost/")

	send := map[string]func(target string) *webtest.Response{
		http.MethodPost:   func(target string) *webtest.Response { return client.Post(target, nil) },
		http.MethodPut:    func(target string) *webtest.Response { return client.Put(target, nil) },
		http.MethodPatch:  func(target string) *webtest.Response { return client.Patch(target, nil) },
		http.MethodDelete: func(target string) *webtest.Response { return client.Delete(target) },
	}
	for method, call := range send {
		for target, want := range map[string]string{
			"http://nosuch.localhost/_fixture/storefront-probes": "not found",
			"http://acme.localhost/_fixture/storefront-probes":   "unavailable",
			"http://acme.localhost/":                             "unavailable",
		} {
			res := call(target)
			if want == "not found" {
				assertNotFoundPage(t, res)
				assertSameBody(t, res, notFound, method+" "+target)
			} else {
				assertUnavailablePage(t, res, "acme")
				assertSameBody(t, res, unavailable, method+" "+target)
			}
		}
	}

	setStatus(t, client.Context(), &a, models.Active)
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 0 {
		t.Errorf("A has %d probes after writes on its closed host, want 0", n)
	}
}

// BR-4, AC-3.3: a tenant whose database is missing looks exactly like a suspended tenant.
func TestQAATenantWithoutADatabaseLooksSuspended(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "closed", models.Suspended })
	tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"), tenancytest.WithoutDatabase)

	missing := client.Get("http://acme.localhost/")
	assertUnavailablePage(t, missing, "acme", "Acme Shop")
	assertSameBody(t, missing, client.Get("http://closed.localhost/"), "a tenant without a database")

	client.GetJSON("http://acme.localhost/").AssertServiceUnavailable().AssertExactJSON(map[string]string{"message": unavailableMessage})
}

// AC-2.4, AC-2.5, AC-2.6, AC-3.2: JSON clients get the same neutral answer for every closed or
// hidden status as for an unknown host or a suspension.
func TestQAJSONClientsGetTheSameNeutralAnswerForEveryStatus(t *testing.T) {
	client := tests.New(t)
	notFound := client.GetJSON("http://nosuch.localhost/").AssertNotFound()
	client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = "closed", models.Suspended })
	unavailable := client.GetJSON("http://closed.localhost/").AssertServiceUnavailable()

	cases := map[models.TenantStatus]bool{
		models.Purged:              false,
		models.PendingVerification: false,
		models.PendingApproval:     false,
		models.PendingPayment:      false,
		models.Provisioning:        true,
		models.Cancelled:           true,
	}
	for status, closed := range cases {
		tenant := client.Create(factories.Tenant, func(tenant *models.Tenant) { tenant.Name, tenant.Status = "Secret Name", status })
		res := client.GetJSON(tenancytest.StorefrontURL(client, tenant, "/"))
		want := notFound
		if closed {
			want = unavailable
		}
		assertSameBody(t, res, want, string(status)+" as JSON")
		res.AssertHeader("X-Robots-Tag", "noindex").AssertHeaderMissing("Set-Cookie")
		if strings.Contains(res.Body, tenant.Slug) || strings.Contains(res.Body, "Secret Name") {
			t.Errorf("%s: the JSON answer names the tenant: %s", status, res.Body)
		}
	}
}

// AC-4.3, BR-5 (IDOR): staff with an active membership in B only cannot enter A's back office,
// and get the unknown tenant's 404, while B's back office still opens.
func TestQAStaffOfAnotherTenantGetTheUnknownTenant404(t *testing.T) {
	client := tests.New(t)
	_, b := acmeAndBeta(t, client)
	staff := tenancytest.ActingAsStaff(t, client, b)

	assertLooksUnknown(t, staff, "acme")
	staff.Get(backOffice("/t/beta")).AssertOK().AssertProp("tenant.name", "Beta Academy")
}

// BR-12, AC-1.6: record IDs repeat across databases. An end user of A whose ID equals a staff
// member's central ID signs in on acme.S; replaying that session on the back-office host must not
// make the request run as the staff member.
func TestQAAnEndUserSessionNeverBecomesTheStaffWithTheSameID(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, _ := acmeAndBeta(t, client)
	staff := tenancytest.Staff(t, client, a)
	tenancytest.EndUser(t, client, a, func(u *models.User) { u.ID, u.Email, u.Name = staff.ID, "twin@example.com", "Twin of A" })

	browser := client.NewBrowser()
	browser.PostJSON("http://acme.localhost/_fixture/login", login("twin@example.com")).AssertOK().AssertJSONPath("id", float64(staff.ID))

	page := browser.Get(backOffice("/t/acme")).AssertNotFound()
	if strings.Contains(page.Body, "BackOffice/Home") || strings.Contains(page.Body, "Acme Shop") {
		t.Errorf("the replayed end-user session entered A's back office:\n%s", page.Body)
	}
	browser.GetJSON(backOffice("/_fixture/me")).AssertNotFound().AssertGuest()
}

// BR-12, AC-1.6 (reverse direction): a staff session made on the platform host is a guest on a
// tenant host, and the cookie it sets is host-only.
func TestQAAStaffSessionIsAGuestOnTenantHosts(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, _ := acmeAndBeta(t, client)
	staff := tenancytest.Staff(t, client, a)

	browser := client.NewBrowser()
	signedIn := browser.PostJSON(backOffice("/_fixture/login"), login(staff.Email)).AssertOK()
	if session := signedIn.Cookie(config.From(client.Context()).Session.Cookie); session == nil || session.Domain != "" {
		t.Fatalf("the staff session cookie is %+v, want a host-only cookie", session)
	}
	browser.Get(backOffice("/t/acme")).AssertOK().AssertInertia("BackOffice/Home").AssertProp("tenant.name", "Acme Shop")

	replay := client.NewBrowser()
	replay.PostJSON(backOffice("/_fixture/login"), login(staff.Email)).AssertOK()
	replay.GetJSON("http://acme.localhost/_fixture/me").AssertNotFound().AssertGuest()
}

// AC-6.2, BR-7: every word of the BR-7 starting list is reserved in any letter case, and the
// local demo names are not.
func TestQAEveryWordOfTheStartingListIsReserved(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	words := []string{
		"admin", "app", "api", "www",
		"ingest", "signup", "login", "auth", "sso", "account", "accounts", "billing", "pay", "checkout",
		"mail", "email", "smtp", "imap", "pop", "mx", "ftp", "support", "help", "status", "docs", "blog",
		"cdn", "static", "assets", "media", "files", "console", "dashboard", "root", "system", "internal",
		"staging", "dev", "test", "corevia",
	}
	for _, word := range words {
		for _, name := range []string{word, strings.ToUpper(word)} {
			check, err := tenancy.CheckName(ctx, name)
			if err != nil || check.Availability != tenancy.Reserved {
				t.Errorf("CheckName(%q) = %+v (%v), want reserved", name, check, err)
			}
		}
	}
	for _, name := range []string{"demo", "house"} {
		if check, err := tenancy.CheckName(ctx, name); err != nil || check.Availability != tenancy.Available {
			t.Errorf("CheckName(%q) = %+v (%v), want available", name, check, err)
		}
	}
}

// AC-6.8 end to end: a word added to the reserved list as data blocks the create command, with
// no tenant row and no tenant database.
func TestQATheCreateCommandRefusesAWordAddedToTheList(t *testing.T) {
	client := demoClient(t)
	client.Create(factories.ReservedSlug, func(r *models.ReservedSlug) { r.Slug = "launchpad" })

	client.CommandArgs([]string{"tenants:create", "--slug", "LaunchPad"}).AssertFailed().AssertErrorOutputContains("reserved")
	client.AssertDatabaseCount("core_tenants", 0)
	client.AssertDatabaseCount("core_tenant_databases", 0)
}

// AC-8.2: production refuses more spellings of the local default and malformed values, and names
// the setting each time.
func TestQAProductionRefusesLocalAndMalformedDomains(t *testing.T) {
	cases := map[string]map[string]string{
		"PLATFORM_DOMAIN":   {"PLATFORM_DOMAIN": "LocalHost."},
		"STOREFRONT_DOMAIN": {"STOREFRONT_DOMAIN": "acme.LOCALHOST"},
	}
	for _, value := range []string{"127.0.0.1", "::1", "[::1]", "*.corevia.example", "corevia.example/path", "   ", "corevia..example", ".corevia.example"} {
		cases["PLATFORM_DOMAIN="+value] = map[string]string{"PLATFORM_DOMAIN": value}
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			setting := "PLATFORM_DOMAIN"
			if _, ok := vars["STOREFRONT_DOMAIN"]; ok {
				setting = "STOREFRONT_DOMAIN"
			}
			_, err := services.LoadPlatform(config.NewEnv(productionEnv(vars)))
			if err == nil || !strings.Contains(err.Error(), setting) {
				t.Errorf("LoadPlatform(%v) error = %v, want a refusal naming %s", vars, err, setting)
			}
		})
	}
}

// openSource serves every tenant from the test's central connection, so a production application,
// where tenancytest refuses to run, can still serve a storefront request.
type openSource struct{}

func (openSource) Acquire(ctx context.Context, tenantID int64) (pools.Lease, error) {
	tenant, err := model.Find[models.Tenant](ctx, tenantID)
	if err != nil {
		return pools.Lease{}, err
	}

	return pools.Lease{DB: db.From(ctx), Tenant: tenant, Release: func() {}}, nil
}

// V-2 (review finding #1): in production, a served storefront host passes the replaced TrustHosts
// and reaches the storefront route, while a host under no configured domain gets the neutral 404
// rather than TrustHosts' 400.
func TestQAProductionStorefrontHostsPassTrustedHosts(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_DEBUG": "false", "PLATFORM_DOMAIN": "example.com", "STOREFRONT_DOMAIN": "shops.example"}))
	services.From(client.Context()).TenantPools = openSource{}
	client.Create(factories.Tenant, func(tenant *models.Tenant) {
		tenant.Slug, tenant.Name, tenant.Status = "acme", "Acme Shop", models.Active
	})

	client.Get("http://acme.shops.example/").AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", "Acme Shop")
	client.Get("http://ACME.shops.example:443/").AssertOK().AssertProp("tenant.name", "Acme Shop")
	assertNotFoundPage(t, client.Get("http://acme.example.com/"))
	assertNotFoundPage(t, client.Get("http://acme.shops.example.evil.example/"))
}

// Deployment (ADR-0006): the health check answers on any host, such as a load balancer probing a
// pod's IP address, while the gate still answers every other path there.
func TestQATheHealthCheckAnswersOnAnyHost(t *testing.T) {
	client := tests.New(t)

	for _, host := range []string{"10.0.0.5", "10.0.0.5:8000", "nosuch.localhost", "example.com"} {
		client.Get("http://" + host + "/up").AssertOK()
	}
	assertNotFoundPage(t, client.Get("http://10.0.0.5/"))
}
