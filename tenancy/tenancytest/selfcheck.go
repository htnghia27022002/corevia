package tenancytest

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/database/migrations"
	"app/models"
	"app/tenancy"
)

// SelfCheck fails t when the test setup would let isolation tests pass unenforced (AC-4.6):
// two tenants on one database, a tenant whose database is not its registry row's, central tables
// in a tenant database, or an extension that reaches other databases. NewTenant runs it.
func SelfCheck(t testing.TB, client *laraveltest.Client) {
	t.Helper()

	st, ok := states.Load(client)
	if !ok {
		return
	}

	ctx := client.Context()
	seen := map[string]models.Tenant{}
	for _, tenant := range st.(*state).ownTenants() {
		current, err := model.Find[models.Tenant](ctx, tenant.ID)
		if err != nil {
			t.Errorf("tenancytest self-check: reading tenant %q: %v", tenant.Slug, err)
			continue
		}
		if !current.IsEnterable() {
			continue
		}
		row, err := registryRow(ctx, tenant)
		if err != nil {
			t.Errorf("tenancytest self-check: reading the registry row of tenant %q: %v", tenant.Slug, err)
			continue
		}

		err = tenancy.Run(ctx, tenancy.ID(tenant.ID), func(ctx context.Context) error {
			database, err := db.SelectOne[string](ctx, "select current_database()")
			if err != nil {
				return err
			}
			if database != row.Database {
				t.Errorf("tenancytest self-check: tenant %q runs on database %s, but its registry row names %s", tenant.Slug, database, row.Database)
			}
			if other, ok := seen[database]; ok {
				t.Errorf("tenancytest self-check: tenants %q and %q share the database %s", other.Slug, tenant.Slug, database)
			}
			seen[database] = tenant

			for _, problem := range isolationProblems(ctx) {
				t.Errorf("tenancytest self-check: tenant %q: %s", tenant.Slug, problem)
			}

			return nil
		})
		if err != nil {
			t.Errorf("tenancytest self-check: entering tenant %q: %v", tenant.Slug, err)
		}
	}
}

// isolationProblems lists what makes the tenant database bound to ctx unfit for isolation tests.
func isolationProblems(ctx context.Context) []string {
	var problems []string

	tables, err := schema.Tables(ctx)
	if err != nil {
		return []string{fmt.Sprintf("listing tables: %v", err)}
	}
	for _, table := range tables {
		if _, central := migrations.CentralTables[table.Name]; central {
			if _, dual := migrations.DualHomed[table.Name]; !dual {
				problems = append(problems, fmt.Sprintf("the tenant database has the central table %s", table.Name))
			}
		}
	}

	extensions, err := db.Select[string](ctx, "select extname from pg_extension where extname in ('dblink', 'postgres_fdw')")
	if err != nil {
		return append(problems, fmt.Sprintf("listing extensions: %v", err))
	}
	slices.Sort(extensions)
	for _, extension := range extensions {
		problems = append(problems, fmt.Sprintf("the tenant database has the extension %s, which reaches other databases", extension))
	}

	return problems
}
