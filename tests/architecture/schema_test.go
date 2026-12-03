package architecture_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"app/database/migrations"
	"app/tenancy/tenancytest"
	"app/tests"
)

// AC-18.5
func TestEveryCentralTableHasAReason(t *testing.T) {
	client := tests.New(t)

	central := describe(t, client.Context())
	tables := slices.DeleteFunc(central.tableNames(), func(table string) bool { _, ok := testCopyTables[table]; return ok })

	assertNone(t, checkCentralReasons(tables, migrations.CentralTables))
}

// testCopyTables exist only in the test copies of the central database.
var testCopyTables = map[string]string{
	"laraveltest_build": "RefreshDatabase's record of the build a test copy was made from; never in a deployed database.",
}

func TestTheCentralReasonGuardNamesATableWithoutAReason(t *testing.T) {
	violations := checkCentralReasons([]string{"users", "sessions", "shop_orders"}, map[string]string{"users": "Platform identities.", "sessions": " "})

	assertNames(t, violations, "sessions", "shop_orders")
	if strings.Contains(strings.Join(violations, "\n"), "users") {
		t.Errorf("a table with a reason was reported: %v", violations)
	}
}

// AC-18.7
func TestCentralAndTenantSchemasDoNotOverlap(t *testing.T) {
	client := tests.New(t)
	tenant := tenancytest.NewTenant(t, client)

	assertNone(t, checkSchemas(describe(t, client.Context()), describe(t, tenancytest.Context(t, client, tenant)), migrations.DualHomed, modules(t)))
}

func TestTheSchemaGuardNamesOverlapsTenantIDsDriftAndModuleTablesInCentral(t *testing.T) {
	central := databaseSchema{name: "central_db", tables: map[string][]string{
		"users":       {"email character varying(255) false", "id bigint false"},
		"core_orders": {"id bigint false"},
		"shop_carts":  {"id bigint false"},
	}}
	tenant := databaseSchema{name: "tenant_db", tables: map[string][]string{
		"users":       {"id bigint false"},
		"core_orders": {"id bigint false"},
		"shop_items":  {"id bigint false", "tenant_id bigint false"},
	}}

	violations := checkSchemas(central, tenant, map[string]string{"users": "dual"}, []string{"shop"})

	assertNames(t, violations, "core_orders", "central_db", "tenant_db", "shop_items", "tenant_id", "users", "shop_carts")
}

// databaseSchema is a database's tables with their columns ("name type nullable").
type databaseSchema struct {
	name   string
	tables map[string][]string
}

func (s databaseSchema) tableNames() []string {
	names := make([]string, 0, len(s.tables))
	for name := range s.tables {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

func describe(t testing.TB, ctx context.Context) databaseSchema {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := schema.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}

	s := databaseSchema{name: name, tables: map[string][]string{}}
	for _, table := range tables {
		columns, err := schema.Columns(ctx, table.Name)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range columns {
			s.tables[table.Name] = append(s.tables[table.Name], fmt.Sprintf("%s %s %v", c.Name, c.Type, c.Nullable))
		}
		slices.Sort(s.tables[table.Name])
	}

	return s
}

// modules are the module names, which prefix their tables (ADR-0005).
func modules(t testing.TB) []string {
	t.Helper()

	entries, err := os.ReadDir(repoRoot(t) + "/modules")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names
}

// checkCentralReasons fails for a central table missing from CentralTables or with an empty reason (BR-14).
func checkCentralReasons(tables []string, reasons map[string]string) []string {
	var violations []string
	for _, table := range tables {
		if strings.TrimSpace(reasons[table]) == "" {
			violations = append(violations, fmt.Sprintf("central table %s has no reason in migrations.CentralTables", table))
		}
	}

	return violations
}

// checkSchemas fails when a table is in both databases (other than the dual-homed ones), when a
// dual-homed table's columns differ, when a tenant table has a tenant_id column, or when the
// central database has a module's table.
func checkSchemas(central, tenant databaseSchema, dualHomed map[string]string, modules []string) []string {
	var violations []string
	for _, table := range tenant.tableNames() {
		columns := tenant.tables[table]
		if centralColumns, shared := central.tables[table]; shared {
			_, dual := dualHomed[table]
			switch {
			case !dual:
				violations = append(violations, fmt.Sprintf("table %s is in both the central database %s and the tenant database %s", table, central.name, tenant.name))
			case !slices.Equal(columns, centralColumns):
				violations = append(violations, fmt.Sprintf("dual-homed table %s has different columns in %s %v and %s %v (D-6)", table, central.name, centralColumns, tenant.name, columns))
			}
		}
		if slices.ContainsFunc(columns, func(c string) bool { return strings.HasPrefix(c, "tenant_id ") }) {
			violations = append(violations, fmt.Sprintf("tenant table %s in %s has a tenant_id column", table, tenant.name))
		}
	}
	for _, table := range central.tableNames() {
		for _, module := range modules {
			if strings.HasPrefix(table, module+"_") {
				violations = append(violations, fmt.Sprintf("the central database %s has the module table %s", central.name, table))
			}
		}
	}

	return violations
}
