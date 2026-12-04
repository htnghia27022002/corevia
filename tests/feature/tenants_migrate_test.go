package feature_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"app/database/migrations/tenant"
	"app/models"
	"app/services"
	"app/tenancy/tenancytest"
	"app/tests"
)

const rolloutMigration = "2099_01_01_000000_create_rollout_probes"

// rolloutSet is version n (the production tenant set), plus migration n+1 when next is given.
func rolloutSet(next ...func(ctx context.Context) error) []db.Migration {
	set := slices.Clone(tenant.All)
	for _, run := range next {
		set = append(set, db.Migration{Name: rolloutMigration, Run: run})
	}

	return set
}

func createRolloutProbes(ctx context.Context) error {
	return schema.Create(ctx, "rollout_probes", func(table *schema.Blueprint) { table.ID() })
}

// failingOn is migration n+1, which creates its table and then fails on database only.
func failingOn(database string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		if err := createRolloutProbes(ctx); err != nil {
			return err
		}
		current, err := db.SelectOne[string](ctx, "select current_database()")
		if err != nil {
			return err
		}
		if current == database {
			return errors.New("rollout probe failure")
		}

		return nil
	}
}

func useSet(client *laraveltest.Client, set []db.Migration) {
	services.From(client.Context()).TenantMigrations = set
}

func hasTable(t *testing.T, client *laraveltest.Client, database, table string) bool {
	t.Helper()

	pool := open(t, client.Context(), database)
	defer pool.Close()
	has, err := schema.HasTable(pool.Context(context.Background()), table)
	if err != nil {
		t.Fatal(err)
	}

	return has
}

func assertSchema(t *testing.T, client *laraveltest.Client, tenant models.Tenant, version string, status models.SchemaStatus) {
	t.Helper()

	row := databaseRow(t, client.Context(), tenant)
	if row.SchemaVersion == nil || *row.SchemaVersion != version || row.SchemaStatus != status {
		got := "<nil>"
		if row.SchemaVersion != nil {
			got = *row.SchemaVersion
		}
		t.Errorf("tenant %q: schema %s %s, want %s %s", tenant.Slug, got, row.SchemaStatus, version, status)
	}
}

func runCount(t *testing.T, client *laraveltest.Client, tenant models.Tenant) int {
	t.Helper()

	n, err := db.Table("core_tenant_migration_runs").WhereEq("tenant_id", tenant.ID).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func centralMigrations(t *testing.T, client *laraveltest.Client) []string {
	t.Helper()

	names, err := db.Select[string](client.Context(), "select migration from migrations order by migration")
	if err != nil {
		t.Fatal(err)
	}

	return names
}

// AC-24.1
func TestRolloutBringsActiveAndSuspendedTenantsToTheNewVersion(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 2)
	a := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[0]))
	c := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Suspended), tenancytest.OnDatabase(scratch[1]))

	useSet(client, rolloutSet())
	client.Command("tenants:migrate").AssertSuccessful()
	assertSchema(t, client, a, tenant.Required, models.SchemaCurrent)
	assertSchema(t, client, c, tenant.Required, models.SchemaCurrent)

	before := centralMigrations(t, client)
	useSet(client, rolloutSet(createRolloutProbes))
	client.Command("tenants:migrate").
		AssertSuccessful().
		AssertOutputContains(a.Slug).
		AssertOutputContains(c.Slug)

	for _, tenant := range []models.Tenant{a, c} {
		assertSchema(t, client, tenant, rolloutMigration, models.SchemaCurrent)
		if row := databaseRow(t, client.Context(), tenant); row.MigratedAt == nil {
			t.Errorf("tenant %q has no migrated_at", tenant.Slug)
		}
	}
	for _, database := range scratch {
		if !hasTable(t, client, database, "rollout_probes") {
			t.Errorf("%s lacks the table of migration n+1", database)
		}
	}
	if after := centralMigrations(t, client); !slices.Equal(before, after) {
		t.Errorf("central migrations changed: %v -> %v", before, after)
	}
	if has, _ := schema.HasTable(client.Context(), "rollout_probes"); has {
		t.Error("a tenant migration created its table in the central database")
	}
	client.AssertDatabaseHas("core_tenant_migration_runs", db.Values{
		"tenant_id": a.ID, "from_version": tenant.Required, "to_version": rolloutMigration, "status": "succeeded",
	})
}

// AC-24.2
func TestAFailingTenantDoesNotStopTheRollout(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 2)
	a := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[0]))
	b := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[1]))
	useSet(client, rolloutSet())
	client.Command("tenants:migrate").AssertSuccessful()

	useSet(client, rolloutSet(failingOn(scratch[0])))
	client.Command("tenants:migrate --concurrency=2").
		AssertExitCode(1).
		AssertErrorOutputContains(a.Slug).
		AssertErrorOutputContains(rolloutMigration).
		AssertErrorOutputMissing(b.Slug)

	assertSchema(t, client, a, tenant.Required, models.SchemaFailed)
	assertSchema(t, client, b, rolloutMigration, models.SchemaCurrent)
	if hasTable(t, client, scratch[0], "rollout_probes") {
		t.Error("tenant A kept part of the failed migration")
	}
	if !hasTable(t, client, scratch[1], "rollout_probes") {
		t.Error("tenant B was not migrated")
	}
	client.AssertDatabaseHas("core_tenant_migration_runs", db.Values{
		"tenant_id": a.ID, "status": "failed", "failed_migration": rolloutMigration, "to_version": tenant.Required,
	})
}

