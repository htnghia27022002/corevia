package orders

import (
	"context"

	database "go.laravel.com/db"

	"app/models"
	"app/tenancy"
	"app/tenancy/pools"
)

var _, _ = database.Open(database.Config{}, nil)

func Report(ctx context.Context) {
	_ = database.Connection(ctx, "central")
	_ = tenancy.Central(ctx)
	_ = models.Tenant{}
	_ = pools.Lease{}
}
