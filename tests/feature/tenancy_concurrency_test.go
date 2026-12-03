package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// singleConnectionClient is committed mode on real pools of one connection per tenant database.
func singleConnectionClient(t *testing.T) *laraveltest.Client {
	t.Helper()

	client := tests.New(t, fixture.Option, laraveltest.Env(map[string]string{"TENANT_DB_MAX_CONNECTIONS": "1"}))
	tenancytest.Committed(t, client)
	registry, ok := services.From(client.Context()).TenantPools.(*pools.Registry)
	if !ok || registry.Config().MaxConnections != 1 {
		t.Fatalf("tenant pools = %T, want the registry with one connection per tenant database", services.From(client.Context()).TenantPools)
	}

	return client
}

// AC-5.3
func TestConcurrentDuplicateSlugsStoreExactlyOne(t *testing.T) {
	client := singleConnectionClient(t)
	a := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a)

	for round := range 3 {
		slug := fmt.Sprintf("summer-sale-%d", round)
		statuses := make([]int, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Go(func() {
				statuses[i] = staff.PostJSON(probesURL(a), fixture.NewProbe{Slug: slug, Name: "concurrent"}).Status
			})
		}
		wg.Wait()

		slices.Sort(statuses)
		if !slices.Equal(statuses, []int{http.StatusCreated, http.StatusUnprocessableEntity}) {
			t.Errorf("round %d: statuses = %v, want one 201 and one 422", round, statuses)
		}
		n, err := db.Table(fixture.Table).WhereEq("slug", slug).Count(tenancytest.Context(t, client, a))
		if err != nil || n != 1 {
			t.Errorf("round %d: %d probes with the slug, %v; want 1", round, n, err)
		}
	}
}

// AC-14.1
func TestThousandInterleavedUnitsNeverReadAcrossTenants(t *testing.T) {
	client := singleConnectionClient(t)
	tenants := []models.Tenant{tenancytest.NewTenant(t, client), tenancytest.NewTenant(t, client), tenancytest.NewTenant(t, client)}
	databases := make([]string, len(tenants))
	for i, tenant := range tenants {
		ctx := tenancytest.Context(t, client, tenant)
		databases[i] = currentDatabaseOf(t, ctx)
		for n := range 3 {
			createProbeNamed(t, ctx, fmt.Sprintf("%s-%d", tenant.Slug, n), tenant.Slug)
		}
	}

	var crossReads, failures atomic.Int64
	var wg sync.WaitGroup
	slots := make(chan struct{}, 24)
	ctx := client.Context()
	for unit := range 1000 {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			i := unit % len(tenants)
			err := tenancy.Run(ctx, tenancy.ID(tenants[i].ID), func(ctx context.Context) error {
				names, err := db.Select[string](ctx, "select distinct name from "+fixture.Table)
				if err != nil {
					return err
				}
				database, err := db.SelectOne[string](ctx, "select current_database()")
				if err != nil {
					return err
				}
				if database != databases[i] || !slices.Equal(names, []string{tenants[i].Slug}) {
					crossReads.Add(1)
				}
				return nil
			})
			if err != nil {
				failures.Add(1)
				t.Errorf("unit %d for tenant %q: %v", unit, tenants[i].Slug, err)
			}
		})
	}
	wg.Wait()

	if n := crossReads.Load(); n != 0 {
		t.Errorf("%d of 1000 units read another tenant's rows or database", n)
	}
	if n := failures.Load(); n != 0 {
		t.Errorf("%d of 1000 units failed", n)
	}
}

// AC-14.2
func TestAUnitWithoutATenantAfterATenantUnitIsRefused(t *testing.T) {
	client := singleConnectionClient(t)
	a := tenancytest.NewTenant(t, client)
	ctx := client.Context()
	central := currentDatabaseOf(t, ctx)

	err := tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
		createProbe(t, ctx, "in-a")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	n, err := db.Table(fixture.Table).Count(ctx)
	if !tenancy.IsMissingTenant(err) || n != 0 {
		t.Errorf("the next unit without a tenant read %d probes, %v; want it refused", n, err)
	}
	if database := currentDatabaseOf(t, ctx); database != central {
		t.Errorf("the next unit without a tenant runs on %s, want the central database %s", database, central)
	}
	if _, ok := tenancy.FromContext(ctx); ok {
		t.Error("the tenant leaked into the next unit's context")
	}
}

// AC-14.3
func TestAFailedUnitDoesNotLeakIntoTheNextTenantsUnit(t *testing.T) {
	client := singleConnectionClient(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	ctx := client.Context()
	createProbe(t, tenancytest.Context(t, client, b), "in-b")
	bDatabase := currentDatabaseOf(t, tenancytest.Context(t, client, b))
	boom := errors.New("the unit failed")

	err := tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
		return db.Transaction(ctx, func(ctx context.Context) error {
			createProbe(t, ctx, "rolled-back")
			if _, err := db.Exec(ctx, "select * from a_table_that_does_not_exist"); err == nil {
				t.Error("the failing statement succeeded")
			}
			return boom
		})
	})
	if !errors.Is(err, boom) {
		t.Fatalf("A's unit = %v, want its own failure", err)
	}

	err = tenancy.Run(ctx, tenancy.ID(b.ID), func(ctx context.Context) error {
		if database := currentDatabaseOf(t, ctx); database != bDatabase {
			t.Errorf("B's unit runs on %s, want %s", database, bDatabase)
		}
		names, err := db.Select[string](ctx, "select slug from "+fixture.Table)
		if err != nil || !slices.Equal(names, []string{"in-b"}) {
			t.Errorf("B's unit sees %v, %v; want only B's probe", names, err)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
		n, err := db.Table(fixture.Table).Count(ctx)
		if err != nil || n != 0 {
			t.Errorf("A's next unit sees %d probes, %v; want the failed unit rolled back on a usable connection", n, err)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func createProbeNamed(t *testing.T, ctx context.Context, slug, name string) {
	t.Helper()

	if err := model.Create(ctx, &fixture.Probe{Slug: slug, Name: name}); err != nil {
		t.Fatalf("create probe %q: %v", slug, err)
	}
}
