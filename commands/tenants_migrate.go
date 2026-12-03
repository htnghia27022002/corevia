package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tenancy/pools"
)

// TenantsMigrate brings tenant databases to the release's tenant schema, tenant by tenant
// (US-24, ADR-0008 §5.4). Workers touch only tenant databases; this goroutine alone writes the
// central bookkeeping.
type TenantsMigrate struct {
	tenant      int64
	cohort      string
	concurrency int
	force       bool
	dryRun      bool
}

func (*TenantsMigrate) Name() string { return "tenants:migrate" }

func (*TenantsMigrate) Description() string {
	return "Run pending tenant migrations on every tenant database"
}

func (m *TenantsMigrate) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&m.tenant, "tenant", 0, "migrate only the tenant with this `id`")
	flags.StringVar(&m.cohort, "cohort", "all", "rollout `cohort`: canary, rest or all")
	flags.IntVar(&m.concurrency, "concurrency", 8, "tenant databases migrated at the same time")
	flags.BoolVar(&m.force, "force", false, "run in production")
	flags.BoolVar(&m.dryRun, "dry-run", false, "list the tenants that would be migrated")
}

func (m *TenantsMigrate) Run(ctx context.Context, c *console.Console) error {
	if config.From(ctx).App.Env == "production" && !m.force {
		return errors.New("tenants:migrate changes production tenant databases: run it with --force")
	}
	if !slices.Contains([]string{"canary", "rest", "all"}, m.cohort) {
		return fmt.Errorf("unknown cohort %q: use canary, rest or all", m.cohort)
	}

	set := services.From(ctx).TenantMigrations
	targets, err := rolloutTargets(ctx, newestMigration(set), m.tenant, m.cohort)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		c.Info("Every tenant database is current.")
		return nil
	}

	if m.dryRun {
		rows := make([][]string, len(targets))
		for i, target := range targets {
			rows[i] = []string{tenantID(target), target.Tenant.Slug, versionOf(target.Database.SchemaVersion), "pending"}
		}
		c.Table([]string{"Tenant", "Slug", "Version", "Status"}, rows)
		return nil
	}

	return migrateTenants(ctx, c, targets, set, max(m.concurrency, 1))
}

// rollout is one tenant's result.
type rollout struct {
	target  pools.Target
	from    *string
	to      *string
	failed  string
	err     error
	started time.Time
}

// migrateTenants migrates each target with a bounded pool of workers, records every result
// centrally as it arrives, prints a report, and fails naming every failed tenant (AC-24.2).
func migrateTenants(ctx context.Context, c *console.Console, targets []pools.Target, set []db.Migration, concurrency int) error {
	admin := services.From(ctx).TenantAdmin
	queue := make(chan pools.Target)
	results := make(chan rollout)

	var workers sync.WaitGroup
	for range min(concurrency, len(targets)) {
		workers.Go(func() {
			for target := range queue {
				results <- migrateTenant(ctx, admin, target, set)
			}
		})
	}
	go func() {
		for _, target := range targets {
			queue <- target
		}
		close(queue)
		workers.Wait()
		close(results)
	}()

	var done []rollout
	var failures []string
	for result := range results {
		if err := record(ctx, set, result); err != nil {
			result.err = errors.Join(result.err, fmt.Errorf("recording the result: %w", err))
		}
		if result.err != nil {
			failures = append(failures, describeFailure(result))
		}
		done = append(done, result)
	}

	slices.SortFunc(done, func(a, b rollout) int { return int(a.target.Tenant.ID - b.target.Tenant.ID) })
	rows := make([][]string, len(done))
	for i, r := range done {
		status := "migrated"
		if r.err != nil {
			status = "failed"
		}
		rows[i] = []string{tenantID(r.target), r.target.Tenant.Slug, versionOf(r.from), versionOf(r.to), status, r.failed}
	}
	c.Table([]string{"Tenant", "Slug", "From", "To", "Status", "Failed migration"}, rows)

	if len(failures) > 0 {
		slices.Sort(failures)
		return fmt.Errorf("the tenant schema rollout failed for %d of %d tenants: %s", len(failures), len(done), strings.Join(failures, "; "))
	}
	c.Successf("Migrated %d tenant databases.", len(done))

	return nil
}

