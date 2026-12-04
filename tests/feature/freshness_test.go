package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/models"
	"app/tenancy/tenancytest"
	"app/tests"
)

// freshnessWindow is just past BR-11's 60 seconds.
const freshnessWindow = 61 * time.Second

// AC-9.1
func TestASuspensionTakesEffectWithinAMinute(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)
	assertStorefrontHome(t, client, "http://acme.localhost/", "Acme Shop")

	setStatus(t, client.Context(), &a, models.Suspended)
	client.Travel(freshnessWindow)

	assertUnavailablePage(t, client.Get("http://acme.localhost/"), "Acme Shop")
	client.Get("http://beta.localhost/").AssertOK()
}

// AC-3.5
func TestAReactivatedTenantIsServedAgain(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)
	setStatus(t, client.Context(), &a, models.Suspended)
	assertUnavailablePage(t, client.Get("http://acme.localhost/"))

	setStatus(t, client.Context(), &a, models.Active)
	client.Travel(freshnessWindow)

	assertStorefrontHome(t, client, "http://acme.localhost/", "Acme Shop")
}

// AC-9.2
func TestLosingTheRightToEnterTakesEffectWithinAMinute(t *testing.T) {
	t.Run("membership deactivated", func(t *testing.T) {
		client := tests.New(t)
		a, _ := acmeAndBeta(t, client)
		user := tenancytest.Staff(t, client, a)
		staff := client.ActingAs(&user)
		staff.Get(backOffice("/t/acme")).AssertOK()

		if _, err := db.Table("core_memberships").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"status": models.MembershipDeactivated}); err != nil {
			t.Fatal(err)
		}
		client.Travel(freshnessWindow)

		assertLooksUnknown(t, staff, "acme")
	})

	t.Run("tenant provisioning", func(t *testing.T) {
		client := tests.New(t)
		a, _ := acmeAndBeta(t, client)
		staff := tenancytest.ActingAsStaff(t, client, a)
		staff.Get(backOffice("/t/acme")).AssertOK()

		setStatus(t, client.Context(), &a, models.Provisioning)
		client.Travel(freshnessWindow)

		assertLooksUnknown(t, staff, "acme")
	})
}

// AC-9.3: an unknown answer is cached, yet a tenant created later is reachable within the window,
// on the same application, without a restart.
func TestANewTenantIsReachableWithinAMinute(t *testing.T) {
	client := tests.New(t)
	assertNotFoundPage(t, client.Get("http://newshop.localhost/"))

	tenancytest.NewTenant(t, client, tenancytest.Slug("newshop"), tenancytest.Named("New Shop"))
	client.Travel(freshnessWindow)

	assertStorefrontHome(t, client, "http://newshop.localhost/", "New Shop")
}
