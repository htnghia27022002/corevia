package spikes_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type observations struct {
	mu      sync.Mutex
	seen    map[string]string
	done    chan string
	release chan struct{}
}

func newObservations() *observations {
	return &observations{seen: map[string]string{}, done: make(chan string, 8), release: make(chan struct{})}
}

func (o *observations) releaseChannel() chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.release
}

// afterResponse lets goroutines started by the last request continue, and arms the next request.
func (o *observations) afterResponse() {
	o.mu.Lock()
	defer o.mu.Unlock()
	close(o.release)
	o.release = make(chan struct{})
}

func (o *observations) record(name string, ctx context.Context) {
	var outcome string
	if err := ctx.Err(); err != nil {
		outcome = "context: " + err.Error()
	} else if n, err := db.Table("spike_probes").Count(ctx); err != nil {
		outcome = "error: " + err.Error()
	} else {
		outcome = fmt.Sprintf("database=%s in-transaction=%v probes=%d", currentDatabaseOr(ctx), db.InTransaction(ctx), n)
	}
	o.mu.Lock()
	o.seen[name] = outcome
	o.mu.Unlock()
	o.done <- name
}

func (o *observations) get(name string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.seen[name]
}

func b11Routes(o *observations) func(route *routing.Router) {
	return func(route *routing.Router) {
		route.Prefix("/_b11/t/{tenant}").Middleware(web.MiddlewareFunc(requestTransaction)).
			Post("/background", func(r *web.Request) *web.Response {
				o.record("handler", r)
				o.record("db.Outside", db.Outside(r))
				r.Background(func(ctx context.Context) error { o.record("r.Background", ctx); return nil })
				laravel.Background(r, func(ctx context.Context) error { o.record("laravel.Background", ctx); return nil })
				release := o.releaseChannel()
				go func() {
					<-release
					o.record("goroutine with r after the response", r)
				}()
				return web.Text("ok")
			})
	}
}

// B11 (T-8): which tenant binding background work started from a tenant request sees.
func TestB11BackgroundWorkKeepsTheTenantBinding(t *testing.T) {
	o := newObservations()
	client := newClient(t, spikeApp(b11Routes(o)))
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b11", db.Config{MaxConnections: 3})
	_, tx := tenantTransaction(t, ctx, "b11tx")
	tenantsOf(ctx).set(1, pool)
	tenantsOf(ctx).set(2, tx)
	poolDB := currentDatabase(t, pool.Context(context.Background()))
	txDB := currentDatabase(t, tx.Context(context.Background()))

	pooled := "database=" + poolDB + " in-transaction=false probes=0"
	inTestTx := "database=" + txDB + " in-transaction=true probes=0"
	for _, tc := range []struct {
		tenant  string
		handler string
		want    map[string]string
	}{
		// Production shape: the work keeps the tenant pool and drops the request transaction.
		{"1", "database=" + poolDB + " in-transaction=true probes=0", map[string]string{
			"db.Outside":                          pooled,
			"r.Background":                        pooled,
			"laravel.Background":                  pooled,
			"goroutine with r after the response": "context: context canceled",
		}},
		// Test transaction (AsCommitted): like RefreshDatabase, everything stays in the test transaction,
		// and db.Outside inside a nested transaction fails exactly as it does on the central test database.
		{"2", inTestTx, map[string]string{
			"db.Outside":                          "error: " + db.ErrSavepointOpen.Error(),
			"r.Background":                        inTestTx,
			"laravel.Background":                  inTestTx,
			"goroutine with r after the response": "context: context canceled",
		}},
	} {
		t.Run("tenant "+tc.tenant, func(t *testing.T) {
			client.Post("/_b11/t/"+tc.tenant+"/background", nil).AssertOK()
			o.afterResponse()
			waitFor(t, o, 5)

			if got := o.get("handler"); got != tc.handler {
				t.Errorf("handler saw %q, want %q", got, tc.handler)
			}
			for name, want := range tc.want {
				t.Logf("%-38s %s", name+":", o.get(name))
				if got := o.get(name); got != want {
					t.Errorf("%s saw %q, want %q", name, got, want)
				}
			}
		})
	}

	// A context without the binding reads the central test database, where tenant tables do not exist.
	o.record("no binding", ctx)
	<-o.done
	t.Logf("no binding: %s", o.get("no binding"))
	if got := o.get("no binding"); got[:6] != "error:" {
		t.Errorf("a context without the binding read a tenant table: %q", got)
	}
}

func waitFor(t *testing.T, o *observations, n int) {
	t.Helper()
	for range n {
		select {
		case <-o.done:
		case <-time.After(5 * time.Second):
			t.Fatal("background work did not finish")
		}
	}
}
