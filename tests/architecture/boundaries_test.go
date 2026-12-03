package architecture_test

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// moduleDependencies is the declared module DAG (ADR-0005 §4): a module may call only the
// contract packages of the modules listed here. Each new edge is a reviewed decision.
var moduleDependencies = map[string][]string{}

// ADR-0005 §8 and the tenancytest import ban (§12)
func TestPackagesRespectModuleAndTestToolingBoundaries(t *testing.T) {
	assertNone(t, checkBoundaries(t, repoRoot(t), moduleDependencies))
}

func TestTheBoundaryGuardNamesEveryCrossing(t *testing.T) {
	violations := checkBoundaries(t, fixtureRoot(t, "boundaries"), map[string][]string{"shop": {"crm"}})

	assertNames(t, violations,
		"handlers/shopping/shopping.go:3",
		"modules/shop/internal/cart/cart.go:7", "app/modules/learn/internal/progress",
		"modules/shop/internal/cart/cart.go:5", "app/modules/learn/contract",
		"modules/learn/events/events.go:3",
		"services/reports.go:3", "app/tenancy/tenancytest",
	)
	if text := strings.Join(violations, "\n"); strings.Contains(text, "bootstrap/") || strings.Contains(text, "app/modules/crm/contract") || strings.Contains(text, "app/modules/learn/events") {
		t.Errorf("allowed imports were reported:\n%s", text)
	}
}

// checkBoundaries fails when Core (other than bootstrap) imports a module, when a module imports
// another module other than its events or a declared dependency's contract, when a module's
// events import its internals, and when non-test code outside tenancytest imports tenancytest.
func checkBoundaries(t testing.TB, root string, dependencies map[string][]string) []string {
	t.Helper()

	var violations []string
	for _, f := range goFiles(t, root, false, ".") {
		own, ownRest, inModule := moduleOf(f.path)
		for _, spec := range f.file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			report := func(what string) {
				violations = append(violations, fmt.Sprintf("%s: imports %s: %s", f.at(spec), imported, what))
			}

			if imported == "app/tenancy/tenancytest" || strings.HasPrefix(imported, "app/tenancy/tenancytest/") {
				if !strings.HasPrefix(f.path, "tenancy/tenancytest/") {
					report("test tooling is imported only by _test.go files")
				}
				continue
			}
			other, rest, ok := moduleOf(strings.TrimPrefix(imported, "app/"))
			if !ok || !strings.HasPrefix(imported, "app/modules/") {
				continue
			}

			switch {
			case !inModule:
				if path.Dir(f.path) != "bootstrap" {
					report("Core never imports a module (only bootstrap and tests may)")
				}
			case other == own:
				if strings.HasPrefix(ownRest, "events") && strings.HasPrefix(rest, "internal") {
					report("a module's events never import its internals")
				}
			case strings.HasPrefix(rest, "events"):
			case strings.HasPrefix(rest, "contract"):
				if !slices.Contains(dependencies[own], other) {
					report(fmt.Sprintf("%s -> %s is not in the declared module DAG", own, other))
				}
			default:
				report("modules reach each other only through contract and events")
			}
		}
	}

	return violations
}

// moduleOf splits "modules/<name>/<rest>" into the module name and the rest.
func moduleOf(p string) (string, string, bool) {
	parts := strings.SplitN(p, "/", 3)
	if len(parts) < 2 || parts[0] != "modules" {
		return "", "", false
	}
	if len(parts) == 2 {
		return parts[1], "", true
	}

	return parts[1], parts[2], true
}
