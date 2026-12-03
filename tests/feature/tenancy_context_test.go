package feature_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/models"
	"app/tenancy"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

func createProbe(t *testing.T, ctx context.Context, slug string) fixture.Probe {
	t.Helper()

	probe := fixture.Probe{Slug: slug, Name: slug}
	if err := model.Create(ctx, &probe); err != nil {
		t.Fatalf("create probe %q: %v", slug, err)
	}

	return probe
}

func probeCount(t *testing.T, ctx context.Context) int {
	t.Helper()

	n, err := db.Table(fixture.Table).Count(ctx)
	if err != nil {
		t.Fatalf("count probes: %v", err)
	}

	return n
}

// AC-1.1
func TestRecordsCreatedInATenantAreStoredOnlyInItsDatabase(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	inB := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))

	createProbe(t, inA, "only-in-a")

	if n := probeCount(t, inA); n != 1 {
		t.Errorf("A has %d probes, want 1", n)
	}
	if n := probeCount(t, inB); n != 0 {
		t.Errorf("B has %d probes, want 0", n)
	}
	if has, err := schema.HasTable(client.Context(), fixture.Table); err != nil || has {
		t.Errorf("central database has the tenant table: %v, %v", has, err)
	}
}

// AC-1.4
func TestCurrentTenantIsTheTenantOfTheUnit(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	tenancytest.NewTenant(t, client)

	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		id, ok := tenancy.FromContext(ctx)
		current, err := tenancy.Current(ctx)
		if !ok || id != tenancy.ID(a.ID) || err != nil || current.ID != a.ID {
			t.Errorf("FromContext = %d, %v; Current = %d, %v; want tenant A (%d)", id, ok, current.ID, err, a.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// AC-1.5
func TestNoTenantContextAnswersNone(t *testing.T) {
	client := tests.New(t)
	tenants := []models.Tenant{tenancytest.NewTenant(t, client), tenancytest.NewTenant(t, client, tenancytest.House)}

	id, ok := tenancy.FromContext(client.Context())

	if ok || id != tenancy.None {
		t.Errorf("FromContext without a tenant = %d, %v; want None, false", id, ok)
	}
	for _, tenant := range tenants {
		if tenancy.ID(tenant.ID) == id {
			t.Errorf("tenant %q (house %v) equals the no-tenant answer", tenant.Slug, tenant.IsHouse)
		}
	}
	if _, err := tenancy.Current(client.Context()); !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("Current without a tenant = %v, want ErrNoTenant", err)
	}
}

// AC-1.6
func TestEnteringAnotherTenantInsideAUnitFails(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		return tenancy.Run(ctx, tenancy.ID(b.ID), func(ctx context.Context) error {
			_, err := db.Table(fixture.Table).Count(ctx)
			createProbe(t, ctx, "written-in-b")
			return err
		})
	})

	if !errors.Is(err, tenancy.ErrTenantSwitch) {
		t.Errorf("entering B inside A = %v, want ErrTenantSwitch", err)
	}
	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 0 {
		t.Errorf("B has %d probes, want 0", n)
	}
}

// AC-2.1
func TestReadingATenantTableWithoutATenantIsRefused(t *testing.T) {
	client := tests.New(t)
	createProbe(t, tenancytest.Context(t, client, tenancytest.NewTenant(t, client)), "a")
	createProbe(t, tenancytest.Context(t, client, tenancytest.NewTenant(t, client)), "b")

	probes, err := model.Query[fixture.Probe]().Get(client.Context())

	if !tenancy.IsMissingTenant(err) || len(probes) != 0 {
		t.Errorf("read without a tenant = %d rows, %v; want a missing-tenant refusal and no rows", len(probes), err)
	}
}

// AC-2.2
func TestWritingATenantTableWithoutATenantIsRefused(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	inB := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))

	err := model.Create(client.Context(), &fixture.Probe{Slug: "no-tenant", Name: "no tenant"})

	if !tenancy.IsMissingTenant(err) {
		t.Errorf("write without a tenant = %v, want a missing-tenant refusal", err)
	}
	if probeCount(t, inA) != 0 || probeCount(t, inB) != 0 {
		t.Error("the write landed in a tenant database")
	}
}

// AC-2.3
func TestUpdatingOrDeletingByIDWithoutATenantIsRefused(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	probe := createProbe(t, inA, "kept")
	central := client.Context()

	_, errUpdate := model.Query[fixture.Probe]().WhereEq("id", probe.ID).Update(central, db.Values{"name": "changed"})
	_, errDelete := model.Query[fixture.Probe]().WhereEq("id", probe.ID).Delete(central)

	if !tenancy.IsMissingTenant(errUpdate) || !tenancy.IsMissingTenant(errDelete) {
		t.Errorf("update = %v, delete = %v; want missing-tenant refusals", errUpdate, errDelete)
	}
	kept, err := model.Find[fixture.Probe](inA, probe.ID)
	if err != nil || kept.Name != "kept" {
		t.Errorf("probe after the refused writes = %+v, %v", kept, err)
	}
}

