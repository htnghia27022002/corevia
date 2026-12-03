package tenancy_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
	"app/tests"
)

// stubSource hands out the central test transaction as every tenant's database, which is enough
// to test the binding itself. The isolation tests use tenancytest's real tenant databases.
type stubSource struct {
	tenants  map[int64]models.Tenant
	err      error
	acquired []int64
	released int
	central  []bool
}

func (s *stubSource) Acquire(ctx context.Context, id int64) (pools.Lease, error) {
	s.acquired = append(s.acquired, id)
	_, inTenant := tenancy.FromContext(ctx)
	s.central = append(s.central, db.From(ctx) == db.From(tenancy.Central(ctx)) || !inTenant)
	if s.err != nil {
		return pools.Lease{}, s.err
	}

	return pools.Lease{DB: db.From(tenancy.Central(ctx)), Tenant: s.tenants[id], Release: func() { s.released++ }}, nil
}

func newClient(t *testing.T) (*laraveltest.Client, *stubSource, models.Tenant, models.Tenant) {
	t.Helper()

	client := tests.New(t)
	a := client.Create(factories.Tenant)
	b := client.Create(factories.Tenant)
	source := &stubSource{tenants: map[int64]models.Tenant{a.ID: a, b.ID: b}}
	services.From(client.Context()).TenantPools = source

	return client, source, a, b
}

