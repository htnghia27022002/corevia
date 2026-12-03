// Package tenancy is Core's tenant context: the only way into a tenant's database (ADR-0008).
// Modules use Run, FromContext, Current and ID; everything else here is Core only.
package tenancy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/log"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tenancy/pools"
)

// ID is a tenant's registry ID.
type ID int64

// None is "no tenant". It is never a real tenant's ID.
const None ID = 0

// MarshalJSON refuses None, so a tenant job or event without a tenant cannot be queued (D-10).
func (id ID) MarshalJSON() ([]byte, error) {
	if id == None {
		return nil, ErrNoTenant
	}

	return strconv.AppendInt(nil, int64(id), 10), nil
}

var (
	ErrNoTenant     error = &usageError{"No tenant is established.", http.StatusNotFound}
	ErrTenantSwitch error = &usageError{"A unit of work cannot enter another tenant.", http.StatusInternalServerError}

	ErrUnknownTenant    = pools.ErrUnknownTenant
	ErrNoTenantDatabase = pools.ErrNoTenantDatabase
	ErrUnavailable      = pools.ErrUnavailable
	ErrSchemaBehind     = pools.ErrSchemaBehind
)

type usageError struct {
	message string
	status  int
}

func (e *usageError) Error() string   { return e.message }
func (e *usageError) StatusCode() int { return e.status }

// staleAfter is how long Current trusts the registry entry read when the unit began,
// matching the default TENANT_REGISTRY_TTL...
const staleAfter = 30 * time.Second

type unitKey struct{}

// unit is the tenant context value of one unit of work.
type unit struct {
	id      ID
	central *db.DB
	tenant  models.Tenant
	entered time.Time
}

// Run runs fn in tenant id's context: fn's ctx is bound to the tenant's database.
// A unit never switches tenants: entering another tenant inside one fails with ErrTenantSwitch.
// Entering the same tenant again takes a fresh lease, which background work started from a
// finished unit relies on.
func Run(ctx context.Context, id ID, fn func(ctx context.Context) error) error {
	if id == None {
		return ErrNoTenant
	}

	central, nested := db.From(ctx), false
	if u, ok := unitOf(ctx); ok {
		if u.id != id {
			return ErrTenantSwitch
		}
		central, nested = u.central, true
	}

	lease, err := services.From(ctx).TenantPools.Acquire(central.Context(ctx), int64(id))
	if err != nil {
		return err
	}
	if lease.Release != nil {
		defer lease.Release()
	}

	bound := lease.DB.Context(ctx)
	if !nested && lease.DB.InTransaction() {
		// A test tenant is one shared transaction, so concurrent units must take turns on it...
		bound = db.Concurrent(bound)
	}
	bound = log.With(bound, "tenant", int64(id))
	bound = context.WithValue(bound, unitKey{}, &unit{id: id, central: central, tenant: lease.Tenant, entered: date.Now(ctx)})

	return fn(bound)
}

// FromContext returns the tenant of ctx's unit of work, or None and false outside a tenant.
func FromContext(ctx context.Context) (ID, bool) {
	u, ok := unitOf(ctx)
	if !ok {
		return None, false
	}

	return u.id, true
}

// Current returns the registry entry of ctx's own tenant. It takes no tenant argument,
// so it can never describe another tenant (AC-23.9).
func Current(ctx context.Context) (models.Tenant, error) {
	u, ok := unitOf(ctx)
	if !ok {
		return models.Tenant{}, ErrNoTenant
	}
	if date.Now(ctx).Sub(u.entered) < staleAfter {
		return u.tenant, nil
	}

	tenant, err := model.Find[models.Tenant](Central(ctx), int64(u.id))
	if err != nil {
		return models.Tenant{}, fmt.Errorf("reading the current tenant: %w", err)
	}

	return tenant, nil
}

// Central returns ctx bound to the central database the unit was entered from, for Core
// contracts called from tenant code. Modules never call it (AC-23.7).
func Central(ctx context.Context) context.Context {
	u, ok := unitOf(ctx)
	if !ok {
		return ctx
	}

	return u.central.Context(ctx)
}

// IsMissingTenant reports whether err is PostgreSQL's undefined-table error, which is how the
// central database refuses a tenant table queried without a tenant (C-8).
func IsMissingTenant(err error) bool {
	var query *db.QueryError

	return errors.As(err, &query) && query.Code == "42P01"
}

func unitOf(ctx context.Context) (*unit, bool) {
	u, ok := ctx.Value(unitKey{}).(*unit)

	return u, ok
}