// AC-2.5
func TestPlatformCodeReadsTheRegistryWithoutATenant(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)

	tenant, err := model.Find[models.Tenant](client.Context(), a.ID)
	if err != nil || tenant.Slug != a.Slug {
		t.Errorf("registry read without a tenant = %+v, %v", tenant, err)
	}

	err = tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		_, err := model.Find[models.Tenant](tenancy.Central(ctx), a.ID)
		return err
	})
	if err != nil {
		t.Errorf("registry read through Central inside a unit: %v", err)
	}
}

// AC-4.1
func TestRawReadsInTenantBSeeNoneOfTenantAsRows(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	inB := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	createProbe(t, inA, "a-1")
	createProbe(t, inA, "a-2")

	viaModel, errModel := model.Query[fixture.Probe]().Get(inB)
	viaBuilder, errBuilder := db.Table(fixture.Table).Count(inB)
	viaRaw, errRaw := db.Select[fixture.Probe](inB, "select * from isolation_probes")

	if errModel != nil || errBuilder != nil || errRaw != nil {
		t.Fatal(errModel, errBuilder, errRaw)
	}
	if len(viaModel) != 0 || viaBuilder != 0 || len(viaRaw) != 0 {
		t.Errorf("B saw A's rows: model %d, builder %d, raw %d", len(viaModel), viaBuilder, len(viaRaw))
	}
}

// AC-4.2
func TestRawWritesInTenantBLandOnlyInTenantB(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	inB := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	createProbe(t, inA, "a")

	if _, err := db.Exec(inB, "insert into isolation_probes (slug, name, created_at, updated_at) values ('raw', 'raw', now(), now())"); err != nil {
		t.Fatal(err)
	}

	if a, b := probeCount(t, inA), probeCount(t, inB); a != 1 || b != 1 {
		t.Errorf("A has %d probes, B has %d; want 1 and 1", a, b)
	}
}

// AC-4.3
func TestRawUpdateOrDeleteByTenantAsIDLeavesTenantAUnchanged(t *testing.T) {
	client := tests.New(t)
	inA := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	inB := tenancytest.Context(t, client, tenancytest.NewTenant(t, client))
	for _, ctx := range []context.Context{inA, inB} {
		if _, err := db.Exec(ctx, "insert into isolation_probes (id, slug, name, created_at, updated_at) values (7, 'same-id', 'original', now(), now())"); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := db.Exec(inB, "update isolation_probes set name = 'changed' where id = 7"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(inB, "delete from isolation_probes where id = 7"); err != nil {
		t.Fatal(err)
	}

	r, err := model.Find[fixture.Probe](inA, 7)
	if err != nil || r.Name != "original" {
		t.Errorf("A's record 7 = %+v, %v; want it unchanged", r, err)
	}
	if n := probeCount(t, inB); n != 0 {
		t.Errorf("B has %d probes, want 0 after its delete", n)
	}
}

// AC-4.7
func TestRawStatementWithoutATenantFails(t *testing.T) {
	client := tests.New(t)
	createProbe(t, tenancytest.Context(t, client, tenancytest.NewTenant(t, client)), "a")

	rows, err := db.Select[fixture.Probe](client.Context(), "select * from isolation_probes")

	if !tenancy.IsMissingTenant(err) || len(rows) != 0 {
		t.Errorf("raw select without a tenant = %d rows, %v; want a missing-tenant refusal", len(rows), err)
	}
}

// AC-23.1
func TestEachTenantReadsAndWritesOnlyItsOwnDatabase(t *testing.T) {
	client := tests.New(t)
	tenants := []models.Tenant{tenancytest.NewTenant(t, client), tenancytest.NewTenant(t, client)}

	for _, tenant := range tenants {
		err := tenancy.Run(client.Context(), tenancy.ID(tenant.ID), func(ctx context.Context) error {
			if got, want := currentDatabase(t, ctx), databaseRow(t, client.Context(), tenant).Database; got != want {
				t.Errorf("tenant %q runs on %s, its registry row says %s", tenant.Slug, got, want)
			}
			createProbe(t, ctx, tenant.Slug)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, tenant := range tenants {
		probes, err := model.Query[fixture.Probe]().Get(tenancytest.Context(t, client, tenant))
		if err != nil || len(probes) != 1 || probes[0].Slug != tenant.Slug {
			t.Errorf("tenant %q sees %+v, %v; want only its own probe", tenant.Slug, probes, err)
		}
	}
}

// AC-23.8
func TestCentralTablesAreNotReachableThroughTheTenantBinding(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	inA := tenancytest.Context(t, client, a)

	tenant, err := model.Find[models.Tenant](inA, a.ID)
	_, errRaw := db.Select[models.Membership](inA, "select * from core_memberships")

	if !tenancy.IsMissingTenant(err) || tenant.ID != 0 || !tenancy.IsMissingTenant(errRaw) {
		t.Errorf("central tables through the tenant binding: %+v, %v, %v", tenant, err, errRaw)
	}
}

// AC-23.9
func TestCurrentReturnsOnlyTheContextsTenant(t *testing.T) {
	client := tests.New(t)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)

	for _, tenant := range []models.Tenant{a, b} {
		current, err := tenancy.Current(tenancytest.Context(t, client, tenant))
		if err != nil || current.ID != tenant.ID || current.Slug != tenant.Slug {
			t.Errorf("Current in %q = %+v, %v", tenant.Slug, current, err)
		}
	}
}
