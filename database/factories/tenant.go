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

// ReservedSlug makes a reserved word for a future feature.
var ReservedSlug = factory.New(func(fake *factory.Faker) models.ReservedSlug {
	return models.ReservedSlug{
		Slug:   fmt.Sprintf("r-%s%d", fake.Word(), fake.Unique().Number(1, 9_999_999)),
		Reason: models.ReservedFutureFeature,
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

// DBCluster makes a cluster row for the local PostgreSQL server.
var DBCluster = factory.New(func(fake *factory.Faker) models.DBCluster {
	return models.DBCluster{
		Name: fmt.Sprintf("cluster-%d", fake.Unique().Number(1, 9_999_999)),
		Host: "127.0.0.1",
		Port: 5432,
	}
})

// TenantDatabase makes a ready, current database row for a new tenant on a new cluster.
var TenantDatabase = factory.New(func(fake *factory.Faker) models.TenantDatabase {
	name := fmt.Sprintf("t_%d", fake.Unique().Number(1, 9_999_999))

	return models.TenantDatabase{
		Database:     name,
		Role:         name + "_app",
		SecretRef:    "derived:v1",
		Status:       models.DatabaseReady,
		SchemaStatus: models.SchemaCurrent,
	}
}).For("tenant", Tenant).For("cluster", DBCluster)
