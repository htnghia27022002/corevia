package feature_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/workflow"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/tenancy"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// createProbeWithID stores a probe with a chosen ID, so two tenants can hold the same IDs.
func createProbeWithID(t *testing.T, ctx context.Context, id int64, slug string) fixture.Probe {
	t.Helper()

	probe := fixture.Probe{ID: id, Slug: slug, Name: slug}
	if err := model.Create(ctx, &probe); err != nil {
		t.Fatalf("create probe %d: %v", id, err)
	}

	return probe
}

func probeBySlug(t *testing.T, ctx context.Context, slug string) (fixture.Probe, bool) {
	t.Helper()

	probe, err := model.Query[fixture.Probe]().WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return fixture.Probe{}, false
	}
	if err != nil {
		t.Fatalf("find probe %q: %v", slug, err)
	}

	return probe, true
}

// AC-6.1
func TestATenantJobSeesOnlyItsTenantsData(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	first := createProbe(t, inA, "a-1")
	createProbe(t, inA, "a-2")
	createProbeWithID(t, inB, first.ID, "b-1")
	queued := queuetest.New(client)

	if _, err := tenancy.Dispatch(inA, fixture.TouchProbes{TenantID: tenancy.ID(a.ID), Slug: "job"}); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushed(func(job queuetest.Job[fixture.TouchProbes]) bool { return job.Job.TenantID == tenancy.ID(a.ID) })
	client.Attempt(queued.Pushed[fixture.TouchProbes]()[0].Job).AssertSucceeded()

	if probe, ok := probeBySlug(t, inA, "job"); !ok || probe.Name != "saw 2" {
		t.Errorf("A's job probe = %+v, %v; want it to have seen A's 2 probes", probe, ok)
	}
	if n := probeCount(t, inB); n != 1 {
		t.Errorf("B has %d probes, want 1", n)
	}
}

// AC-6.2
func TestDispatchingATenantJobWithoutATenantFails(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	queued := queuetest.New(client)
	ctx := client.Context()

	_, err := tenancy.Dispatch(ctx, fixture.TouchProbes{Slug: "no-tenant"})
	if !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("Dispatch without a tenant = %v, want ErrNoTenant", err)
	}
	_, err = tenancy.Bulk(ctx, fixture.TouchProbes{TenantID: tenancy.ID(a.ID), Slug: "valid"}, fixture.TouchProbes{Slug: "no-tenant"})
	if !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("Bulk with a job without a tenant = %v, want ErrNoTenant", err)
	}

	queued.AssertNothingPushed()
}

// AC-1.6 (dispatch variant), AC-6.2
func TestDispatchingForAnotherTenantInsideAUnitFails(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	queued := queuetest.New(client)
	inA := tenancytest.Context(t, client, a)

	if _, err := tenancy.Dispatch(inA, fixture.TouchProbes{TenantID: tenancy.ID(b.ID), Slug: "for-b"}); !errors.Is(err, tenancy.ErrTenantSwitch) {
		t.Errorf("Dispatch for B inside A = %v, want ErrTenantSwitch", err)
	}
	if _, err := tenancy.Bulk(inA, fixture.TouchProbes{TenantID: tenancy.ID(a.ID)}, fixture.TouchProbes{TenantID: tenancy.ID(b.ID)}); !errors.Is(err, tenancy.ErrTenantSwitch) {
		t.Errorf("Bulk with a job for B inside A = %v, want ErrTenantSwitch", err)
	}
	queued.AssertNothingPushed()

	if _, err := tenancy.Bulk(client.Context(), fixture.TouchProbes{TenantID: tenancy.ID(a.ID)}, fixture.TouchProbes{TenantID: tenancy.ID(b.ID)}); err != nil {
		t.Errorf("Bulk for A and B from a central context = %v, want both queued", err)
	}
	queued.AssertPushedTimes[fixture.TouchProbes](2)
}

