package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

func probesURL(tenant models.Tenant, rest ...any) string {
	url := "/_fixture/t/" + tenant.Slug + "/probes"
	for _, part := range rest {
		url += fmt.Sprintf("/%v", part)
	}

	return url
}

func findProbe(t *testing.T, ctx context.Context, id int64) (fixture.Probe, bool) {
	t.Helper()

	probe, err := model.Find[fixture.Probe](ctx, id)
	if db.IsNotFound(err) {
		return fixture.Probe{}, false
	}
	if err != nil {
		t.Fatalf("find probe %d: %v", id, err)
	}

	return probe, true
}

// bodyWithout returns the response body with the request's own URL masked, since an Inertia
// error page echoes it.
func bodyWithout(res *webtest.Response, url string) string {
	return strings.ReplaceAll(string(res.Body), url, "{url}")
}

// AC-2.4
func TestTenantScopedRouteWithoutATenantAnswers404(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	pending := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.PendingApproval))
	purged := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Purged))
	staff := tenancytest.ActingAsStaff(t, client, a, pending, purged)
	createProbe(t, tenancytest.Context(t, client, a), "in-a")

	staff.GetJSON("/_fixture/t/no-such-tenant/probes").AssertNotFound()
	staff.GetJSON(probesURL(pending)).AssertNotFound()
	staff.GetJSON(probesURL(purged)).AssertNotFound()
	staff.PostJSON(probesURL(purged), fixture.NewProbe{Slug: "into-purged", Name: "x"}).AssertNotFound()

	staff.GetJSON(probesURL(a)).AssertOK().AssertJSONPath("total", 1)
}

// AC-3.1
func TestShowingAnotherTenantsRecordAnswers404(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	probe := createProbe(t, tenancytest.Context(t, client, a), "summer-sale")

	staff.GetJSON(probesURL(b, probe.ID)).AssertNotFound()
	staff.GetJSON(probesURL(a, probe.ID)).AssertOK().AssertJSONPath("slug", "summer-sale")
}

// AC-3.2
func TestUpdatingAnotherTenantsRecordAnswers404AndChangesNothing(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	inA := tenancytest.Context(t, client, a)
	probe := createProbe(t, inA, "summer-sale")

	staff.PutJSON(probesURL(b, probe.ID), fixture.ProbeChanges{Name: "changed from b"}).AssertNotFound()

	if got, _ := findProbe(t, inA, probe.ID); got.Name != probe.Name {
		t.Errorf("A's probe name = %q, want %q", got.Name, probe.Name)
	}
}

// AC-3.3
func TestDeletingAnotherTenantsRecordAnswers404AndKeepsIt(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	inA := tenancytest.Context(t, client, a)
	probe := createProbe(t, inA, "summer-sale")

	staff.DeleteJSON(probesURL(b, probe.ID)).AssertNotFound()

	if _, ok := findProbe(t, inA, probe.ID); !ok {
		t.Error("A's probe was deleted through tenant B")
	}
}

// AC-3.4
func TestIndexListsOnlyTheCurrentTenantsRecords(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	inA, inB := tenancytest.Context(t, client, a), tenancytest.Context(t, client, b)
	for _, slug := range []string{"a-1", "a-2", "a-3"} {
		createProbe(t, inA, slug)
	}
	createProbe(t, inB, "b-1")
	createProbe(t, inB, "b-2")

	staff.GetJSON(probesURL(b)).AssertOK().
		AssertJSONPath("total", 2).
		AssertJSONCount("data", 2).
		AssertJSONPath("data.0.slug", "b-1").
		AssertJSONPath("data.1.slug", "b-2")
}

// AC-3.5
func TestAnotherTenantsIDAndAMissingIDGetTheSameResponse(t *testing.T) {
	client := tests.New(t, fixture.Option, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	probe := createProbe(t, tenancytest.Context(t, client, a), "summer-sale")

	for _, get := range []func(string) *webtest.Response{staff.GetJSON, staff.Get} {
		otherURL, missingURL := probesURL(b, probe.ID), probesURL(b, probe.ID+1000)
		other := bodyWithout(get(otherURL).AssertNotFound(), otherURL)
		missing := bodyWithout(get(missingURL).AssertNotFound(), missingURL)
		if other != missing {
			t.Errorf("bodies differ:\nanother tenant's ID: %s\nmissing ID:          %s", other, missing)
		}
	}
}

// AC-3.6
func TestReferencingAnotherTenantsRecordFailsValidation(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	parent := createProbe(t, tenancytest.Context(t, client, a), "parent-in-a")

	staff.PostJSON(probesURL(b), fixture.NewProbe{Slug: "child", Name: "child", ParentID: &parent.ID}).
		AssertUnprocessable().AssertInvalid("parent_id")

	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 0 {
		t.Errorf("B has %d probes, want 0", n)
	}
}

// AC-3.7
func TestARequestThatEndsWithAServerErrorStoresNothing(t *testing.T) {
	client := tests.New(t, fixture.Option)
	tenancytest.Committed(t, client)
	a := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a)

	staff.PostJSON("/_fixture/t/"+a.Slug+"/failing-probes", fixture.NewProbe{Slug: "lost", Name: "lost"}).AssertServerError()
	staff.PostJSON(probesURL(a), fixture.NewProbe{Slug: "kept", Name: "kept"}).AssertCreated()

	inA := tenancytest.Context(t, client, a)
	if n := probeCount(t, inA); n != 1 {
		t.Errorf("A has %d probes, want 1 (only the request that succeeded)", n)
	}
	if has, err := db.Table(fixture.Table).WhereEq("slug", "lost").Exists(inA); err != nil || has {
		t.Errorf("the failed request's probe was stored: %v, %v", has, err)
	}
}

