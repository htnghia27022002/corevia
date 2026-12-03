package pools_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/services"
	"app/tenancy"
	"app/tests"
)

// §7 NFR: entering a tenant whose pool is open costs at most 2 ms at p95. The unit runs a
// trivial query, so the figure includes one round trip on the tenant pool.
func BenchmarkRunWarm(b *testing.B) {
	client := tests.New(b)
	ctx := client.Context()
	registry := registryFor(b, client, nil)
	services.From(ctx).TenantPools = registry
	id := tenancy.ID(tenantOn(b, client, testDatabase(b, ctx), "local").ID)
	run(b, ctx, id)

	samples := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for range b.N {
		start := time.Now()
		run(b, ctx, id)
		samples = append(samples, time.Since(start))
	}
	reportP95(b, samples)
}

// §7 NFR: the first unit of a tenant whose pool is not open costs at most 100 ms at p95:
// the registry read, db.Open, the ping and the unit's query.
func BenchmarkRunCold(b *testing.B) {
	client := tests.New(b)
	ctx := client.Context()
	id := tenancy.ID(tenantOn(b, client, testDatabase(b, ctx), "local").ID)

	samples := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		registry := registryFor(b, client, nil)
		services.From(ctx).TenantPools = registry
		b.StartTimer()

		start := time.Now()
		run(b, ctx, id)
		samples = append(samples, time.Since(start))

		b.StopTimer()
		registry.Close()
		b.StartTimer()
	}
	reportP95(b, samples)
}

func run(b *testing.B, ctx context.Context, id tenancy.ID) {
	err := tenancy.Run(ctx, id, func(ctx context.Context) error {
		_, err := db.SelectOne[int](ctx, "select 1")
		return err
	})
	if err != nil {
		b.Fatal(err)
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