// AC-6.3
func TestATenantJobWithoutATenantFailsWithoutRunning(t *testing.T) {
	client := tests.New(t, fixture.Option, laraveltest.Queue("database"))
	a := tenancytest.NewTenant(t, client)
	ctx := client.Context()

	if _, err := tenancy.Dispatch(ctx, fixture.TouchProbes{TenantID: tenancy.ID(a.ID), Slug: "never"}); err != nil {
		t.Fatal(err)
	}
	// A payload without a tenant cannot be encoded (D-10), so one is forged in the queue table...
	result, err := db.Exec(ctx, "update jobs set payload = replace(payload::text, ?, ?)::"+payloadType(t, ctx),
		`"tenant_id":`+tenancy.ID(a.ID).String(), `"tenant_id":0`)
	if err != nil {
		t.Fatalf("forging the payload: %v", err)
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		t.Fatalf("forged %d payloads, want 1", changed)
	}

	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	failure, err := db.SelectOne[string](ctx, "select error from failed_jobs order by id desc limit 1")
	if err != nil || !strings.Contains(failure, "No tenant is established") {
		t.Errorf("failed job reason = %q, %v; want it to name the missing tenant", failure, err)
	}
	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 0 {
		t.Errorf("the job ran: A has %d probes", n)
	}
}

func payloadType(t *testing.T, ctx context.Context) string {
	t.Helper()

	kind, err := db.SelectOne[string](ctx, "select data_type from information_schema.columns where table_name = 'jobs' and column_name = 'payload'")
	if err != nil {
		t.Fatal(err)
	}

	return kind
}

// AC-6.4
func TestAQueuedListenerSeesOnlyItsTenantsData(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	probe := createProbe(t, inA, "in-a")
	createProbeWithID(t, inB, probe.ID, "in-b")

	if err := event.Dispatch(inA, fixture.ProbeCreated{TenantID: tenancy.ID(a.ID), ProbeID: probe.ID}); err != nil {
		t.Fatal(err)
	}
	client.Attempt(fixture.AuditProbe{TenantID: tenancy.ID(a.ID), ProbeID: probe.ID}).AssertSucceeded()

	if got, _ := findProbe(t, inA, probe.ID); got.Name != "in-a (audited) (audited)" {
		t.Errorf("A's probe = %q, want it audited by the queued listener and the attempt", got.Name)
	}
	if got, _ := findProbe(t, inB, probe.ID); got.Name != "in-b" {
		t.Errorf("B's probe with the same ID = %q, want it untouched", got.Name)
	}
}

// AC-6.7 (C-10, DV-3): committed mode is the production shape.
func TestBackgroundWorkWithoutReEnteringNeverReachesAnotherDatabase(t *testing.T) {
	client := tests.New(t, fixture.Option)
	tenancytest.Committed(t, client)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	aDatabase := currentDatabaseOf(t, tenancytest.Context(t, client, a))
	seen := fixture.ObservationsOf(client.Context())

	staff.Post("/_fixture/t/"+a.Slug+"/background-work", nil).AssertOK()
	outcomes, err := seen.Wait(4, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"db.Outside":                          "database=" + aDatabase,
		"r.Background":                        "database=" + aDatabase,
		"laravel.Background":                  "database=" + aDatabase,
		"goroutine with r after the response": "canceled",
	}
	for name, outcome := range want {
		if outcomes[name] != outcome {
			t.Errorf("%s reached %q, want %q", name, outcomes[name], outcome)
		}
	}

	seen.Record("work without the binding", client.Context())
	if outcomes, _ := seen.Wait(1, time.Second); outcomes["work without the binding"] != "no tenant" {
		t.Errorf("work without the binding reached %q, want it refused for lack of a tenant", outcomes["work without the binding"])
	}
}

// AC-23.6
func TestAJobForAnUnreachableTenantFailsWithTheReasonWhileOthersRun(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client, tenancytest.Unreachable)
	b := tenancytest.NewTenant(t, client)
	missing, err := model.Query[models.TenantDatabase]().WhereEq("tenant_id", a.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	if first := client.Attempt(fixture.TouchProbes{TenantID: tenancy.ID(a.ID), Slug: "in-a"}); !first.Retryable {
		t.Errorf("the first attempt for A = %+v, want a retryable failure", first.Attempted)
	}
	failed := client.Attempt(fixture.TouchProbes{TenantID: tenancy.ID(a.ID), Slug: "in-a"}, queuetest.Number(3)).
		AssertFailedWith(tenancy.ErrUnavailable)
	client.Attempt(fixture.TouchProbes{TenantID: tenancy.ID(b.ID), Slug: "in-b"}).AssertSucceeded()

	reason := failed.Err.Error()
	if !strings.Contains(reason, "tenant "+tenancy.ID(a.ID).String()+": tenant database unavailable") || strings.Contains(reason, missing.Database) {
		t.Errorf("failure reason = %q, want it to say A's database is unavailable without naming it", reason)
	}
	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 1 {
		t.Errorf("B has %d probes, want 1", n)
	}
}

