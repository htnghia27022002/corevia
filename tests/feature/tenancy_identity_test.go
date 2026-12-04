package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

func login(email string) fixture.Credentials {
	return fixture.Credentials{Email: email, Password: "password"}
}

func userCount(t *testing.T, ctx context.Context, email string) int {
	t.Helper()

	n, err := db.Table("users").WhereEq("email", email).Count(ctx)
	if err != nil {
		t.Fatalf("count users: %v", err)
	}

	return n
}

// AC-17.1
func TestTheSameEndUserEmailMakesTwoAccountsInTwoTenants(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	inA := tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of A" })
	inB := tenancytest.EndUser(t, client, b, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of B" })

	for _, tc := range []struct {
		tenant models.Tenant
		user   models.User
	}{{a, inA}, {b, inB}} {
		ctx := tenancytest.Context(t, client, tc.tenant)
		if n := userCount(t, ctx, "lan@example.com"); n != 1 {
			t.Errorf("tenant %q has %d accounts for lan@example.com, want 1", tc.tenant.Slug, n)
		}
		stored, err := model.Find[models.User](ctx, tc.user.ID)
		if err != nil || stored.Name != tc.user.Name || stored.Kind != models.EndUser {
			t.Errorf("tenant %q account = %+v, %v; want %q", tc.tenant.Slug, stored, err, tc.user.Name)
		}
	}
	if n := userCount(t, client.Context(), "lan@example.com"); n != 0 {
		t.Errorf("the central users table has %d end users, want 0", n)
	}
}

// AC-17.2
func TestADuplicateEndUserEmailInOneTenantIsRefused(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email = "lan@example.com" })
	inA := tenancytest.Context(t, client, a)

	_, err := factories.User.Create(inA, func(u *models.User) { u.Kind, u.Email = models.EndUser, "lan@example.com" })

	if !db.IsUniqueViolation(err) {
		t.Errorf("second account with the same email: err = %v, want a unique violation", err)
	}
	if n := userCount(t, inA, "lan@example.com"); n != 1 {
		t.Errorf("tenant A has %d accounts, want 1", n)
	}
}

// AC-17.3
func TestEndUserLookupByEmailReturnsOnlyTheTenantsAccount(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of A" })
	tenancytest.EndUser(t, client, b, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of B" })

	found, err := models.Users{}.FindForLogin(tenancytest.Context(t, client, a), "lan@example.com")

	if err != nil || found == nil || found.Name != "Lan of A" {
		t.Errorf("lookup in A = %+v, %v; want A's account", found, err)
	}
}

// AC-17.4
func TestAnEndUserOfTenantAIsUnknownInTenantB(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	lan := tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email, u.Name = "lan@example.com", "Lan of A" })
	// Same ID and password hash in B, so only the realm tells the two apart...
	twin := tenancytest.EndUser(t, client, b, func(u *models.User) { u.ID, u.Email, u.Name = lan.ID, "other@example.com", "User of B" })
	if twin.ID != lan.ID {
		t.Fatalf("B's end user has ID %d, want A's ID %d", twin.ID, lan.ID)
	}
	aDatabase := currentDatabaseOf(t, tenancytest.Context(t, client, a))

	client.PostJSON(tenancytest.StorefrontURL(client, a, "/_fixture/login"), login("lan@example.com")).AssertOK()
	client.GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertOK().
		AssertJSONPath("name", "Lan of A").AssertJSONPath("database", aDatabase)

	client.GetJSON(tenancytest.StorefrontURL(client, b, "/_fixture/me")).AssertNotFound().AssertGuest()

	client.GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertNotFound()
}

// AC-17.5
func TestStaffWithoutAMembershipGet404(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	createProbe(t, tenancytest.Context(t, client, b), "in-b")
	staff := tenancytest.ActingAsStaff(t, client, a)

	staff.GetJSON(probesURL(b)).AssertNotFound()
	staff.GetJSON(probesURL(b, 1)).AssertNotFound()
	staff.PostJSON(probesURL(b), fixture.NewProbe{Slug: "from-a-staff", Name: "x"}).AssertNotFound()

	staff.GetJSON(probesURL(a)).AssertOK()
	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 1 {
		t.Errorf("B has %d probes, want 1", n)
	}
}

// AC-17.6
func TestStaffWithTwoMembershipsSeeEachTenantSeparately(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	createProbe(t, tenancytest.Context(t, client, a), "in-a")
	createProbe(t, tenancytest.Context(t, client, b), "in-b")
	staff := tenancytest.ActingAsStaff(t, client, a, b)

	staff.GetJSON(probesURL(a)).AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.slug", "in-a")
	staff.GetJSON(probesURL(b)).AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.slug", "in-b")
}

