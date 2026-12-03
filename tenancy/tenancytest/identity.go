package tenancytest

import (
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
)

// Staff creates a central staff identity with an active membership in each of tenants.
func Staff(t testing.TB, client *laraveltest.Client, tenants ...models.Tenant) models.User {
	t.Helper()

	ctx := client.Context()
	user, err := factories.StaffUser.Create(ctx)
	if err != nil {
		t.Fatalf("tenancytest: creating a staff identity: %v", err)
	}
	for _, tenant := range tenants {
		membership := models.Membership{
			TenantID: tenant.ID, UserID: user.ID, Role: models.AdminRole,
			Status: models.MembershipActive, JoinedAt: new(date.Now(ctx)),
		}
		if err := model.Create(ctx, &membership); err != nil {
			t.Fatalf("tenancytest: adding staff %d to tenant %q: %v", user.ID, tenant.Slug, err)
		}
	}

	return user
}

// ActingAsStaff returns a copy of client acting as a new staff identity with an active
// membership in each of tenants. Staff sessions are central, so ActingAs needs no realm (D-8).
func ActingAsStaff(t testing.TB, client *laraveltest.Client, tenants ...models.Tenant) *laraveltest.Client {
	t.Helper()

	user := Staff(t, client, tenants...)

	return client.ActingAs(&user)
}

// EndUser creates an end-user account in tenant's own users table. Its password is "password".
func EndUser(t testing.TB, client *laraveltest.Client, tenant models.Tenant, edits ...func(*models.User)) models.User {
	t.Helper()

	user, err := factories.User.Create(Context(t, client, tenant), append([]func(*models.User){func(user *models.User) {
		user.Kind = models.EndUser
	}}, edits...)...)
	if err != nil {
		t.Fatalf("tenancytest: creating an end user in tenant %q: %v", tenant.Slug, err)
	}

	return user
}
