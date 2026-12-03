package spikes_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/workflowtest"
)

// tenantTransaction opens a migrated spike tenant database with statement savepoints
// and returns a transaction on it that rolls back at cleanup, as tenancytest's tx mode would.
// Like RefreshDatabase, it marks the transaction AsCommitted so after-commit work runs.
func tenantTransaction(t *testing.T, ctx context.Context, suffix string) (pool, tx *db.DB) {
	t.Helper()

	pool, tx = rawTenantTransaction(t, ctx, suffix)
	return pool, tx.AsCommitted()
}

func rawTenantTransaction(t *testing.T, ctx context.Context, suffix string) (pool, tx *db.DB) {
	t.Helper()

	pool = tenantDatabase(t, ctx, suffix, db.Config{MaxConnections: 2, StatementSavepoints: true})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin %s: %v", suffix, err)
	}
	t.Cleanup(func() { tx.Rollback(context.Background()) })

	return pool, tx
}

// B9 (T-3): after-commit work (queue.Dispatch, r.Background, laravel.Background, workflow.Start)
// inside a tenant test transaction runs only when that transaction is AsCommitted.
func TestB9TenantTestTransactionsMustBeAsCommitted(t *testing.T) {
	client := newClient(t, spikeApp(nil))
	ctx := client.Context()
	queued := queuetest.New(client)
	_, raw := rawTenantTransaction(t, ctx, "b9raw")
	_, committed := tenantTransaction(t, ctx, "b9ac")

	dispatch := func(tx *db.DB, slug string) {
		err := db.Transaction(tx.Context(ctx), func(ctx context.Context) error {
			_, err := queue.Dispatch(ctx, touchJob{TenantID: 1, Slug: slug})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	dispatch(raw, "raw")
	dispatch(committed, "as-committed")

	queued.AssertNotPushed(func(job queuetest.Job[touchJob]) bool { return job.Job.Slug == "raw" })
	queued.AssertPushed(func(job queuetest.Job[touchJob]) bool { return job.Job.Slug == "as-committed" })
}

// B9 (T-3): per-tenant test transactions beside RefreshDatabase, reached through a replaced service.
func TestB9TenantTransactionsAreReachedByEveryEntryPoint(t *testing.T) {
	client := newClient(t, spikeApp(nil))
	ctx := client.Context()

	central := currentDatabase(t, ctx)
	if !strings.Contains(central, "_test_") {
		t.Fatalf("central test database = %q, want RefreshDatabase's numbered copy", central)
	}
	t.Logf("central test database from client.Context(): %s", central)

	poolA, txA := tenantTransaction(t, ctx, "b9a")
	_, txB := tenantTransaction(t, ctx, "b9b")
	tenantsOf(ctx).set(1, txA)
	tenantsOf(ctx).set(2, txB)
	inA, inB := txA.Context(ctx), txB.Context(ctx)

	client.PostJSON("/_spike/t/1/probes", newProbe{Slug: "same", Name: "request"}).AssertCreated()
	client.PostJSON("/_spike/t/2/probes", newProbe{Slug: "same", Name: "request"}).AssertCreated()
	client.PostJSON("/_spike/t/1/probes", newProbe{Slug: "same", Name: "duplicate"}).AssertUnprocessable()
	client.PostJSON("/_spike/t/1/probes", newProbe{Slug: "after-duplicate", Name: "request"}).AssertCreated()
	client.GetJSON("/_spike/t/1/probes/count").AssertOK().AssertJSONPath("total", 2)

	client.Command("spike:touch --tenant=2").AssertSuccessful()
	client.Command("spike:touch").AssertFailed()

	client.Attempt(touchJob{TenantID: 1, Slug: "job"}).AssertSucceeded()

	run := workflowtest.Start(client, probeFlow{TenantID: 2})
	run.AssertWaitingFor(probeFlowToken)
	run.Resume(probeFlowToken, "go").AssertCompleted()

	if n := count(t, inA, "spike_probes"); n != 3 {
		t.Errorf("tenant A probes = %d, want 3 (2 requests, 1 job)", n)
	}
	if n := count(t, inB, "spike_probes"); n != 4 {
		t.Errorf("tenant B probes = %d, want 4 (1 request, 1 command, 2 workflow steps)", n)
	}
	if n := count(t, poolA.Context(context.Background()), "spike_probes"); n != 0 {
		t.Errorf("tenant A rows visible outside its test transaction = %d, want 0", n)
	}
}

// B9 (T-3): db.Outside leaves a raw tenant test transaction but stays inside an AsCommitted one,
// matching RefreshDatabase's central test transaction.
func TestB9OutsideStaysInsideAnAsCommittedTenantTestTransaction(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()

	for _, tc := range []struct {
		name      string
		open      func(t *testing.T, ctx context.Context, suffix string) (*db.DB, *db.DB)
		committed int
	}{{"raw", rawTenantTransaction, 1}, {"as-committed", tenantTransaction, 0}} {
		pool, tx := tc.open(t, ctx, "b9o"+strings.ReplaceAll(tc.name, "-", ""))
		if err := model.Create(db.Outside(tx.Context(ctx)), &probe{Slug: "outside", Name: tc.name}); err != nil {
			t.Fatal(err)
		}
		committed := count(t, pool.Context(context.Background()), "spike_probes")
		t.Logf("%s: rows committed through db.Outside = %d, visible in the transaction = %d", tc.name, committed, count(t, tx.Context(ctx), "spike_probes"))
		if committed != tc.committed {
			t.Errorf("%s: committed rows = %d, want %d", tc.name, committed, tc.committed)
		}
	}

	if db.From(db.Outside(ctx)) != db.From(ctx) {
		t.Error("db.Outside left the central test transaction")
	}
}

// B9 (T-3): concurrent client requests in one test, to two tenants and to the same tenant.
func TestB9ConcurrentRequestsInOneTest(t *testing.T) {
	client := newClient(t, spikeApp(nil))
	ctx := client.Context()
	_, txA := tenantTransaction(t, ctx, "b9ca")
	_, txB := tenantTransaction(t, ctx, "b9cb")
	tenantsOf(ctx).set(1, txA)
	tenantsOf(ctx).set(2, txB)

	const perTenant = 10
	var wg sync.WaitGroup
	statuses := make(chan string, 3*perTenant)
	for i := range perTenant {
		for j, tenant := range []string{"1", "2", "1"} {
			wg.Go(func() {
				res := client.PostJSON("/_spike/t/"+tenant+"/probes", newProbe{Slug: fmt.Sprintf("c-%d-%d", i, j), Name: "concurrent"})
				outcome := strconv.Itoa(res.Status)
				if res.Cause != nil {
					outcome += " " + res.Cause.Error()
				}
				statuses <- outcome
			})
		}
	}
	wg.Wait()
	close(statuses)

	byStatus := map[string]int{}
	for s := range statuses {
		byStatus[s]++
	}
	t.Logf("concurrent request statuses: %v", byStatus)
	if byStatus[strconv.Itoa(http.StatusCreated)] != 3*perTenant {
		t.Errorf("statuses = %v, want all %d created", byStatus, 3*perTenant)
	}
}
