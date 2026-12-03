package tenancytest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/models"
)

// Resource is a tenant-owned resource that AssertIsolated checks. The coverage gate (AC-20.1)
// reads Table and Also from every AssertIsolated call, so write them as string literals.
type Resource struct {
	// Table is the tenant table that holds the resource.
	Table string
	// Also names child tables whose isolation the same checks cover.
	Also []string
	// Create stores one record in ctx's tenant and returns its ID. Every call must succeed, so
	// it makes unique values.
	Create func(ctx context.Context) (int64, error)

	// Index, Show, Update and Destroy are the resource's URLs, with {tenant} for the tenant's slug
	// and {id} for the record. Leave all four empty for the database-only form (AC-19.4); an
	// empty one skips its check.
	Index, Show, Update, Destroy string
	// UpdateBody is the JSON body that the update check sends.
	UpdateBody any
}

// IsolationOption changes how AssertIsolated runs.
type IsolationOption func(*isolation)

type isolation struct {
	owner, other models.Tenant
	given        bool
}

// Between runs AssertIsolated with owner and other instead of two new tenants: first with owner
// owning the record, then the other way round.
func Between(owner, other models.Tenant) IsolationOption {
	return func(i *isolation) { i.owner, i.other, i.given = owner, other, true }
}

// AssertIsolated proves that resource is isolated between two tenants, in both directions
// (AC-19.1, AC-23.2). With tenant O owning a record and tenant X the other tenant, it checks that
// O and X run on different databases, that show, update and delete of O's record from X answer
// 404 and change nothing, that X's list does not contain it, that a raw read in X sees none of
// O's rows, and that a raw write in X leaves O's database unchanged. A failure names the check
// and both tenants.
func AssertIsolated(t testing.TB, client *laraveltest.Client, resource Resource, options ...IsolationOption) {
	t.Helper()

	var i isolation
	for _, option := range options {
		option(&i)
	}
	if !i.given {
		i.owner, i.other = NewTenant(t, client), NewTenant(t, client)
	}

	check := isolationCheck{t: t, client: client, resource: resource}
	if resource.Index != "" || resource.Show != "" || resource.Update != "" || resource.Destroy != "" {
		check.staff = ActingAsStaff(t, client, i.owner, i.other)
	}
	check.run(i.owner, i.other)
	check.run(i.other, i.owner)
}

type isolationCheck struct {
	t        testing.TB
	client   *laraveltest.Client
	resource Resource
	staff    *laraveltest.Client
}

func (c isolationCheck) run(owner, other models.Tenant) {
	c.t.Helper()

	inOwner, inOther := Context(c.t, c.client, owner), Context(c.t, c.client, other)
	ownerDatabase, otherDatabase := c.scalar(inOwner, "select current_database()"), c.scalar(inOther, "select current_database()")
	if ownerDatabase == otherDatabase {
		c.failf(owner, other, "tenants %q and %q share the database %s", owner.Slug, other.Slug, ownerDatabase)
		return
	}

	id := c.createOwned(inOwner, inOther, owner)
	if id == 0 {
		return
	}
	before := c.snapshot(inOwner)

	c.checkRoutes(owner, other, id)
	c.checkDatabase(owner, other, id, inOwner, inOther, before)
}

// createOwned stores a record in the owner's tenant with an ID that the other tenant's table
// neither holds nor hands out next, since every tenant database numbers its rows from 1.
func (c isolationCheck) createOwned(inOwner, inOther context.Context, owner models.Tenant) int64 {
	c.t.Helper()

	if err := c.skipIDs(inOwner, c.scalar(inOther, fmt.Sprintf("select coalesce(max(id), 0) from %q", c.resource.Table))); err != nil {
		c.t.Errorf("AssertIsolated(%s): moving the IDs of tenant %q past the other tenant's: %v", c.resource.Table, owner.Slug, err)
		return 0
	}
	id, err := c.resource.Create(inOwner)
	if err != nil {
		c.t.Errorf("AssertIsolated(%s): creating a record in tenant %q: %v", c.resource.Table, owner.Slug, err)
		return 0
	}
	if err := c.skipIDs(inOther, strconv.FormatInt(id, 10)); err != nil {
		c.t.Errorf("AssertIsolated(%s): moving the other tenant's IDs past tenant %q's record: %v", c.resource.Table, owner.Slug, err)
		return 0
	}

	return id
}

// skipIDs makes the table bound to ctx hand out IDs above past.
func (c isolationCheck) skipIDs(ctx context.Context, past string) error {
	query := fmt.Sprintf("select setval(pg_get_serial_sequence(?, 'id'), greatest(?::bigint, (select coalesce(max(id), 0) from %q), 1))", c.resource.Table)
	_, err := db.Exec(ctx, query, c.resource.Table, past)

	return err
}

