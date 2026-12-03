package spikes_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
)

var errNoneTenant = errors.New("spike: tenant ID is None")

// spikeTenantID stands in for tenancy.ID: its JSON encoding refuses None (D-10).
type spikeTenantID int64

func (id spikeTenantID) MarshalJSON() ([]byte, error) {
	if id == 0 {
		return nil, errNoneTenant
	}
	return []byte(strconv.FormatInt(int64(id), 10)), nil
}

type scopedJob struct {
	TenantID spikeTenantID `json:"tenant_id"`
}

func (scopedJob) Handle(context.Context) error { return nil }

type probeTouched struct {
	TenantID spikeTenantID
}

func queueScopedJob(e probeTouched) scopedJob { return scopedJob{TenantID: e.TenantID} }

// modelJob holds a tenant model in a queue:"model" field, bound by its tenant middleware.
type modelJob struct {
	TenantID int64 `json:"tenant_id"`
	Probe    probe `queue:"model"`
}

var modelJobSaw = make(chan string, 2)

func (j modelJob) Middleware() []queue.Middleware {
	return []queue.Middleware{func(ctx context.Context, next func(ctx context.Context) error) error {
		modelJobSaw <- "middleware ran"
		return touchJob{TenantID: j.TenantID}.Middleware()[0](ctx, next)
	}}
}

func (j modelJob) Handle(ctx context.Context) error {
	modelJobSaw <- "handle saw " + j.Probe.Name
	return nil
}

func b22Option() laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		options.Jobs = append(options.Jobs, scopedJob{}, modelJob{})
		options.Listeners = append(options.Listeners, laravel.ListenQueued(queueScopedJob))
	})
}

// B22 (T-9): a zero tenant ID whose MarshalJSON fails refuses the push, on every connection.
func TestB22AZeroTenantIDIsNeverQueued(t *testing.T) {
	if _, err := json.Marshal(scopedJob{}); !errors.Is(err, errNoneTenant) {
		t.Fatalf("json.Marshal(None) = %v", err)
	}

	for _, connection := range []string{"database", "sync"} {
		t.Run(connection, func(t *testing.T) {
			client := newClient(t, b22Option(), laraveltest.Queue(connection))
			ctx := client.Context()
			before := count(t, ctx, "jobs")

			_, err := queue.Dispatch(ctx, scopedJob{})
			t.Logf("queue.Dispatch(None) on %s: %v", connection, err)
			if !errors.Is(err, errNoneTenant) {
				t.Errorf("queue.Dispatch(None) = %v, want the encoding error", err)
			}
			_, err = queue.Bulk(ctx, scopedJob{TenantID: 1}, scopedJob{})
			t.Logf("queue.Bulk(1, None) on %s: %v", connection, err)
			if err == nil {
				t.Error("queue.Bulk with a None job succeeded")
			}
			err = event.Dispatch(ctx, probeTouched{})
			t.Logf("queued listener with None on %s: %v", connection, err)
			if !errors.Is(err, errNoneTenant) {
				t.Errorf("event.Dispatch for a queued listener = %v, want the encoding error", err)
			}
			if n := count(t, ctx, "jobs"); n != before {
				t.Errorf("jobs rows = %d, want %d", n, before)
			}

			if _, err := queue.Dispatch(ctx, scopedJob{TenantID: 7}); err != nil {
				t.Errorf("queue.Dispatch(7) = %v", err)
			}
		})
	}
}

func TestB22TheQueueFakeRefusesNoneToo(t *testing.T) {
	client := newClient(t, b22Option())
	ctx := client.Context()
	queued := queuetest.New(client)

	if _, err := queue.Dispatch(ctx, scopedJob{}); !errors.Is(err, errNoneTenant) {
		t.Errorf("queue.Dispatch(None) on the fake = %v, want the encoding error", err)
	}
	if err := event.Dispatch(ctx, probeTouched{}); !errors.Is(err, errNoneTenant) {
		t.Errorf("queued listener with None on the fake = %v, want the encoding error", err)
	}
	queued.AssertNothingPushed()
}

// B4 (T-9): a queue:"model" field is reloaded before or after the job's middleware binds the tenant.
func TestB4ModelFieldsAreReloadedBeforeJobMiddleware(t *testing.T) {
	client := newClient(t, spikeApp(nil), b22Option(), laraveltest.Queue("database"))
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b4", db.Config{MaxConnections: 2})
	tenantsOf(ctx).set(1, pool)
	saved := probe{Slug: "b4", Name: "tenant probe"}
	if err := model.Create(pool.Context(ctx), &saved); err != nil {
		t.Fatal(err)
	}
	failedBefore := count(t, ctx, "failed_jobs")

	if _, err := queue.Dispatch(ctx, modelJob{TenantID: 1, Probe: saved}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	result := client.Command("queue:work --stop-when-empty")
	close(modelJobSaw)

	var saw []string
	for s := range modelJobSaw {
		saw = append(saw, s)
	}
	failed := count(t, ctx, "failed_jobs") - failedBefore
	t.Logf("worker: saw=%v failed_jobs=+%d", saw, failed)
	result.AssertSuccessful()

	if len(saw) != 0 || failed != 1 {
		t.Errorf("want the model reload to fail on the central database before the middleware binds the tenant; saw=%v failed=+%d", saw, failed)
	}
}
