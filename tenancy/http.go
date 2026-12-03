package tenancy

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

// Scope is the route-group middleware of back-office routes under /t/{tenant}: it enters the
// tenant named by the slug for staff with an active membership, and answers 404 to everyone
// else, exactly as for a tenant that does not exist (AC-2.4, AC-17.5, AC-17.7, AC-17.10).
type Scope struct{}

func (Scope) Handle(r *web.Request, next web.Next) *web.Response {
	member, found, err := activeMembership(r, r.PathValue("tenant"), models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return serve(r, ID(member.TenantID), next, func(ctx context.Context) context.Context {
		return context.WithValue(ctx, membershipKey{}, member)
	})
}

// CurrentMembership returns the staff membership a Scope request entered its tenant with.
func CurrentMembership(ctx context.Context) (models.Membership, bool) {
	member, ok := ctx.Value(membershipKey{}).(models.Membership)

	return member, ok
}

type membershipKey struct{}

// activeMembership reads the tenant and the user's membership in one central query (C-15).
func activeMembership(ctx context.Context, slug string, user *models.User) (models.Membership, bool, error) {
	if slug == "" || user == nil || user.Kind != models.Staff {
		return models.Membership{}, false, nil
	}

	rows, err := db.Select[membershipRow](Central(ctx), membershipQuery, user.ID, slug)
	if err != nil || len(rows) == 0 {
		return models.Membership{}, false, err
	}

	row := rows[0]
	tenant := models.Tenant{Status: row.TenantStatus}
	if !tenant.IsEnterable() || row.ID == nil || *row.Status != models.MembershipActive {
		return models.Membership{}, false, nil
	}

	return models.Membership{ID: *row.ID, TenantID: row.TenantID, UserID: user.ID, Role: *row.Role, Status: *row.Status}, true, nil
}

const membershipQuery = `
select t.id as tenant_id, t.status as tenant_status, m.id, m.role, m.status
from core_tenants t
left join core_memberships m on m.tenant_id = t.id and m.user_id = ?
where t.slug = ?`

type membershipRow struct {
	TenantID     int64
	TenantStatus models.TenantStatus
	ID           *int64
	Role         *models.MembershipRole
	Status       *models.MembershipStatus
}

var errRollback = errors.New("tenancy: the response is a server error")

// serve runs the rest of the request in tenant id's unit, inside one transaction on its database
// that rolls back when the response is a server error (D-7, AC-3.7).
func serve(r *web.Request, id ID, next web.Next, bind func(ctx context.Context) context.Context) *web.Response {
	var res *web.Response
	err := Run(r, id, func(ctx context.Context) error {
		return db.Transaction(bind(ctx), func(ctx context.Context) error {
			res = next(r.WithContext(ctx))
			if res.Status >= http.StatusInternalServerError {
				return errRollback
			}

			return nil
		})
	})

	switch {
	case isUnavailable(err) || (res != nil && isUnavailable(res.Cause())):
		return unavailableResponse()
	case err != nil && !errors.Is(err, errRollback):
		return web.Fail(err)
	}

	return res
}

// unavailableResponse is the neutral 503: the framework's own error response, identical for every
// tenant, without a cause, so no debug page or log line shows the tenant's database (Q-13, C-7).
func unavailableResponse() *web.Response {
	return web.Fail(&web.Error{Status: http.StatusServiceUnavailable, Message: ErrUnavailable.Error()})
}

// isUnavailable reports whether err means the tenant's database cannot serve the unit: a registry
// gate's 503, or a connection-class database failure.
func isUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNoTenantDatabase) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrSchemaBehind) {
		return true
	}

	switch db.FailureOf(err) {
	case db.ConnectionFailure, db.MissingDatabase, db.LostConnection:
		return true
	}

	// A pool the registry closed under background work (DV-3) fails with database/sql's unexported errDBClosed...
	return strings.Contains(err.Error(), "sql: database is closed")
}
