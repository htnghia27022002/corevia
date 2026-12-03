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
	mu   sync.Mutex
	seen map[string]string
	done chan string
}

func newObservations() *observations {
	return &observations{seen: map[string]string{}, done: make(chan string, 8)}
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

func b11Routes(o *observations, release chan struct{}) func(route *routing.Router) {
	return func(route *routing.Router) {
		route.Prefix("/_b11/t/{tenant}").Middleware(web.MiddlewareFunc(requestTransaction)).
			Post("/background", func(r *web.Request) *web.Response {
				o.record("handler", r)
				o.record("db.Outside", db.Outside(r))
				r.Background(func(ctx context.Context) error { o.record("r.Background", ctx); return nil })
				laravel.Background(r, func(ctx context.Context) error { o.record("laravel.Background", ctx); return nil })
				go func() {
					<-release
					o.record("goroutine with r after the response", r)
				}()
				return web.Text("ok")
			})
	}
}

// B11 (T-8): which tenant binding background work started from a tenant request sees.
func TestB11BackgroundWorkKeepsTheTenantPoolButNotItsTransaction(t *testing.T) {
	o := newObservations()
	release := make(chan struct{})
	client := newClient(t, spikeApp(b11Routes(o, release)))
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b11", db.Config{MaxConnections: 3})
	_, tx := tenantTransaction(t, ctx, "b11tx")
	tenantsOf(ctx).set(1, pool)
	tenantsOf(ctx).set(2, tx)
	poolDB := currentDatabase(t, pool.Context(context.Background()))
	txDB := currentDatabase(t, tx.Context(context.Background()))

	for _, tc := range []struct {
		tenant   string
		database string
	}{{"1", poolDB}, {"2", txDB}} {
		t.Run("tenant "+tc.tenant, func(t *testing.T) {
			client.Post("/_b11/t/"+tc.tenant+"/background", nil).AssertOK()
			close(release)
			release = make(chan struct{})
			waitFor(t, o, 5)

			for _, name := range []string{"handler", "db.Outside", "r.Background", "laravel.Background", "goroutine with r after the response"} {
				t.Logf("%-38s %s", name+":", o.get(name))
			}
			if got := o.get("handler"); got != "database="+tc.database+" in-transaction=true probes=0" {
				t.Errorf("handler saw %q", got)
			}
			for _, name := range []string{"db.Outside", "r.Background", "laravel.Background"} {
				if got := o.get(name); got != "database="+tc.database+" in-transaction=false probes=0" {
					t.Errorf("%s saw %q, want the tenant's own database outside the transaction", name, got)
				}
			}
			if got := o.get("goroutine with r after the response"); got != "context: context canceled" {
				t.Errorf("goroutine after the response saw %q, want a cancelled context", got)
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
