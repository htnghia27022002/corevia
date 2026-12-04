package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// backOffice is the absolute URL of path on the back-office host, app.<PLATFORM_DOMAIN>.
func backOffice(path string) string {
	return "http://app.example.com" + path
}

// assertLooksUnknown checks that the response for slug's back office is the 404 of an unknown
// tenant. The HTML page echoes its own URL, so the requested path is the only allowed difference;
// the JSON bodies are compared byte for byte (AC-4.3, AC-4.7).
func assertLooksUnknown(t *testing.T, client *laraveltest.Client, slug string) {
	t.Helper()

	page := client.Get(backOffice("/t/" + slug)).AssertNotFound()
	unknown := client.Get(backOffice("/t/nosuch")).AssertNotFound()
	if withoutPath(page, "/t/"+slug) != withoutPath(unknown, "/t/nosuch") {
		t.Errorf("/t/%s answers\n%s\nwant the unknown tenant's\n%s", slug, page.Body, unknown.Body)
	}
	if strings.Contains(page.Body, "Acme Shop") {
		t.Errorf("/t/%s names the tenant", slug)
	}

	asJSON := client.GetJSON(backOffice("/t/" + slug)).AssertNotFound()
	unknownJSON := client.GetJSON(backOffice("/t/nosuch")).AssertNotFound()
	if asJSON.Body != unknownJSON.Body {
		t.Errorf("/t/%s answers JSON %s, want %s", slug, asJSON.Body, unknownJSON.Body)
	}
}

func withoutPath(res *webtest.Response, path string) string {
	return strings.ReplaceAll(res.Body, path, "/t/{tenant}")
}

// AC-4.1
func TestStaffEnterTheBackOfficeOfTheirTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a, b := acmeAndBeta(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a)

	staff.Get(backOffice("/t/acme")).AssertOK().AssertInertia("BackOffice/Home").AssertProp("tenant.name", "Acme Shop")

	staff.PostJSON(backOffice("/_fixture/t/acme/probes"), fixture.NewProbe{Slug: "from-staff", Name: "x"}).AssertCreated()
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 1 {
		t.Errorf("A has %d probes, want 1", n)
	}
	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 0 {
		t.Errorf("B has %d probes, want 0", n)
	}
}

// AC-4.2
func TestStaffOfTwoTenantsSeeEachTenantOnItsOwnPath(t *testing.T) {
	client := tests.New(t)
	a, b := acmeAndBeta(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)

	acme := staff.Get(backOffice("/t/acme")).AssertOK().AssertProp("tenant.name", "Acme Shop")
	beta := staff.Get(backOffice("/t/beta")).AssertOK().AssertProp("tenant.name", "Beta Academy")
	if strings.Contains(acme.Body, "Beta Academy") || strings.Contains(beta.Body, "Acme Shop") {
		t.Error("a back-office page names the other tenant")
	}
}

// AC-4.3
func TestStaffWithoutAMembershipGetTheSame404AsAnUnknownTenant(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)

	assertLooksUnknown(t, tenancytest.ActingAsStaff(t, client), "acme")
}

// AC-4.4
func TestInvitedAndDeactivatedMembershipsLookUnknown(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)

	for _, status := range []models.MembershipStatus{models.MembershipInvited, models.MembershipDeactivated} {
		t.Run(string(status), func(t *testing.T) {
			user := tenancytest.Staff(t, client, a)
			if _, err := db.Table("core_memberships").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"status": status}); err != nil {
				t.Fatal(err)
			}

			assertLooksUnknown(t, client.ActingAs(&user), "acme")
		})
	}
}

// AC-4.5
func TestTenantsThatCannotBeEnteredLookUnknown(t *testing.T) {
	statuses := []models.TenantStatus{models.PendingVerification, models.PendingApproval, models.PendingPayment, models.Provisioning, models.Purged}
	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			client := tests.New(t)
			a, _ := acmeAndBeta(t, client)
			staff := tenancytest.ActingAsStaff(t, client, a)
			setStatus(t, client.Context(), &a, status)

			assertLooksUnknown(t, staff, "acme")
		})
	}
}

// AC-4.6
func TestOpenSuspendedAndCancelledTenantsAreEntered(t *testing.T) {
	statuses := []models.TenantStatus{models.Trial, models.PastDue, models.Suspended, models.Cancelled}
	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			client := tests.New(t)
			a, _ := acmeAndBeta(t, client)
			staff := tenancytest.ActingAsStaff(t, client, a)
			setStatus(t, client.Context(), &a, status)

			staff.Get(backOffice("/t/acme")).AssertOK().AssertInertia("BackOffice/Home").AssertProp("tenant.name", "Acme Shop")
		})
	}
}

// AC-4.7
func TestGuestsGetTheSameResponseForAnyTenant(t *testing.T) {
	client := tests.New(t)
	acmeAndBeta(t, client)

	assertLooksUnknown(t, client, "acme")
	client.Get(backOffice("/t/acme")).AssertGuest()
}

// AC-4.8
func TestOperatorsNeverEnterABackOffice(t *testing.T) {
	client := tests.New(t)
	a, b := acmeAndBeta(t, client)
	operator := tenancytest.Staff(t, client, a, b)
	if _, err := db.Table("users").WhereEq("id", operator.ID).Update(client.Context(), db.Values{"kind": models.Operator}); err != nil {
		t.Fatal(err)
	}
	operator.Kind = models.Operator

	assertLooksUnknown(t, client.ActingAs(&operator), "acme")
}

// AC-4.9
func TestTheBackOfficeIsOnlyOnTheBackOfficeHost(t *testing.T) {
	client := tests.New(t)
	a, _ := acmeAndBeta(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a)

	for _, target := range []string{tenancytest.StorefrontURL(client, a, "/t/acme"), "http://admin.example.com/t/acme", "http://example.com/t/acme", "http://www.example.com/t/acme"} {
		res := staff.Get(target).AssertNotFound()
		if res.Body != "" && strings.Contains(res.Body, "BackOffice/Home") {
			t.Errorf("%s rendered the back office", target)
		}
	}
}