// AC-6.2 (workflows)
func TestStartingATenantWorkflowWithoutItsTenantFails(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	started := workflowtest.New(client)
	ctx, inA := client.Context(), tenancytest.Context(t, client, a)

	if _, err := tenancy.StartWorkflow(ctx, fixture.ProbeFlow{}); !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("StartWorkflow without a tenant = %v, want ErrNoTenant", err)
	}
	if _, err := tenancy.StartWorkflowOnce(ctx, "nightly", fixture.ProbeFlow{}); !errors.Is(err, tenancy.ErrNoTenant) {
		t.Errorf("StartWorkflowOnce without a tenant = %v, want ErrNoTenant", err)
	}
	if _, err := tenancy.StartWorkflow(inA, fixture.ProbeFlow{TenantID: tenancy.ID(b.ID)}); !errors.Is(err, tenancy.ErrTenantSwitch) {
		t.Errorf("StartWorkflow for B inside A = %v, want ErrTenantSwitch", err)
	}
	started.AssertNothingStarted()

	if _, err := tenancy.StartWorkflow(inA, fixture.ProbeFlow{TenantID: tenancy.ID(a.ID)}); err != nil {
		t.Fatal(err)
	}
	starts := started.Starts()
	if len(starts) != 1 || starts[0].Attributes["tenant"] != tenancy.ID(a.ID).String() {
		t.Errorf("starts = %+v, want one run labelled with tenant A", starts)
	}
}

// AC-6.5
func TestEveryWorkflowStepRunsInItsTenantIncludingAfterAWait(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	first := createProbe(t, inA, "a-1")
	createProbeWithID(t, inB, first.ID, "b-1")
	createProbeWithID(t, inB, first.ID+1, "b-2")
	id := tenancy.ID(a.ID)

	run := workflowtest.Start(client, fixture.ProbeFlow{TenantID: id})
	run.AssertStepRan("before the wait").AssertWaitingFor(fixture.ProbeFlowToken(id))
	createProbe(t, inA, "a-2")
	run.Resume(fixture.ProbeFlowToken(id), "go").AssertCompleted()

	for slug, want := range map[string]string{"flow-before": "saw 1", "flow-after": "saw 3"} {
		if probe, ok := probeBySlug(t, inA, slug); !ok || probe.Name != want {
			t.Errorf("A's %s probe = %+v, %v; want %q", slug, probe, ok, want)
		}
	}
	if n := probeCount(t, inB); n != 2 {
		t.Errorf("B has %d probes, want 2", n)
	}
}

// AC-6.5
func TestStartWorkflowOnceKeysIncludeTheTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	ctx := client.Context()

	forA, err := tenancy.StartWorkflowOnce(ctx, "nightly", fixture.ProbeFlow{TenantID: tenancy.ID(a.ID)})
	if err != nil {
		t.Fatal(err)
	}
	again, err := tenancy.StartWorkflowOnce(ctx, "nightly", fixture.ProbeFlow{TenantID: tenancy.ID(a.ID)})
	if err != nil {
		t.Fatal(err)
	}
	forB, err := tenancy.StartWorkflowOnce(ctx, "nightly", fixture.ProbeFlow{TenantID: tenancy.ID(b.ID)})
	if err != nil {
		t.Fatal(err)
	}

	if forA.Outcome != workflow.StartedNew || forB.Outcome != workflow.StartedNew || forA.ID == forB.ID {
		t.Errorf("A's start = %+v, B's start = %+v; want two new runs", forA, forB)
	}
	if again.Outcome != workflow.StartedExisting || again.ID != forA.ID {
		t.Errorf("A's second start = %+v, want A's existing run %s", again, forA.ID)
	}
}
