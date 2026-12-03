package architecture_test

import (
	"fmt"
	"go/ast"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"app/jobs"
)

// platformDispatch lists files outside the tenancy package that may dispatch directly, for
// platform (control-plane) work, each with its reason. It is empty in F-001a.
var platformDispatch = map[string]string{}

// bannedDispatch are the queue and workflow calls that bypass the Core dispatcher (D-17).
var bannedDispatch = map[string][]string{
	"go.laravel.com/queue":    {"Dispatch", "Bulk", "OnQueue", "Chain", "Batch"},
	"go.laravel.com/workflow": {"Start", "StartOnce", "OnQueue", "Attribute"},
}

// AC-6.2, D-17
func TestTenantWorkIsDispatchedOnlyThroughTheCoreDispatcher(t *testing.T) {
	root := repoRoot(t)

	assertNone(t, checkDispatch(t, root, platformDispatch))
	assertNone(t, checkWorkflows(t, root, workflowDirs(root), jobs.PlatformJobs))
}

func TestTheDispatchGuardNamesDirectDispatchEvenThroughAnAlias(t *testing.T) {
	root := fixtureRoot(t, "dispatch")

	violations := checkDispatch(t, root, nil)

	assertNames(t, violations,
		"modules/shop/internal/jobs/notify.go:23", "queue.Dispatch",
		"modules/shop/internal/jobs/notify.go:24", "queue.From(...).Batch",
		"modules/shop/internal/jobs/notify.go:25", "workflow.Attribute",
	)
	if strings.Contains(strings.Join(violations, "\n"), "tenancy/dispatch.go") {
		t.Errorf("the Core dispatcher itself was reported: %v", violations)
	}
	assertNames(t, checkDispatch(t, root, map[string]string{"modules/shop/internal/jobs/notify.go": ""}), "has no reason")
	assertNames(t, checkWorkflows(t, root, []string{"modules/shop/internal/jobs"}, nil), "jobs.Flow", "tenancy.Scoped")
}

// checkDispatch fails for a direct queue or workflow dispatch outside the tenancy package and its
// tests, unless the file is on the reasoned platform-dispatch allow-list. It matches the imported
// package path, so an import alias does not escape it.
func checkDispatch(t testing.TB, root string, allowed map[string]string) []string {
	t.Helper()

	var violations []string
	for file, reason := range allowed {
		if strings.TrimSpace(reason) == "" {
			violations = append(violations, fmt.Sprintf("platform dispatch file %s has no reason", file))
		}
	}
	for _, f := range goFiles(t, root, false, ".") {
		if path.Dir(f.path) == "tenancy" {
			continue
		}
		if _, ok := allowed[f.path]; ok {
			continue
		}
		imports := f.imports()
		ast.Inspect(f.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if pkg, name, ok := f.selector(call.Fun, imports); ok && slices.Contains(bannedDispatch[pkg], name) {
				violations = append(violations, fmt.Sprintf("%s: %s.%s bypasses the Core dispatcher; use tenancy.Dispatch, Bulk or StartWorkflow", f.at(call), path.Base(pkg), name))
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains([]string{"Dispatch", "Bulk", "Chain", "Batch"}, sel.Sel.Name) {
				if from, ok := sel.X.(*ast.CallExpr); ok {
					if pkg, name, _ := f.selector(from.Fun, imports); pkg == "go.laravel.com/queue" && name == "From" {
						violations = append(violations, fmt.Sprintf("%s: queue.From(...).%s bypasses the Core dispatcher", f.at(call), sel.Sel.Name))
					}
				}
			}
			return true
		})
	}
	slices.Sort(violations)

	return violations
}

// workflowDirs are the directories whose Handle(*workflow.Run) types are workflows.
func workflowDirs(root string) []string {
	dirs := []string{"workflows", "tenancy/tenancytest/fixture"}
	matches, _ := filepath.Glob(filepath.Join(root, "modules", "*", "internal", "workflows"))
	for _, dir := range matches {
		rel, _ := filepath.Rel(root, dir)
		dirs = append(dirs, filepath.ToSlash(rel))
	}

	return dirs
}

// checkWorkflows fails for a workflow type that is neither tenant-scoped (TenantID tenancy.ID and
// tenancy.Scoped) nor on the platform allow-list.
func checkWorkflows(t testing.TB, root string, dirs []string, platform map[string]string) []string {
	t.Helper()

	var violations []string
	for _, typ := range declaredTypes(t, root, dirs...) {
		param, ok := typ.methods["Handle"]
		if !ok || !strings.HasSuffix(param, ".Run") || !strings.HasPrefix(param, "*") {
			continue
		}
		if _, ok := platform[typ.key()]; ok {
			continue
		}
		if !typ.tenantScoped || !typ.hasMethod("Tenant", "") {
			violations = append(violations, fmt.Sprintf("%s: workflow %s does not implement tenancy.Scoped with a TenantID tenancy.ID field", typ.at, typ.key()))
		}
	}

	return violations
}
