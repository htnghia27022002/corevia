package factories

import (
	"fmt"

	"go.laravel.com/factory"

	"app/models"
)

// Tenant makes an active registry entry without a database row.
var Tenant = factory.New(func(fake *factory.Faker) models.Tenant {
	return models.Tenant{
		Slug:   fmt.Sprintf("t-%s%d", fake.Word(), fake.Unique().Number(1, 9_999_999)),
		Name:   fake.Company(),
		Status: models.Active,
	}
})

// StaffUser makes a central staff identity.
var StaffUser = User.State(func(_ *factory.Faker, user *models.User) {
	user.Kind = models.Staff
})

// Membership makes an active admin membership of a new staff user in a new tenant.
var Membership = factory.New(func(fake *factory.Faker) models.Membership {
	return models.Membership{
		Role:     models.AdminRole,
		Status:   models.MembershipActive,
		JoinedAt: new(fake.Now()),
	}
}).For("tenant", Tenant).For("user", StaffUser)

func House(_ *factory.Faker, tenant *models.Tenant) {
	tenant.IsHouse = true
}
