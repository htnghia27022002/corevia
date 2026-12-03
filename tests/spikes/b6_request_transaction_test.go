package spikes_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

var errRollback = errors.New("spike: roll back the request transaction")

// requestTransaction stands in for tenancy.Scope's request transaction (D-7).
func requestTransaction(r *web.Request, next web.Next) *web.Response {
	id, err := r.PathInt("tenant")
	if err != nil {
		return web.Fail(err)
	}
	ctx, err := tenantsOf(r).bind(r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	var res *web.Response
	err = db.Transaction(ctx, func(ctx context.Context) error {
		res = next(r.WithContext(ctx))
		if res.Status >= http.StatusInternalServerError {
			return errRollback
		}
		return nil
	})
	if err != nil && !errors.Is(err, errRollback) {
		return web.Fail(err)
	}

	return res
}

func b6Write(r *web.Request, slug string) error {
	if err := model.Create(r, &probe{Slug: slug, Name: "b6"}); err != nil {
		return err
	}
	_, err := queue.Dispatch(r, touchJob{TenantID: 1, Slug: slug + "-job"})
	return err
}

func b6Routes(route *routing.Router) {
	group := route.Prefix("/_b6/t/{tenant}").Middleware(web.MiddlewareFunc(requestTransaction))
	group.Post("/ok", func(r *web.Request) *web.Response {
		if err := b6Write(r, "ok"); err != nil {
			return web.Fail(err)
		}
		return inertia.Render("Welcome", inertia.Props{
			"eager": currentDatabaseOr(r),
			"lazy": inertia.Func(func(ctx context.Context) (any, error) {
				return fmt.Sprintf("%s in-transaction=%v", currentDatabaseOr(ctx), db.InTransaction(ctx)), nil
			}),
		})
	})
	group.Post("/fail", func(r *web.Request) *web.Response {
		if err := b6Write(r, "fail"); err != nil {
			return web.Fail(err)
		}
		return web.Fail(errors.New("spike: handler failed after writing"))
	})
	group.Post("/lazy-fail", func(r *web.Request) *web.Response {
		if err := b6Write(r, "lazy-fail"); err != nil {
			return web.Fail(err)
		}
		return inertia.Render("Welcome", inertia.Props{
			"lazy": inertia.Func(func(ctx context.Context) (any, error) {
				return nil, errors.New("spike: lazy prop failed")
			}),
		})
	})
	group.Post("/invalid", func(r *web.Request) *web.Response {
		if err := b6Write(r, "invalid"); err != nil {
			return web.Fail(err)
		}
		return web.Invalid("slug", "spike")
	})
}

// B6 (T-4): a request transaction on a tenant pool, wrapped around next by a route-group middleware.
func TestB6RequestTransactionCommitsOrRollsBackWithTheResponse(t *testing.T) {
	client := newClient(t, spikeApp(b6Routes))
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b6", db.Config{MaxConnections: 3})
	tenantsOf(ctx).set(1, pool)
	tenant := pool.Context(context.Background())
	tenantDB := currentDatabase(t, tenant)
	queued := queuetest.New(client)

	res := client.WithHeader("X-Inertia", "true").Post("/_b6/t/1/ok", nil).
		AssertOK().AssertInertia("Welcome").AssertProp("eager", tenantDB)
	if lazy := res.Prop[string]("lazy"); lazy != tenantDB+" in-transaction=true" {
		t.Errorf("lazy Inertia prop = %q, want it resolved inside the request transaction", lazy)
	}

	client.Post("/_b6/t/1/fail", nil).AssertServerError()
	client.WithHeader("X-Inertia", "true").Post("/_b6/t/1/lazy-fail", nil).AssertServerError()
	client.PostJSON("/_b6/t/1/invalid", nil).AssertUnprocessable()

	if n := count(t, tenant, "spike_probes"); n != 2 {
		t.Errorf("committed probes = %d, want 2 (ok and invalid, not fail or lazy-fail)", n)
	}
	if has, _ := db.Table("spike_probes").WhereIn("slug", []string{"fail", "lazy-fail"}).Exists(tenant); has {
		t.Error("the write of a request that ended with 500 was committed")
	}
	queued.AssertPushedTimes[touchJob](2)
	queued.AssertNotPushed(func(job queuetest.Job[touchJob]) bool { return job.Job.Slug == "fail-job" })
}

// B6 (T-4): the same on the real database queue, which honours the commit outside the fake.
func TestB6DispatchInsideATenantPoolTransactionWaitsForItsCommit(t *testing.T) {
	client := newClient(t, spikeApp(b6Routes), laraveltest.Queue("database"))
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b6q", db.Config{MaxConnections: 3})
	tenantsOf(ctx).set(1, pool)
	before := count(t, ctx, "jobs")

	client.Post("/_b6/t/1/fail", nil).AssertServerError()
	if n := count(t, ctx, "jobs"); n != before {
		t.Errorf("jobs after a rolled back request = %d, want %d", n, before)
	}

	client.PostJSON("/_b6/t/1/invalid", nil).AssertUnprocessable()
	if n := count(t, ctx, "jobs"); n != before+1 {
		t.Errorf("jobs after a committed request = %d, want %d", n, before+1)
	}
}
