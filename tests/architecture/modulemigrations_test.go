package architecture_test

import (
	"fmt"
	"go/ast"
	"strings"
	"testing"
)

// ADR-0008 §5.1, ADR-0005 §3: package migrations run on the central database, so a module's
// tables would land there.
func TestModulesDoNotRegisterMigrationsWithTheApplication(t *testing.T) {
	assertNone(t, checkModuleMigrations(t, repoRoot(t)))
}

func TestTheModuleMigrationGuardNamesTheRegisterCall(t *testing.T) {
	violations := checkModuleMigrations(t, fixtureRoot(t, "modulemigrations"))

	assertNames(t, violations, "modules/shop/shop.go:12")
}

// checkModuleMigrations fails when a module's Register calls Migrations on the registrar.
func checkModuleMigrations(t testing.TB, root string) []string {
	t.Helper()

	var violations []string
	for _, f := range goFiles(t, root, false, "modules") {
		if strings.Contains(f.path, "/internal/") {
			continue
		}
		for _, decl := range f.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Register" || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Migrations" {
						violations = append(violations, fmt.Sprintf("%s: a module's Register calls Migrations; export a tenant migration list instead", f.at(call)))
					}
				}
				return true
			})
		}
	}

	return violations
}