func (c isolationCheck) checkRoutes(owner, other models.Tenant, id int64) {
	c.t.Helper()

	if c.resource.Show != "" {
		if res := c.staff.GetJSON(c.url(c.resource.Show, other, id)); res.Status != http.StatusNotFound {
			c.failf(owner, other, "show of tenant %q's record %d from tenant %q answered %d, want 404", owner.Slug, id, other.Slug, res.Status)
		}
	}
	if c.resource.Update != "" {
		before := c.ownerRow(owner, id)
		res := c.staff.PutJSON(c.url(c.resource.Update, other, id), c.resource.UpdateBody)
		if res.Status != http.StatusNotFound {
			c.failf(owner, other, "update of tenant %q's record %d from tenant %q answered %d, want 404", owner.Slug, id, other.Slug, res.Status)
		}
		if after := c.ownerRow(owner, id); after != before {
			c.failf(owner, other, "update from tenant %q changed tenant %q's record %d", other.Slug, owner.Slug, id)
		}
	}
	if c.resource.Destroy != "" {
		res := c.staff.DeleteJSON(c.url(c.resource.Destroy, other, id))
		if res.Status != http.StatusNotFound {
			c.failf(owner, other, "delete of tenant %q's record %d from tenant %q answered %d, want 404", owner.Slug, id, other.Slug, res.Status)
		}
		if c.ownerRow(owner, id) == "" {
			c.failf(owner, other, "delete from tenant %q removed tenant %q's record %d", other.Slug, owner.Slug, id)
		}
	}
	if c.resource.Index != "" {
		res := c.staff.GetJSON(c.url(c.resource.Index, other, id))
		var body any
		if res.Status != http.StatusOK || json.Unmarshal([]byte(res.Body), &body) != nil {
			c.failf(owner, other, "index of tenant %q answered %d, want 200 with JSON", other.Slug, res.Status)
		} else if containsID(body, id) {
			c.failf(owner, other, "index of tenant %q lists tenant %q's record %d", other.Slug, owner.Slug, id)
		}
	}
}

func (c isolationCheck) checkDatabase(owner, other models.Tenant, id int64, inOwner, inOther context.Context, before string) {
	c.t.Helper()

	if seen := c.scalar(inOther, fmt.Sprintf("select count(*) from %q where id = ?", c.resource.Table), id); seen != "0" {
		c.failf(owner, other, "raw read in tenant %q sees tenant %q's record %d", other.Slug, owner.Slug, id)
	}

	if _, err := c.resource.Create(inOther); err != nil {
		c.t.Errorf("AssertIsolated(%s): raw write in tenant %q: %v", c.resource.Table, other.Slug, err)
	}
	if _, err := db.Exec(inOther, fmt.Sprintf("update %q set id = id where id = ?", c.resource.Table), id); err != nil {
		c.t.Errorf("AssertIsolated(%s): raw update in tenant %q: %v", c.resource.Table, other.Slug, err)
	}
	if _, err := db.Exec(inOther, fmt.Sprintf("delete from %q where id = ?", c.resource.Table), id); err != nil {
		c.t.Errorf("AssertIsolated(%s): raw delete in tenant %q: %v", c.resource.Table, other.Slug, err)
	}
	if after := c.snapshot(inOwner); after != before {
		c.failf(owner, other, "raw write in tenant %q changed tenant %q's database", other.Slug, owner.Slug)
	}
}

// snapshot is every row of the resource's table, in ID order.
func (c isolationCheck) snapshot(ctx context.Context) string {
	c.t.Helper()

	return c.scalar(ctx, fmt.Sprintf("select coalesce(json_agg(r order by r.id)::text, '') from %q r", c.resource.Table))
}

func (c isolationCheck) ownerRow(owner models.Tenant, id int64) string {
	c.t.Helper()

	return c.scalar(Context(c.t, c.client, owner), fmt.Sprintf("select coalesce((select row_to_json(r)::text from %q r where id = ?), '')", c.resource.Table), id)
}

func (c isolationCheck) scalar(ctx context.Context, query string, args ...any) string {
	c.t.Helper()

	value, err := db.SelectOne[string](ctx, "select ("+query+")::text", args...)
	if err != nil {
		c.t.Fatalf("AssertIsolated(%s): %s: %v", c.resource.Table, query, err)
	}

	return value
}

func (c isolationCheck) url(pattern string, tenant models.Tenant, id int64) string {
	return strings.NewReplacer("{tenant}", tenant.Slug, "{id}", strconv.FormatInt(id, 10)).Replace(pattern)
}

func (c isolationCheck) failf(owner, other models.Tenant, format string, args ...any) {
	c.t.Helper()

	c.t.Errorf("AssertIsolated(%s), owner %q, other %q: %s", c.resource.Table, owner.Slug, other.Slug, fmt.Sprintf(format, args...))
}

// containsID reports whether any object in a decoded JSON body has the given id.
func containsID(value any, id int64) bool {
	switch v := value.(type) {
	case map[string]any:
		if n, ok := v["id"].(float64); ok && int64(n) == id {
			return true
		}
		for _, child := range v {
			if containsID(child, id) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if containsID(child, id) {
				return true
			}
		}
	}

	return false
}
