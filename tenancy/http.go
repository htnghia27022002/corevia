package tenancy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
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
	}, unavailableResponse)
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

// ErrNotTenantHost is what a ResolveHost lookup returns for a platform host.
var ErrNotTenantHost = errors.New("tenancy: not a tenant host")

// ResolveHost is the global host gate (ADR-0011 §2). It enters the tenant that Lookup finds for
// the request's host before the session starts, so end users load from the tenant's own users
// table (B1). Platform hosts pass through; every other host is answered here, and a registry
// failure fails closed (BR-13).
type ResolveHost struct {
	Lookup func(ctx context.Context, host string) (ID, error)
}

func (m ResolveHost) Handle(r *web.Request, next web.Next) *web.Response {
	// Both the lookup and the router see one normalisation of the raw host, so they agree (BR-3, V-1)...
	raw := r.Host
	r.Host = normalizedHost(raw)

	id, err := m.Lookup(r, raw)
	switch {
	case errors.Is(err, ErrNotTenantHost):
		return next(r)
	case errors.Is(err, ErrUnknownTenant):
		return NotFoundPage(r)
	case errors.Is(err, ErrClosedTenant):
		return UnavailablePage(r)
	case err != nil:
		r.Report(err)
		return UnavailablePage(r)
	}

	return serve(r, id, next, func(ctx context.Context) context.Context { return ctx }, UnavailablePage)
}

// normalizedHost is Normalize's host with the request's port kept.
func normalizedHost(host string) string {
	name := Normalize(host)
	if _, port, err := net.SplitHostPort(host); err == nil && port != "" {
		return net.JoinHostPort(name, port)
	}
	if strings.Contains(name, ":") {
		return "[" + name + "]"
	}

	return name
}

// Storefront answers 404 unless the request is bound to the tenant whose slug is the {tenant} host
// label. It matters when the storefront domain equals the platform domain, where the router can
// offer storefront routes to a platform host (ADR-0011 §3, V-1).
type Storefront struct{}

func (Storefront) Handle(r *web.Request, next web.Next) *web.Response {
	if _, ok := FromContext(r); !ok {
		return web.Abort(http.StatusNotFound)
	}
	tenant, err := Current(r)
	if err != nil {
		return web.Fail(err)
	}
	if tenant.Slug != r.PathValue("tenant") {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

const realmKey = "realm"

// Realm drops a signed-in user whose session was marked in another realm than the request's,
// so an end user of one tenant is never accepted in another tenant, and staff and end users are
// never interchangeable (AC-17.4, AC-17.9). A missing marker counts as central (D-8). It runs in
// the web group right after auth.Session.
type Realm struct{}

func (Realm) Handle(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r) == nil || sessionRealm(r) == realmOf(r) {
		return next(r)
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(auth.WithUser[models.User](r, nil)))
}

// MarkRealm records the request's realm in the session. Every login flow calls it right after
// auth.Login.
func MarkRealm(r *web.Request) error {
	if !r.HasSession() {
		return errors.New("tenancy: marking the realm needs a session")
	}
	r.Session().Put(realmKey, realmOf(r))

	return nil
}

func sessionRealm(r *web.Request) string {
	if !r.HasSession() {
		return central
	}
	if marked, ok := r.Session().Get(realmKey).(string); ok && marked != "" {
		return marked
	}

	return central
}

const central = "central"

func realmOf(ctx context.Context) string {
	if id, ok := FromContext(ctx); ok {
		return "tenant:" + strconv.FormatInt(int64(id), 10)
	}

	return central
}

var errRollback = errors.New("tenancy: the response is a server error")

// serve runs the rest of the request in tenant id's unit, inside one transaction on its database
// that rolls back when the response is a server error (D-7, AC-3.7). A tenant database that cannot
// serve is answered with unavailable: the neutral page on tenant hosts, the framework's 503 in the
// back office.
func serve(r *web.Request, id ID, next web.Next, bind func(ctx context.Context) context.Context, unavailable func(r *web.Request) *web.Response) *web.Response {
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
		return unavailable(r)
	case err != nil && !errors.Is(err, errRollback):
		return web.Fail(err)
	}

	return res
}

// unavailableResponse is the neutral 503: the framework's own error response, identical for every
// tenant, without a cause, so no debug page or log line shows the tenant's database (Q-13, C-7).
func unavailableResponse(*web.Request) *web.Response {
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
