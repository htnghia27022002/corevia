package feature_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tenancy"
	"app/tests"
)

// AC-6.6
func TestTheAvailabilityCheckAnswersEachOutcome(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	if _, err := factories.Tenant.Create(ctx, func(tenant *models.Tenant) { tenant.Slug = "acme" }); err != nil {
		t.Fatal(err)
	}
	tenants := countRows(t, ctx, "core_tenants")
	reserved := countRows(t, ctx, "core_reserved_slugs")

	cases := []struct {
		name string
		want tenancy.Availability
	}{
		{"acme", tenancy.Taken},
		{"admin", tenancy.Reserved},
		{"Bad_Name", tenancy.Invalid},
		{"newshop", tenancy.Available},
	}
	for _, tc := range cases {
		check, err := tenancy.CheckName(ctx, tc.name)
		if err != nil {
			t.Fatalf("CheckName(%q): %v", tc.name, err)
		}
		if check.Availability != tc.want || check.Reason == "" {
			t.Errorf("CheckName(%q) = %+v, want %q with a reason", tc.name, check, tc.want)
		}
		if (check.Err() == nil) != (tc.want == tenancy.Available) {
			t.Errorf("CheckName(%q).Err() = %v", tc.name, check.Err())
		}
	}

	if countRows(t, ctx, "core_tenants") != tenants || countRows(t, ctx, "core_reserved_slugs") != reserved {
		t.Error("the availability check changed data")
	}
}

func TestTheAvailabilityCheckNormalisesAndExplains(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	cases := map[string]struct {
		availability tenancy.Availability
		normalised   string
		reason       string
	}{
		"Admin":                 {tenancy.Reserved, "admin", "reserved"},
		" WWW ":                 {tenancy.Reserved, "www", "reserved"},
		"signup":                {tenancy.Reserved, "signup", "reserved"},
		"corevia":               {tenancy.Reserved, "corevia", "reserved"},
		"NewShop":               {tenancy.Available, "newshop", "available"},
		"demo":                  {tenancy.Available, "demo", "available"},
		"house":                 {tenancy.Available, "house", "available"},
		"xn--acme":              {tenancy.Invalid, "xn--acme", "xn--"},
		"-acme":                 {tenancy.Invalid, "-acme", "hyphen"},
		strings.Repeat("a", 64): {tenancy.Invalid, strings.Repeat("a", 64), "63"},
		strings.Repeat("a", 63): {tenancy.Available, strings.Repeat("a", 63), "available"},
		"":                      {tenancy.Invalid, "", "63"},
		"~42":                   {tenancy.Invalid, "~42", "63"},
		"shop.acme":             {tenancy.Invalid, "shop.acme", "63"},
		"a":                     {tenancy.Available, "a", "available"},
		"a-b":                   {tenancy.Available, "a-b", "available"},
		"acme-":                 {tenancy.Invalid, "acme-", "hyphen"},
		"ac_me":                 {tenancy.Invalid, "ac_me", "63"},
		"асме":                  {tenancy.Invalid, "асме", "63"},
	}
	for name, tc := range cases {
		check, err := tenancy.CheckName(ctx, name)
		if err != nil {
			t.Fatalf("CheckName(%q): %v", name, err)
		}
		if check.Availability != tc.availability || check.Name != tc.normalised || !strings.Contains(check.Reason, tc.reason) {
			t.Errorf("CheckName(%q) = %+v, want %q for %q with a reason mentioning %q", name, check, tc.availability, tc.normalised, tc.reason)
		}
	}
}

// AC-6.7, D-12
func TestAPendingRegistryRowHoldsItsName(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	held := map[string]models.TenantStatus{
		"held":     models.PendingVerification,
		"approval": models.PendingApproval,
		"payment":  models.PendingPayment,
		"gone":     models.Purged,
	}
	for slug, status := range held {
		if _, err := factories.Tenant.Create(ctx, func(tenant *models.Tenant) { tenant.Slug, tenant.Status = slug, status }); err != nil {
			t.Fatal(err)
		}
	}

	for slug, status := range held {
		check, err := tenancy.CheckName(ctx, slug)
		if err != nil || check.Availability != tenancy.Taken || !strings.Contains(check.Reason, "taken") {
			t.Errorf("a %s tenant: CheckName(%q) = %+v (%v), want taken", status, slug, check, err)
		}
	}
}

// AC-6.8
func TestANewReservedWordBlocksCreation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	if _, err := tenancy.CreateTenant(ctx, models.Tenant{Slug: "launchpad", Name: "Before", Status: models.Active}); err != nil {
		t.Fatalf("creating launchpad before it is reserved: %v", err)
	}
	if _, err := factories.ReservedSlug.Create(ctx, func(reserved *models.ReservedSlug) { reserved.Slug = "newsroom" }); err != nil {
		t.Fatal(err)
	}

	_, err := tenancy.CreateTenant(ctx, models.Tenant{Slug: "newsroom", Name: "News", Status: models.Active})
	var refused *tenancy.NameError
	if !errors.As(err, &refused) || refused.Check.Availability != tenancy.Reserved || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("CreateTenant(newsroom) = %v, want a reserved refusal", err)
	}
	client.AssertDatabaseMissing("core_tenants", db.Values{"slug": "newsroom"})
}