// migrateTenant runs the pending migrations on one tenant database as the migrator. It reads
// nothing from and writes nothing to the central database.
func migrateTenant(ctx context.Context, admin pools.Admin, target pools.Target, set []db.Migration) rollout {
	r := rollout{target: target, from: target.Database.SchemaVersion, to: target.Database.SchemaVersion, started: date.Now(ctx)}

	url, err := admin.MigratorURL(target)
	if err != nil {
		r.err = err
		return r
	}
	pool, err := db.Open(db.Config{URL: url, Name: "tenant_migrator", MaxConnections: 2}, postgres.Driver)
	if err != nil {
		// db.Open's error may quote the URL, so only the fact is kept...
		r.err = errors.New("opening the migrator's connection failed")
		return r
	}
	defer pool.Close()

	var current string
	migrator := db.Migrator{DB: pool, Migrations: set, Starting: func(name string) { current = name }}
	if _, err := migrator.Migrate(ctx); err != nil {
		r.err, r.failed = err, current
	}

	statuses, err := migrator.Status(ctx)
	if err != nil {
		r.err = errors.Join(r.err, err)
		return r
	}
	for _, s := range statuses {
		if s.Batch > 0 && s.Registered && (r.to == nil || s.Name > *r.to) {
			r.to = &s.Name
		}
	}

	return r
}

// record writes one tenant's result to the registry and its migration history.
func record(ctx context.Context, set []db.Migration, r rollout) error {
	now := date.Now(ctx)
	row := r.target.Database
	run := models.TenantMigrationRun{
		TenantID: r.target.Tenant.ID, FromVersion: r.from, ToVersion: r.to,
		Status: models.RunSucceeded, StartedAt: r.started, FinishedAt: &now,
	}

	row.SchemaVersion, row.SchemaError = r.to, nil
	switch {
	case r.err != nil:
		message := r.err.Error()
		row.SchemaStatus, row.SchemaError = models.SchemaFailed, &message
		run.Status, run.Error = models.RunFailed, &message
		if r.failed != "" {
			run.FailedMigration = &r.failed
		}
	case r.to != nil && *r.to >= newestMigration(set):
		row.SchemaStatus, row.MigratedAt = models.SchemaCurrent, &now
	default:
		row.SchemaStatus, row.MigratedAt = models.SchemaBehind, &now
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Save(ctx, &row); err != nil {
			return err
		}

		return model.Create(ctx, &run)
	})
}

// tenantDatabases lists the ready databases of tenants that are not purged, in tenant order.
// These are the rollout's targets (BR-16, AC-24.1).
func tenantDatabases(ctx context.Context) ([]pools.Target, error) {
	rows, err := model.Query[models.TenantDatabase]().
		With("tenant", "cluster").
		WhereEq("status", string(models.DatabaseReady)).
		OrderBy("tenant_id").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing tenant databases: %w", err)
	}

	var targets []pools.Target
	for _, row := range rows {
		if row.Tenant == nil || row.Cluster == nil || row.Tenant.Status == models.Purged {
			continue
		}
		targets = append(targets, pools.Target{Tenant: *row.Tenant, Database: row, Cluster: *row.Cluster})
	}

	return targets, nil
}

// rolloutTargets narrows tenantDatabases to the chosen tenant or cohort, and skips tenants
// already recorded current at the newest migration (AC-24.4).
func rolloutTargets(ctx context.Context, newest string, tenant int64, cohort string) ([]pools.Target, error) {
	all, err := tenantDatabases(ctx)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(all, func(target pools.Target) bool {
		switch {
		case tenant != 0 && target.Tenant.ID != tenant:
			return true
		case cohort != "all" && target.Tenant.RolloutCohort != cohort:
			return true
		}

		return schemaState(target.Database, newest) == models.SchemaCurrent
	}), nil
}

// schemaState is a database's rollout state against the newest migration of the set.
func schemaState(row models.TenantDatabase, newest string) models.SchemaStatus {
	switch {
	case row.SchemaStatus == models.SchemaFailed:
		return models.SchemaFailed
	case row.SchemaVersion == nil || *row.SchemaVersion < newest:
		return models.SchemaBehind
	}

	return models.SchemaCurrent
}

func newestMigration(set []db.Migration) string {
	newest := ""
	for _, m := range set {
		newest = max(newest, m.Name)
	}

	return newest
}

func describeFailure(r rollout) string {
	if r.failed == "" {
		return fmt.Sprintf("tenant %d (%s): %v", r.target.Tenant.ID, r.target.Tenant.Slug, r.err)
	}

	return fmt.Sprintf("tenant %d (%s) at migration %s", r.target.Tenant.ID, r.target.Tenant.Slug, r.failed)
}

func tenantID(target pools.Target) string {
	return strconv.FormatInt(target.Tenant.ID, 10)
}

func versionOf(version *string) string {
	if version == nil {
		return "-"
	}

	return *version
}
