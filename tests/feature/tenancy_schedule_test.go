package feature_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/queuetest"

	"app/models"
	"app/tenancy"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

func visited(t *testing.T, ctx context.Context, options ...tenancy.EachOption) []tenancy.ID {
	t.Helper()

	var ids []tenancy.ID
	err := tenancy.Each(ctx, func(ctx context.Context, id tenancy.ID) error {
		ids = append(ids, id)
		return nil
	}, options...)
	if err != nil {
		t.Fatal(err)
	}

	return ids
}

// AC-7.1
func TestAPerTenantTaskRunsOnceForEachEligibleTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Trial))
	tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.PendingPayment))
	tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Cancelled))
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	createProbe(t, inA, "a-1")
	createProbe(t, inB, "b-1")
	createProbe(t, inB, "b-2")
	queued := queuetest.New(client)

	if err := fixture.TouchEveryTenant(client.Context()); err != nil {
		t.Fatal(err)
	}

	pushed := queued.Pushed[fixture.TouchProbes]()
	var ids []tenancy.ID
	for _, job := range pushed {
		ids = append(ids, job.Job.TenantID)
		client.Attempt(job.Job).AssertSucceeded()
	}
	if want := []tenancy.ID{tenancy.ID(a.ID), tenancy.ID(b.ID)}; !slices.Equal(ids, want) {
		t.Fatalf("jobs for tenants %v, want exactly one for A and one for B %v", ids, want)
	}
	for ctx, want := range map[context.Context]string{inA: "saw 1", inB: "saw 2"} {
		if probe, ok := probeBySlug(t, ctx, "scheduled"); !ok || probe.Name != want {
			t.Errorf("scheduled probe = %+v, %v; want %q", probe, ok, want)
		}
	}
}

// AC-7.2
func TestAFailingTenantDoesNotStopTheOthers(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client, tenancytest.Unreachable)
	b := tenancytest.NewTenant(t, client)

	err := tenancy.Each(client.Context(), func(ctx context.Context, id tenancy.ID) error {
		return tenancy.Run(ctx, id, func(ctx context.Context) error {
			createProbe(t, ctx, "nightly")
			return nil
		})
	})

	if _, ok := probeBySlug(t, tenancytest.Context(t, client, b), "nightly"); !ok {
		t.Error("B's unit did not complete")
	}
	if !errors.Is(err, tenancy.ErrUnavailable) || !strings.Contains(err.Error(), "tenant "+tenancy.ID(a.ID).String()+":") {
		t.Errorf("Each = %v, want A's failure tagged with A's ID", err)
	}
	if strings.Contains(err.Error(), "tenant "+tenancy.ID(b.ID).String()+":") {
		t.Errorf("Each = %v, names B, which succeeded", err)
	}
}

// AC-7.3
func TestSuspendedTenantsAreSkippedUnlessIncluded(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	c := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Suspended))
	ctx := client.Context()

	if ids := visited(t, ctx); !slices.Equal(ids, []tenancy.ID{tenancy.ID(a.ID)}) {
		t.Errorf("Each visited %v, want only A (%d)", ids, a.ID)
	}
	if ids := visited(t, ctx, tenancy.IncludeSuspended); !slices.Equal(ids, []tenancy.ID{tenancy.ID(a.ID), tenancy.ID(c.ID)}) {
		t.Errorf("Each with IncludeSuspended visited %v, want A and C", ids)
	}
}

// AC-7.4
func TestAPlatformTaskCannotReadTenantTables(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	createProbe(t, tenancytest.Context(t, client, a), "in-a")

	n, err := countProbesOnThePlatform(client.Context())

	if !tenancy.IsMissingTenant(err) || n != 0 {
		t.Errorf("platform task read %d probes, %v; want it refused for lack of a tenant", n, err)
	}
}

// countProbesOnThePlatform is a platform task: it never enters a tenant.
func countProbesOnThePlatform(ctx context.Context) (int, error) {
	return db.Table(fixture.Table).Count(ctx)
}

// AC-7.5
func TestATenantCommandWithoutATenantExitsNonZero(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	client.Command("fixture:probes-touch").AssertExitCode(1).AssertErrorOutputContains("No tenant is established.")

	for _, tenant := range []models.Tenant{a, b} {
		if n := probeCount(t, tenancytest.Context(t, client, tenant)); n != 0 {
			t.Errorf("tenant %q has %d probes, want 0", tenant.Slug, n)
		}
	}
}

// AC-7.6
func TestATenantCommandChangesOnlyTheNamedTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	createProbe(t, inA, "a-1")
	createProbe(t, inB, "b-1")

	client.Command("fixture:probes-touch --tenant=" + tenancy.ID(a.ID).String()).AssertSuccessful()

	if probe, ok := probeBySlug(t, inA, "command"); !ok || probe.Name != "saw 1" {
		t.Errorf("A's command probe = %+v, %v; want it to have seen A's 1 probe", probe, ok)
	}
	if n := probeCount(t, inB); n != 1 {
		t.Errorf("B has %d probes, want 1", n)
	}
}

func TestEachRefusesToFanOutFromInsideATenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)

	err := tenancy.Each(tenancytest.Context(t, client, a), func(context.Context, tenancy.ID) error {
		t.Error("Each visited a tenant from inside tenant A")
		return nil
	})

	if !errors.Is(err, tenancy.ErrTenantSwitch) {
		t.Errorf("Each inside A = %v, want ErrTenantSwitch", err)
	}
}