func TestCreatingATenantStoresTheNormalisedName(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	tenant, err := tenancy.CreateTenant(ctx, models.Tenant{Slug: " NewShop ", Name: "New Shop", Status: models.Active})
	if err != nil {
		t.Fatal(err)
	}
	if tenant.ID == 0 || tenant.Slug != "newshop" {
		t.Errorf("tenant = %+v, want a stored tenant with the slug newshop", tenant)
	}
	client.AssertDatabaseHas("core_tenants", db.Values{"slug": "newshop", "name": "New Shop"})

	for _, slug := range []string{"newshop", "admin", "bad_name"} {
		_, err := tenancy.CreateTenant(ctx, models.Tenant{Slug: slug, Name: "Again", Status: models.Active})
		if err == nil {
			t.Errorf("CreateTenant(%q) succeeded", slug)
		}
	}
	client.AssertDatabaseCount("core_tenants", 1)
}

// AC-6.10: creations that share the test transaction take turns, so the second one is refused
// by the check or by the unique index, and the transaction stays usable either way.
func TestConcurrentCreationsOfOneNameStoreExactlyOne(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	for _, slug := range []string{"rush", "race", "tie"} {
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = tenancy.CreateTenant(db.Concurrent(ctx), models.Tenant{Slug: slug, Name: slug, Status: models.Active})
			})
		}
		wg.Wait()

		assertOneCreatedOneTaken(t, slug, errs)
		client.AssertDatabaseCount("core_tenants", map[string]int{"rush": 1, "race": 2, "tie": 3}[slug])
	}
}

// AC-6.10: two creations on separate connections both pass the check; the unique index refuses
// the one that inserts second, and that refusal is the same "taken" answer.
func TestTheUniqueIndexSettlesACreationRace(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	central := currentDatabase(t, ctx)
	first, second, watcher := open(t, ctx, central), open(t, ctx, central), open(t, ctx, central)
	defer first.Close()
	defer second.Close()
	defer watcher.Close()
	t.Cleanup(func() {
		cleanup := open(t, ctx, central)
		defer cleanup.Close()
		if _, err := db.Exec(cleanup.Context(context.Background()), "delete from core_tenants where slug = ?", "photofinish"); err != nil {
			t.Errorf("removing the committed race tenant: %v", err)
		}
	})

	tx, err := first.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tenancy.CreateTenant(tx.Context(ctx), models.Tenant{Slug: "photofinish", Name: "First", Status: models.Active}); err != nil {
		t.Fatalf("the first creation: %v", err)
	}

	// second has one connection, so its backend pid is the one the race must see blocked...
	pid, err := db.SelectOne[int](second.Context(ctx), "select pg_backend_pid()")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := tenancy.CreateTenant(second.Context(ctx), models.Tenant{Slug: "photofinish", Name: "Second", Status: models.Active})
		done <- err
	}()
	waitForLockWait(t, watcher.Context(ctx), pid)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		assertOneCreatedOneTaken(t, "photofinish", []error{nil, err})
	case <-time.After(10 * time.Second):
		t.Fatal("the second creation did not finish")
	}
	n, err := db.SelectOne[int](second.Context(ctx), "select count(*) from core_tenants where slug = ?", "photofinish")
	if err != nil || n != 1 {
		t.Errorf("%d committed photofinish tenants (%v), want 1", n, err)
	}
}

func assertOneCreatedOneTaken(t *testing.T, slug string, errs []error) {
	t.Helper()

	created, taken := 0, 0
	for _, err := range errs {
		var refused *tenancy.NameError
		switch {
		case err == nil:
			created++
		case errors.As(err, &refused) && refused.Check.Availability == tenancy.Taken && strings.Contains(err.Error(), "taken"):
			taken++
		default:
			t.Errorf("%s: unexpected error %v", slug, err)
		}
	}
	if created != 1 || taken != 1 {
		t.Errorf("%s: %d created and %d refused as taken, want 1 and 1", slug, created, taken)
	}
}

// waitForLockWait waits until the backend pid is blocked on a lock, which is the second
// creation's insert waiting for the first one's uncommitted row. Filtering by pid keeps another
// session's lock wait from releasing the race early.
func waitForLockWait(t *testing.T, ctx context.Context, pid int) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		n, err := db.SelectOne[int](ctx, "select count(*) from pg_stat_activity where pid = ? and wait_event_type = 'Lock'", pid)
		if err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the second creation never waited on the first one's row")
}

func countRows(t *testing.T, ctx context.Context, table string) int {
	t.Helper()

	n, err := db.Table(table).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return n
}
