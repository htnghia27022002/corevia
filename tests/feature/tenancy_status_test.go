package feature_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/tenancy"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

func setStatus(t *testing.T, ctx context.Context, tenant *models.Tenant, status models.TenantStatus) {
	t.Helper()

	tenant.Status = status
	if err := model.Save(ctx, tenant); err != nil {
		t.Fatalf("setting tenant %q to %s: %v", tenant.Slug, status, err)
	}
}

func probesNamed(t *testing.T, ctx context.Context, name string) int {
	t.Helper()

	n, err := db.Table(fixture.Table).WhereEq("name", name).Count(ctx)
	if err != nil {
		t.Fatalf("count probes named %q: %v", name, err)
	}

	return n
}

func tableSnapshot(t *testing.T, ctx context.Context, table string) string {
	t.Helper()

	rows, err := db.SelectOne[string](ctx, "select coalesce(json_agg(r order by r.id)::text, '') from "+table+" r")
	if err != nil {
		t.Fatalf("snapshot of %s: %v", table, err)
	}

	return rows
}

// assertInvisibleToB checks that B's context sees none of A's marked rows after A's status changes.
func assertInvisibleToB(t *testing.T, status models.TenantStatus) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	for _, slug := range []string{"a-1", "a-2"} {
		createProbeNamed(t, tenancytest.Context(t, client, a), slug, "a's row")
	}
	inB := tenancytest.Context(t, client, b)
	createProbe(t, inB, "b-1")

	setStatus(t, client.Context(), &a, status)

	if n := probesNamed(t, inB, "a's row"); n != 0 {
		t.Errorf("B sees %d of %s tenant A's rows, want 0", n, status)
	}
	if n := probeCount(t, inB); n != 1 {
		t.Errorf("B sees %d probes, want its own 1", n)
	}
}

// AC-15.1
func TestASuspendedTenantsRowsStayInvisibleToOthers(t *testing.T) {
	assertInvisibleToB(t, models.Suspended)
}

// AC-15.2
func TestACancelledTenantsRowsStayInvisibleToOthers(t *testing.T) {
	assertInvisibleToB(t, models.Cancelled)
}

// AC-15.3
func TestAPurgedTenantCannotBeEntered(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	createProbeNamed(t, tenancytest.Context(t, client, a), "a-1", "a's row")
	staff := tenancytest.ActingAsStaff(t, client, a, b)

	setStatus(t, client.Context(), &a, models.Purged)

	entered := false
	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(context.Context) error {
		entered = true
		return nil
	})
	if entered || !errors.Is(err, tenancy.ErrUnknownTenant) {
		t.Errorf("entering purged A = %v, entered = %v; want ErrUnknownTenant", err, entered)
	}
	staff.GetJSON(probesURL(a)).AssertNotFound()
	if n := probesNamed(t, tenancytest.Context(t, client, b), "a's row"); n != 0 {
		t.Errorf("B sees %d of purged A's rows, want 0", n)
	}
}

// AC-15.4
func TestAStatusChangeDoesNotTouchTenantData(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	tenancytest.EndUser(t, client, a)
	for _, slug := range []string{"a-1", "a-2", "a-3"} {
		createProbe(t, tenancytest.Context(t, client, a), slug)
	}
	before := map[string]string{}
	for _, table := range []string{fixture.Table, "users"} {
		before[table] = tableSnapshot(t, tenancytest.Context(t, client, a), table)
	}

	for _, status := range []models.TenantStatus{models.Suspended, models.PastDue, models.Cancelled, models.Active} {
		setStatus(t, client.Context(), &a, status)

		for table, rows := range before {
			if after := tableSnapshot(t, tenancytest.Context(t, client, a), table); after != rows {
				t.Errorf("after the change to %s, A's %s changed:\nbefore %s\nafter  %s", status, table, rows, after)
			}
		}
	}
}

// AC-16.1
func TestTheHouseTenantIsIsolatedBothWays(t *testing.T) {
	client := tests.New(t, fixture.Option)
	house := tenancytest.NewTenant(t, client, tenancytest.House)
	a := tenancytest.NewTenant(t, client)

	tenancytest.AssertIsolated(t, client, probeResource(), tenancytest.Between(house, a))
}

// AC-16.2
func TestHouseTenantRowsAreRefusedWithoutATenant(t *testing.T) {
	client := tests.New(t)
	house := tenancytest.NewTenant(t, client, tenancytest.House)
	createProbe(t, tenancytest.Context(t, client, house), "house-row")
	endUser := tenancytest.EndUser(t, client, house)
	ctx := client.Context()

	n, err := db.Table(fixture.Table).Count(ctx)
	if !tenancy.IsMissingTenant(err) || n != 0 {
		t.Errorf("reading probes without a tenant = %d, %v; want it refused", n, err)
	}
	// users is dual-homed (C-9): without a tenant it is the central table, never the house's end users...
	if n := userCount(t, ctx, endUser.Email); n != 0 {
		t.Errorf("the house tenant's end user is visible without a tenant (%d rows)", n)
	}
}
