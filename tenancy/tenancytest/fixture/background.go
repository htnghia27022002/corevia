package fixture

import (
	"context"
	"fmt"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/tenancy"
)

// Observations records what background work started by the fixture saw (AC-6.7, C-10).
type Observations struct {
	mu   sync.Mutex
	seen map[string]string
	done chan string
}

// ObservationsOf returns the fixture application's observations.
func ObservationsOf(ctx context.Context) *Observations {
	return laravel.ServicesOf[*Observations](ctx)
}

// Record notes which database ctx reaches: "database=<name>", "no tenant", "canceled" or
// "error: …".
func (o *Observations) Record(name string, ctx context.Context) {
	outcome := observe(ctx)

	o.mu.Lock()
	o.seen[name] = outcome
	o.mu.Unlock()
	o.done <- name
}

// Wait waits until n records arrived and returns them by name.
func (o *Observations) Wait(n int, timeout time.Duration) (map[string]string, error) {
	deadline := time.After(timeout)
	for range n {
		select {
		case <-o.done:
		case <-deadline:
			return nil, fmt.Errorf("fixture: background work did not finish within %s", timeout)
		}
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	seen := make(map[string]string, len(o.seen))
	for name, outcome := range o.seen {
		seen[name] = outcome
	}

	return seen, nil
}

func observe(ctx context.Context) string {
	if ctx.Err() != nil {
		return "canceled"
	}
	_, err := db.Table(Table).Count(ctx)
	switch {
	case tenancy.IsMissingTenant(err):
		return "no tenant"
	case err != nil:
		return "error: " + err.Error()
	}
	database, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		return "error: " + err.Error()
	}

	return "database=" + database
}

// startBackgroundWork starts work outside the request's unit without re-entering the tenant,
// as AC-6.7 describes: four records arrive.
func startBackgroundWork(r *web.Request) *web.Response {
	seen := ObservationsOf(r)
	seen.Record("db.Outside", db.Outside(r))
	r.Background(func(ctx context.Context) error {
		seen.Record("r.Background", ctx)
		return nil
	})
	laravel.Background(r, func(ctx context.Context) error {
		seen.Record("laravel.Background", ctx)
		return nil
	})
	go func() {
		<-r.Done()
		seen.Record("goroutine with r after the response", r)
	}()

	return web.Text("started")
}
