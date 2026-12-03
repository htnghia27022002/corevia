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
