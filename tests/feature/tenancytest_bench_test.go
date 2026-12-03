package feature_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"app/tenancy/tenancytest"
	"app/tests"
)

// §7 NFR: creating a test tenant with its database takes at most 1 s at p95 (Q-12). Each op is
// one NewTenant on a fresh client; the client's setup is not timed.
func BenchmarkNewTenant(b *testing.B) {
	samples := make([]time.Duration, 0, b.N)
	for range b.N {
		b.StopTimer()
		op := newScope(b)
		client := tests.New(op)
		b.StartTimer()

		start := time.Now()
		tenancytest.NewTenant(op, client)
		samples = append(samples, time.Since(start))

		b.StopTimer()
		op.close()
		b.StartTimer()
	}
	reportP95(b, samples)
}

// §7 NFR smoke: a rollout of 200 tenants takes at most 10 minutes. Each op runs tenants:migrate
// over rolloutSmokeTenants scratch databases at the default concurrency of 8, with a synthetic set
// of rolloutSmokeMigrations migrations (a table and an index each) after the production set. The
// reported "s-per-200" scales the op linearly to 200 tenants at the same concurrency.
func BenchmarkRolloutSmoke(b *testing.B) {
	set := rolloutSet()
	for i := range rolloutSmokeMigrations {
		table := fmt.Sprintf("smoke_%02d", i)
		set = append(set, db.Migration{Name: fmt.Sprintf("2099_02_01_%06d_create_%s", i, table), Run: func(ctx context.Context) error {
			return schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.ID()
				t.String("slug").Unique()
				t.Timestamps()
			})
		}})
	}

	var total time.Duration
	for range b.N {
		b.StopTimer()
		op := newScope(b)
		client := tests.New(op)
		for _, database := range tenancytest.ScratchDatabases(op, client, rolloutSmokeTenants) {
			tenancytest.NewTenant(op, client, tenancytest.OnDatabase(database))
		}
		useSet(client, set)
		b.StartTimer()

		start := time.Now()
		client.Command("tenants:migrate").AssertSuccessful()
		total += time.Since(start)

		b.StopTimer()
		op.close()
		b.StartTimer()
	}
	b.ReportMetric(total.Seconds()/float64(b.N)*200/rolloutSmokeTenants, "s-per-200")
}

const (
	rolloutSmokeTenants    = 20
	rolloutSmokeMigrations = 20
)

// scope is a testing.TB whose cleanups run when the op ends, so each benchmark op releases its
// client, tenant transactions and scratch databases before the next one starts.
type scope struct {
	testing.TB
	mu       sync.Mutex
	cleanups []func()
}

func newScope(b *testing.B) *scope { return &scope{TB: b} }

func (s *scope) Cleanup(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanups = append(s.cleanups, fn)
}

func (s *scope) close() {
	s.mu.Lock()
	cleanups := s.cleanups
	s.cleanups = nil
	s.mu.Unlock()

	for _, fn := range slices.Backward(cleanups) {
		fn()
	}
}

func reportP95(b *testing.B, samples []time.Duration) {
	if len(samples) == 0 {
		return
	}
	slices.Sort(samples)
	p95 := samples[(len(samples)*95+99)/100-1]
	b.ReportMetric(float64(p95.Microseconds())/1000, "p95-ms")
}