func TestTheIDEncodingRefusesNone(t *testing.T) {
	if _, err := json.Marshal(struct{ TenantID tenancy.ID }{tenancy.None}); !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("encoding None: err = %v, want ErrNoTenant", err)
	}

	encoded, err := json.Marshal(struct {
		TenantID tenancy.ID `json:"tenant_id"`
	}{42})
	if err != nil || string(encoded) != `{"tenant_id":42}` {
		t.Errorf("encoding 42 = %s, %v", encoded, err)
	}

	var decoded struct {
		TenantID tenancy.ID `json:"tenant_id"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.TenantID != 42 {
		t.Errorf("decoding = %d, %v", decoded.TenantID, err)
	}
}

func TestRunBindsTheTenantAndReleasesTheLease(t *testing.T) {
	client, source, a, _ := newClient(t)
	ctx := client.Context()

	if _, ok := tenancy.FromContext(ctx); ok {
		t.Fatal("a fresh context has a tenant")
	}

	err := tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
		id, ok := tenancy.FromContext(ctx)
		if !ok || id != tenancy.ID(a.ID) {
			t.Errorf("FromContext = %d, %v; want %d", id, ok, a.ID)
		}
		current, err := tenancy.Current(ctx)
		if err != nil || current.ID != a.ID {
			t.Errorf("Current = %d, %v; want %d", current.ID, err, a.ID)
		}
		if source.released != 0 {
			t.Error("the lease was released before the unit ended")
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if source.released != 1 {
		t.Errorf("released %d times, want 1", source.released)
	}
}

func TestRunRefusesNoneWithoutAcquiring(t *testing.T) {
	client, source, _, _ := newClient(t)

	ran := false
	err := tenancy.Run(client.Context(), tenancy.None, func(context.Context) error { ran = true; return nil })

	if !errors.Is(err, tenancy.ErrNoTenant) || ran || len(source.acquired) != 0 {
		t.Errorf("Run(None) = %v, ran %v, acquired %v", err, ran, source.acquired)
	}
}

func TestRunPassesErrorsThrough(t *testing.T) {
	client, source, a, _ := newClient(t)
	ctx := client.Context()
	boom := errors.New("boom")

	if err := tenancy.Run(ctx, tenancy.ID(a.ID), func(context.Context) error { return boom }); err != boom {
		t.Errorf("fn error = %v, want it unchanged", err)
	}

	source.err = tenancy.ErrUnavailable
	ran := false
	err := tenancy.Run(ctx, tenancy.ID(a.ID), func(context.Context) error { ran = true; return nil })
	if !errors.Is(err, tenancy.ErrUnavailable) || ran {
		t.Errorf("acquire error = %v, ran %v", err, ran)
	}
	if source.released != 1 {
		t.Errorf("released %d times, want 1 (only the successful acquire)", source.released)
	}
}

func TestRunRefusesAnotherTenantInsideAUnitButReentersTheSameOne(t *testing.T) {
	client, source, a, b := newClient(t)

	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		if err := tenancy.Run(ctx, tenancy.ID(b.ID), func(context.Context) error {
			t.Error("entered tenant B inside tenant A's unit")
			return nil
		}); !errors.Is(err, tenancy.ErrTenantSwitch) {
			t.Errorf("entering B inside A = %v, want ErrTenantSwitch", err)
		}

		return tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
			if id, _ := tenancy.FromContext(ctx); id != tenancy.ID(a.ID) {
				t.Errorf("re-entered tenant = %d, want %d", id, a.ID)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(source.acquired) != 2 || source.acquired[0] != a.ID || source.acquired[1] != a.ID {
		t.Errorf("acquired %v, want A twice and never B", source.acquired)
	}
	for i, central := range source.central {
		if !central {
			t.Errorf("acquire %d did not receive the central database", i)
		}
	}
}

// AC-2.5 at the binding level: Central reaches the database the unit was entered from.
func TestCentralReachesTheDatabaseTheUnitWasEnteredFrom(t *testing.T) {
	client, _, a, _ := newClient(t)
	ctx := client.Context()

	if tenancy.Central(ctx) != ctx {
		t.Error("Central changed a context without a tenant")
	}

	err := tenancy.Run(ctx, tenancy.ID(a.ID), func(ctx context.Context) error {
		if db.From(tenancy.Central(ctx)) != db.From(client.Context()) {
			t.Error("Central is not the database the unit was entered from")
		}
		_, err := model.Find[models.Tenant](tenancy.Central(ctx), a.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCurrentWithoutATenantFails(t *testing.T) {
	client := tests.New(t)

	if _, err := tenancy.Current(client.Context()); !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("Current without a tenant = %v, want ErrNoTenant", err)
	}
}

func TestCurrentRereadsAStaleRegistryEntry(t *testing.T) {
	client, _, a, _ := newClient(t)

	err := tenancy.Run(client.Context(), tenancy.ID(a.ID), func(ctx context.Context) error {
		if _, err := model.Query[models.Tenant]().WhereEq("id", a.ID).Update(tenancy.Central(ctx), db.Values{"status": models.Suspended}); err != nil {
			return err
		}

		fresh, err := tenancy.Current(ctx)
		if err != nil || fresh.Status != models.Active {
			t.Errorf("Current within the TTL = %q, %v; want the entry from entering (active)", fresh.Status, err)
		}

		client.Travel(31 * time.Second)
		stale, err := tenancy.Current(ctx)
		if err != nil || stale.Status != models.Suspended || stale.ID != a.ID {
			t.Errorf("Current after the TTL = %d %q, %v; want A suspended", stale.ID, stale.Status, err)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIsMissingTenantRecognisesOnlyAnUndefinedTable(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, missing := db.Table("isolation_probes").Count(ctx)
	if !tenancy.IsMissingTenant(missing) {
		t.Errorf("IsMissingTenant(%v) = false", missing)
	}

	_, other := db.Exec(ctx, "select 1/0")
	if other == nil || tenancy.IsMissingTenant(other) || tenancy.IsMissingTenant(nil) {
		t.Errorf("IsMissingTenant matched %v", other)
	}
}

func TestSentinelErrorsCarryNeutralStatuses(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{
		{tenancy.ErrNoTenant, http.StatusNotFound},
		{tenancy.ErrUnknownTenant, http.StatusNotFound},
		{tenancy.ErrTenantSwitch, http.StatusInternalServerError},
		{tenancy.ErrNoTenantDatabase, http.StatusServiceUnavailable},
		{tenancy.ErrUnavailable, http.StatusServiceUnavailable},
		{tenancy.ErrSchemaBehind, http.StatusServiceUnavailable},
	} {
		var coded interface{ StatusCode() int }
		if !errors.As(tc.err, &coded) || coded.StatusCode() != tc.status {
			t.Errorf("%v: status = %v, want %d", tc.err, coded, tc.status)
		}
		if tc.status == http.StatusServiceUnavailable && tc.err.Error() != "Service temporarily unavailable." {
			t.Errorf("%v: message is not the neutral one", tc.err)
		}
	}
}

// AC-6.3
func TestTheJobMiddlewareFailsAJobWithoutATenantBeforeItRuns(t *testing.T) {
	ran := false
	err := tenancy.Job(tenancy.None)(context.Background(), func(context.Context) error {
		ran = true
		return nil
	})

	if ran || !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("Job(None) = %v, ran = %v; want ErrNoTenant without running", err, ran)
	}
}