// AC-24.3
func TestMigrateStatusListsEveryTenantWithItsVersion(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 3)
	a := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[0]))
	b := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[1]))
	useSet(client, rolloutSet(failingOn(scratch[0])))
	client.Command("tenants:migrate").AssertExitCode(1)
	c := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[2]))

	status := client.Command("tenants:migrate-status").AssertExitCode(3)
	for _, want := range []string{
		strconv.FormatInt(a.ID, 10), a.Slug, tenant.Required, "failed",
		strconv.FormatInt(b.ID, 10), b.Slug, rolloutMigration, "current",
		strconv.FormatInt(c.ID, 10), c.Slug, "behind",
	} {
		status.AssertOutputContains(want)
	}

	useSet(client, rolloutSet(createRolloutProbes))
	client.Command("tenants:migrate").AssertSuccessful()
	client.Command("tenants:migrate-status").
		AssertSuccessful().
		AssertOutputMissing("behind").
		AssertOutputMissing("failed")
}

// AC-24.4
func TestRerunMigratesOnlyFailedTenantsAndIsThenANoOp(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 2)
	a := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[0]))
	b := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[1]))
	useSet(client, rolloutSet(failingOn(scratch[0])))
	client.Command("tenants:migrate").AssertExitCode(1)
	bRuns, bMigratedAt := runCount(t, client, b), databaseRow(t, client.Context(), b).MigratedAt

	useSet(client, rolloutSet(createRolloutProbes))
	client.Command("tenants:migrate").
		AssertSuccessful().
		AssertOutputContains(a.Slug).
		AssertOutputMissing(b.Slug)

	assertSchema(t, client, a, rolloutMigration, models.SchemaCurrent)
	if runCount(t, client, b) != bRuns || !databaseRow(t, client.Context(), b).MigratedAt.Equal(*bMigratedAt) {
		t.Error("the rerun touched tenant B, which was already current")
	}

	aRuns := runCount(t, client, a)
	client.Command("tenants:migrate").
		AssertSuccessful().
		AssertErrorOutputContains("Every tenant database is current.")
	if runCount(t, client, a) != aRuns || runCount(t, client, b) != bRuns {
		t.Error("a rollout with nothing to do recorded runs")
	}
	client.Command("tenants:migrate-status").AssertSuccessful()
}

func TestRolloutOptionsNarrowTheTargets(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 3)
	canary := tenancytest.NewTenant(t, client, tenancytest.House, tenancytest.OnDatabase(scratch[0]))
	rest := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[1]))
	named := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[2]))
	if _, err := db.Table("core_tenants").WhereEq("id", canary.ID).Update(client.Context(), db.Values{"rollout_cohort": "canary"}); err != nil {
		t.Fatal(err)
	}
	useSet(client, rolloutSet())

	client.Command("tenants:migrate --dry-run").
		AssertSuccessful().
		AssertOutputContains(canary.Slug).
		AssertOutputContains(rest.Slug)
	if hasTable(t, client, scratch[0], "users") {
		t.Error("--dry-run migrated a tenant")
	}

	client.Command("tenants:migrate --cohort=canary").AssertSuccessful().AssertOutputMissing(rest.Slug)
	assertSchema(t, client, canary, tenant.Required, models.SchemaCurrent)
	if hasTable(t, client, scratch[1], "users") {
		t.Error("--cohort=canary migrated a tenant of the rest cohort")
	}

	client.Command("tenants:migrate --tenant=" + strconv.FormatInt(named.ID, 10)).AssertSuccessful().AssertOutputMissing(rest.Slug)
	assertSchema(t, client, named, tenant.Required, models.SchemaCurrent)

	client.Command("tenants:migrate --cohort=everyone").AssertFailed()
	client.Command("tenants:migrate --cohort=rest").AssertSuccessful().AssertOutputContains(rest.Slug)
}

func TestRolloutNeedsForceInProduction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "PLATFORM_DOMAIN": "corevia.example", "STOREFRONT_DOMAIN": "corevia-shops.example"}))

	client.Command("tenants:migrate").AssertFailed().AssertErrorOutputContains("--force")
}

func TestRolloutSkipsPurgedTenantsAndDatabasesThatAreNotReady(t *testing.T) {
	client := tests.New(t)
	scratch := tenancytest.ScratchDatabases(t, client, 2)
	purged := tenancytest.NewTenant(t, client, tenancytest.WithStatus(models.Purged), tenancytest.OnDatabase(scratch[0]))
	creating := tenancytest.NewTenant(t, client, tenancytest.OnDatabase(scratch[1]))
	if _, err := db.Table("core_tenant_databases").WhereEq("tenant_id", creating.ID).Update(client.Context(), db.Values{"status": "creating"}); err != nil {
		t.Fatal(err)
	}
	useSet(client, rolloutSet())

	client.Command("tenants:migrate").AssertSuccessful().AssertErrorOutputContains("Every tenant database is current.")
	client.Command("tenants:migrate-status").AssertSuccessful().AssertOutputMissing(purged.Slug).AssertOutputMissing(creating.Slug)
}