// AC-17.7
func TestInvitedOrDeactivatedMembershipsGet404(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	createProbe(t, tenancytest.Context(t, client, a), "in-a")
	without := tenancytest.ActingAsStaff(t, client).GetJSON(probesURL(a)).AssertNotFound()

	for _, status := range []models.MembershipStatus{models.MembershipInvited, models.MembershipDeactivated} {
		user := tenancytest.Staff(t, client, a)
		if _, err := db.Table("core_memberships").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"status": status}); err != nil {
			t.Fatal(err)
		}

		res := client.ActingAs(&user).GetJSON(probesURL(a)).AssertNotFound()
		if string(res.Body) != string(without.Body) {
			t.Errorf("%s membership: body %s, want the no-membership body %s", status, res.Body, without.Body)
		}
	}
}

// AC-17.9
func TestStaffAndEndUserWithTheSameEmailStayDistinct(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	staff := client.Create(factories.StaffUser, func(u *models.User) { u.Email, u.Name = "minh@example.com", "Minh (staff)" })
	tenancytest.EndUser(t, client, a, func(u *models.User) { u.Email, u.Name = "minh@example.com", "Minh (end user)" })

	central, err := models.Users{}.FindForLogin(client.Context(), "minh@example.com")
	if err != nil || central == nil || central.ID != staff.ID || central.Kind != models.Staff {
		t.Errorf("central lookup = %+v, %v; want the staff identity", central, err)
	}
	inA, err := models.Users{}.FindForLogin(tenancytest.Context(t, client, a), "minh@example.com")
	if err != nil || inA == nil || inA.Kind != models.EndUser || inA.Name != "Minh (end user)" {
		t.Errorf("tenant A lookup = %+v, %v; want A's end user", inA, err)
	}

	endUser := client.NewBrowser()
	endUser.PostJSON(tenancytest.StorefrontURL(client, a, "/_fixture/login"), login("minh@example.com")).AssertOK().AssertJSONPath("kind", "end_user")
	endUser.GetJSON("/_fixture/me").AssertNotFound().AssertGuest()

	staffBrowser := client.NewBrowser()
	staffBrowser.PostJSON("/_fixture/login", login("minh@example.com")).AssertOK().AssertJSONPath("kind", "staff")
	staffBrowser.GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertNotFound().AssertGuest()
	staffBrowser.GetJSON("/_fixture/me").AssertNotFound()

	client.ActingAs(&staff).GetJSON(tenancytest.StorefrontURL(client, a, "/_fixture/me")).AssertNotFound()
}

// AC-17.10
func TestOperatorsGet404InEveryTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	operator := tenancytest.Staff(t, client, a, b)
	if _, err := db.Table("users").WhereEq("id", operator.ID).Update(client.Context(), db.Values{"kind": models.Operator}); err != nil {
		t.Fatal(err)
	}
	operator.Kind = models.Operator

	for _, tenant := range []models.Tenant{a, b} {
		client.ActingAs(&operator).GetJSON(probesURL(tenant)).AssertNotFound()
	}
}

// AC-17.8
func TestADuplicateStaffEmailIsRefused(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.Create(factories.StaffUser, func(user *models.User) { user.Email = "minh@example.com" })

	_, err := factories.StaffUser.Create(ctx, func(user *models.User) { user.Email = "minh@example.com" })
	if !db.IsUniqueViolation(err) {
		t.Fatalf("second staff identity with the same email: err = %v, want a unique violation", err)
	}

	operator := client.Create(factories.StaffUser, func(user *models.User) {
		user.Email = "minh@example.com"
		user.Kind = models.Operator
	})
	if operator.Kind != models.Operator {
		t.Errorf("operator kind = %q, want %q", operator.Kind, models.Operator)
	}
	client.AssertDatabaseCount("users", 2)
}

func TestCentralUsersAreStaffByDefaultAndNeverEndUsers(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	staff := client.Create(factories.User)
	if staff.Kind != models.Staff {
		t.Errorf("default kind = %q, want %q", staff.Kind, models.Staff)
	}

	_, err := factories.User.Create(ctx, func(user *models.User) { user.Kind = models.EndUser })
	if err == nil {
		t.Error("an end user was stored in the central users table")
	}
}

func currentDatabaseOf(t *testing.T, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatalf("current_database: %v", err)
	}

	return name
}

// AC-20.2: the tenant users table is covered by the database-only form.
func TestTenantUsersAreIsolated(t *testing.T) {
	client := tests.New(t)

	tenancytest.AssertIsolated(t, client, tenancytest.Resource{Table: "users", Create: createEndUser})
}
