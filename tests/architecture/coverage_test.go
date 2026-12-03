package architecture_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"testing"

	"app/tenancy/tenancytest"
	"app/tenancy/tenancytest/fixture"
	"app/tests"
)

// coverageExempt are tenant tables no isolation test can cover, each with its reason.
var coverageExempt = map[string]string{
	"migrations":  "Each tenant database's own migration history, written only by tenants:migrate (ADR-0008 §5.2).",
	fixture.Table: "The test-only fixture table that AssertIsolated's own tests use; never in the production tenant set.",
}

// AC-20.1, AC-20.2
func TestEveryTenantTableIsCoveredByAnIsolationTest(t *testing.T) {
	client := tests.New(t)
	tenant := tenancytest.NewTenant(t, client)
	tables := describe(t, tenancytest.Context(t, client, tenant)).tableNames()

	covered, problems := isolationCoverage(t, repoRoot(t))

	assertNone(t, problems)
	assertNone(t, checkCoverage(tables, covered))
	if !covered["users"] {
		t.Error("the tenant users table is not covered (TestTenantUsersAreIsolated)")
	}
}

func TestTheCoverageGateNamesAnUncoveredTableAndANonLiteralName(t *testing.T) {
	covered, problems := isolationCoverage(t, fixtureRoot(t, "coverage"))

	assertNames(t, problems, "tests/feature/orders_test.go:15", "string literal")
	assertNames(t, checkCoverage([]string{"users", "shop_orders", "shop_order_lines", "shop_carts", "migrations"}, covered), "shop_carts")
	if violations := checkCoverage([]string{"users", "shop_orders", "shop_order_lines"}, covered); len(violations) > 0 {
		t.Errorf("covered tables were reported: %v", violations)
	}
}

// checkCoverage fails for each tenant table that no AssertIsolated resource names (Q-7: child
// tables count when named in Also).
func checkCoverage(tables []string, covered map[string]bool) []string {
	var violations []string
	for _, table := range tables {
		if _, exempt := coverageExempt[table]; !exempt && !covered[table] {
			violations = append(violations, fmt.Sprintf("tenant table %s is not covered by any tenancytest.AssertIsolated call (name it as Table or in Also)", table))
		}
	}

	return violations
}

// isolationCoverage collects Table and Also of every tenancytest.Resource literal in _test.go files
// that call tenancytest.AssertIsolated. Names that are not string literals are problems, because
// the gate cannot read them.
func isolationCoverage(t testing.TB, root string) (map[string]bool, []string) {
	t.Helper()

	covered := map[string]bool{}
	var problems []string
	for _, f := range goFiles(t, root, true, ".") {
		if !f.test {
			continue
		}
		imports := f.imports()
		isTenancytest := func(expr ast.Expr, name string) bool {
			pkg, sel, ok := f.selector(expr, imports)
			return ok && pkg == "app/tenancy/tenancytest" && sel == name
		}

		calls := false
		ast.Inspect(f.file, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok && isTenancytest(call.Fun, "AssertIsolated") {
				calls = true
			}
			return !calls
		})
		if !calls {
			continue
		}

		ast.Inspect(f.file, func(node ast.Node) bool {
			lit, ok := node.(*ast.CompositeLit)
			if !ok || !isTenancytest(lit.Type, "Resource") {
				return true
			}
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				key, _ := kv.Key.(*ast.Ident)
				if !ok || key == nil {
					continue
				}
				switch key.Name {
				case "Table":
					literal(f, kv.Value, covered, &problems)
				case "Also":
					also, ok := kv.Value.(*ast.CompositeLit)
					if !ok {
						problems = append(problems, fmt.Sprintf("%s: Also must be a list of string literals", f.at(kv.Value)))
						continue
					}
					for _, name := range also.Elts {
						literal(f, name, covered, &problems)
					}
				}
			}
			return true
		})
	}
	slices.Sort(problems)

	return covered, problems
}

func literal(f sourceFile, expr ast.Expr, covered map[string]bool, problems *[]string) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		*problems = append(*problems, fmt.Sprintf("%s: a Resource's Table and Also must be string literals", f.at(expr)))
		return
	}
	name, _ := strconv.Unquote(lit.Value)
	covered[name] = true
}