// AC-5.1
func TestTheSameSlugIsAcceptedInAnotherTenant(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	createProbe(t, tenancytest.Context(t, client, a), "summer-sale")

	staff.PostJSON(probesURL(b), fixture.NewProbe{Slug: "summer-sale", Name: "b's sale"}).AssertCreated()

	if n := probeCount(t, tenancytest.Context(t, client, b)); n != 1 {
		t.Errorf("B has %d probes, want 1", n)
	}
}

// AC-5.2
func TestADuplicateSlugInTheSameTenantIsAValidationError(t *testing.T) {
	client := tests.New(t, fixture.Option)
	a := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a)
	createProbe(t, tenancytest.Context(t, client, a), "summer-sale")

	staff.PostJSON(probesURL(a), fixture.NewProbe{Slug: "summer-sale", Name: "again"}).
		AssertUnprocessable().AssertInvalid("slug")

	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 1 {
		t.Errorf("A has %d probes, want 1", n)
	}
}

// AC-23.3
func TestATenantWithoutADatabaseGetsTheNeutralError(t *testing.T) {
	client := tests.New(t, fixture.Option, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	a := tenancytest.NewTenant(t, client)
	first := tenancytest.NewTenant(t, client, tenancytest.WithoutDatabase)
	second := tenancytest.NewTenant(t, client, tenancytest.WithoutDatabase)
	staff := tenancytest.ActingAsStaff(t, client, a, first, second)

	one := staff.PostJSON(probesURL(first), fixture.NewProbe{Slug: "nowhere", Name: "x"}).
		AssertStatus(http.StatusServiceUnavailable).AssertJSONPath("message", "Service temporarily unavailable.")
	two := staff.PostJSON(probesURL(second), fixture.NewProbe{Slug: "nowhere", Name: "x"}).
		AssertStatus(http.StatusServiceUnavailable)
	if string(one.Body) != string(two.Body) {
		t.Errorf("neutral errors differ between tenants:\n%s\n%s", one.Body, two.Body)
	}
	html := bodyWithout(staff.Get(probesURL(first)).AssertStatus(http.StatusServiceUnavailable), probesURL(first))
	if other := bodyWithout(staff.Get(probesURL(second)), probesURL(second)); other != html {
		t.Errorf("neutral HTML error pages differ between tenants:\n%s\n%s", html, other)
	}

	if n := probeCount(t, tenancytest.Context(t, client, a)); n != 0 {
		t.Errorf("another tenant's database received %d probes", n)
	}
}

// AC-23.5
func TestAnUnreachableTenantDatabaseGetsTheNeutralErrorWhileOthersWork(t *testing.T) {
	client := tests.New(t, fixture.Option)
	tenancytest.Committed(t, client)
	a := tenancytest.NewTenant(t, client, tenancytest.Unreachable)
	b := tenancytest.NewTenant(t, client)
	staff := tenancytest.ActingAsStaff(t, client, a, b)
	missing, err := model.Query[models.TenantDatabase]().WhereEq("tenant_id", a.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Even the debug page names neither the database nor its error...
	staff.Get(probesURL(a)).AssertServiceUnavailable().AssertDontSee(missing.Database).AssertDontSee("does not exist")

	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() {
			staff.PostJSON(probesURL(a), fixture.NewProbe{Slug: fmt.Sprintf("a-%d", i), Name: "x"}).
				AssertStatus(http.StatusServiceUnavailable).AssertJSONPath("message", "Service temporarily unavailable.")
		})
		wg.Go(func() {
			staff.PostJSON(probesURL(b), fixture.NewProbe{Slug: fmt.Sprintf("b-%d", i), Name: "x"}).AssertCreated()
		})
	}
	wg.Wait()

	inB := tenancytest.Context(t, client, b)
	if n := probeCount(t, inB); n != 5 {
		t.Errorf("B has %d probes, want 5", n)
	}
	if has, _ := db.Table(fixture.Table).Where("slug", "like", "a-%").Exists(inB); has {
		t.Error("A's writes reached B's database")
	}
}

// AC-24.5
func TestATenantBehindTheRequiredSchemaGetsTheNeutralError(t *testing.T) {
	client := tests.New(t, fixture.Option)
	current := tenancytest.NewTenant(t, client)
	behind := tenancytest.NewTenant(t, client, tenancytest.Behind)
	staff := tenancytest.ActingAsStaff(t, client, current, behind)

	staff.PostJSON(probesURL(behind), fixture.NewProbe{Slug: "new-code", Name: "x"}).
		AssertStatus(http.StatusServiceUnavailable).AssertJSONPath("message", "Service temporarily unavailable.")
	staff.PostJSON(probesURL(current), fixture.NewProbe{Slug: "new-code", Name: "x"}).AssertCreated()

	if n := probeCount(t, tenancytest.Context(t, client, current)); n != 1 {
		t.Errorf("current tenant has %d probes, want 1", n)
	}
}
