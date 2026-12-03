package architecture_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// centralAccessAllowed lists files outside Core's tenancy packages that may open databases or
// reach the central handle, each with its reason.
var centralAccessAllowed = map[string]string{
	"tenancy/tenancytest/databases.go":      "Test tooling: creates, migrates and opens the tenant test databases (D-11). Only _test.go files import tenancytest.",
	"tenancy/tenancytest/fixture/probes.go": "Test-only fixture: the leaky Show reads a fixed tenant's database through tenancy.Central and TenantPools on purpose, as AssertIsolated's negative case (AC-19.2).",
}

// tenancyPackages are Core's tenancy packages, the only code that opens databases or leases pools.
var tenancyPackages = []string{"tenancy", "tenancy/pools"}

// centralModels are the central registry's models, which module code never touches (AC-23.7).
var centralModels = []string{"Tenant", "TenantDatabase", "DBCluster", "Membership", "TenantMigrationRun"}

// AC-23.7
func TestModulesDoNotAddressTheCentralDatabase(t *testing.T) {
	assertNone(t, checkCentralAccess(t, repoRoot(t)))
}

func TestTheCentralAccessGuardNamesTheOffendingFiles(t *testing.T) {
	violations := checkCentralAccess(t, fixtureRoot(t, "centralaccess"))

	assertNames(t, violations,
		"modules/shop/internal/orders/orders.go:13", "db.Open", "db.Connection", `"central"`, "tenancy.Central", "models.Tenant", "app/tenancy/pools",
		"commands/report.go:10",
	)
}

// checkCentralAccess fails when code outside Core's tenancy packages opens a database, takes the
// central handle or leases a tenant pool, and when module code names a connection, mentions
// "central", imports the pool package or uses a central model.
func checkCentralAccess(t testing.TB, root string) []string {
	t.Helper()

	var violations []string
	for _, f := range goFiles(t, root, false, ".") {
		inModule := strings.HasPrefix(f.path, "modules/")
		trusted := slices.Contains(tenancyPackages, path.Dir(f.path)) || centralAccessAllowed[f.path] != ""
		imports := f.imports()
		report := func(node ast.Node, what string) {
			violations = append(violations, fmt.Sprintf("%s: %s", f.at(node), what))
		}

		for _, spec := range f.file.Imports {
			if inModule && spec.Path.Value == `"app/tenancy/pools"` {
				report(spec, "module code imports app/tenancy/pools")
			}
		}
		ast.Inspect(f.file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.CallExpr:
				pkg, name, _ := f.selector(n.Fun, imports)
				switch {
				case pkg == "go.laravel.com/db" && name == "Open" && !trusted:
					report(n, "calls db.Open outside Core's tenancy package")
				case pkg == "app/tenancy" && name == "Central" && !trusted:
					report(n, "calls tenancy.Central outside Core's tenancy package")
				case isPoolAcquire(n) && !trusted:
					report(n, "leases a tenant pool (TenantPools.Acquire) outside Core's tenancy package")
				case inModule && pkg == "go.laravel.com/db" && name == "Connection":
					report(n, "module code calls db.Connection")
				}
			case *ast.BasicLit:
				if value, _ := strconv.Unquote(n.Value); inModule && n.Kind == token.STRING && value == "central" {
					report(n, `module code mentions the "central" connection`)
				}
			case *ast.SelectorExpr:
				if pkg, name, ok := f.selector(n, imports); ok && inModule && pkg == "app/models" && slices.Contains(centralModels, name) {
					report(n, "module code uses the central model models."+name)
				}
			}
			return true
		})
	}

	return violations
}

func isPoolAcquire(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Acquire" {
		return false
	}
	pools, ok := sel.X.(*ast.SelectorExpr)

	return ok && pools.Sel.Name == "TenantPools"
}
