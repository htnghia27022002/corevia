package architecture_test

import (
	"fmt"
	"go/ast"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"app/jobs"
	"app/tenancy"
)

// AC-6.6
func TestEveryJobTypeIsTenantScopedOrAllowListed(t *testing.T) {
	root := repoRoot(t)

	assertNone(t, checkJobs(t, root, jobDirs(root), jobs.PlatformJobs))
	assertNone(t, checkRegisteredJobs(jobs.All, jobs.PlatformJobs))
}

func TestTheJobGuardNamesEveryUnscopedJob(t *testing.T) {
	root := fixtureRoot(t, "jobs")

	violations := checkJobs(t, root, []string{"jobs"}, map[string]string{"jobs.PruneSessions": "Central housekeeping.", "jobs.Unexplained": " "})

	assertNames(t, violations, "jobs.WithoutMiddleware", "jobs.MiddlewareNotFirst", "jobs.WithModel", "queue:\"model\"", "jobs.Platform ", "jobs.Unexplained")
	if text := strings.Join(violations, "\n"); strings.Contains(text, "jobs.Scoped ") || strings.Contains(text, "jobs.PruneSessions") {
		t.Errorf("valid jobs were reported:\n%s", text)
	}
	assertNames(t, checkRegisteredJobs([]any{unscopedJob{}}, nil), "unscopedJob")
}

type unscopedJob struct{ TenantID tenancy.ID }

// jobDirs are the directories whose Handle(ctx) types are jobs: the app's jobs and listeners, each
// module's, and the test fixture, whose jobs are checked like production ones.
func jobDirs(root string) []string {
	dirs := []string{"jobs", "listeners", "tenancy/tenancytest/fixture"}
	for _, kind := range []string{"jobs", "listeners"} {
		matches, _ := filepath.Glob(filepath.Join(root, "modules", "*", "internal", kind))
		for _, dir := range matches {
			rel, _ := filepath.Rel(root, dir)
			dirs = append(dirs, filepath.ToSlash(rel))
		}
	}

	return dirs
}

// checkJobs fails for a job type (a type with Handle(context.Context) error) that is neither a
// tenant job nor on the allow-list with a reason. A tenant job has TenantID tenancy.ID, implements
// tenancy.Scoped, puts tenancy.Job first in Middleware, and has no queue:"model" field (C-5).
func checkJobs(t testing.TB, root string, dirs []string, platform map[string]string) []string {
	t.Helper()

	var violations []string
	for key, reason := range platform {
		if strings.TrimSpace(reason) == "" {
			violations = append(violations, fmt.Sprintf("platform job %s has no reason", key))
		}
	}
	for _, typ := range declaredTypes(t, root, dirs...) {
		if !typ.hasMethod("Handle", "context.Context") {
			continue
		}
		key := typ.key()
		if _, ok := platform[key]; ok {
			continue
		}
		if !typ.tenantScoped {
			violations = append(violations, fmt.Sprintf("%s (%s): job %s has no TenantID tenancy.ID and is not in jobs.PlatformJobs", typ.at, key, key))
			continue
		}
		if !typ.hasMethod("Tenant", "") {
			violations = append(violations, fmt.Sprintf("%s: tenant job %s does not implement tenancy.Scoped", typ.at, key))
		}
		if !typ.jobMiddlewareFirst {
			violations = append(violations, fmt.Sprintf("%s: tenant job %s does not put tenancy.Job first in Middleware", typ.at, key))
		}
		for _, field := range typ.modelFields {
			violations = append(violations, fmt.Sprintf("%s: tenant job %s has the queue:\"model\" field %s, which reloads on the central database (C-5)", typ.at, key, field))
		}
	}
	slices.Sort(violations)

	return violations
}

// checkRegisteredJobs checks the jobs.All values at run time, by type.
func checkRegisteredJobs(registered []any, platform map[string]string) []string {
	scoped := reflect.TypeFor[tenancy.Scoped]()
	var violations []string
	for _, job := range registered {
		typ := reflect.TypeOf(job)
		key := path.Base(typ.PkgPath()) + "." + typ.Name()
		if _, ok := platform[key]; ok {
			continue
		}
		if !typ.Implements(scoped) {
			violations = append(violations, fmt.Sprintf("registered job %s implements neither tenancy.Scoped nor is in jobs.PlatformJobs", key))
		}
	}

	return violations
}

// declaredType is what the guards need to know about a type declared in a scanned directory.
type declaredType struct {
	pkg, name, at      string
	methods            map[string]string // method name -> first parameter's type
	tenantScoped       bool
	jobMiddlewareFirst bool
	modelFields        []string
}

func (d declaredType) key() string { return d.pkg + "." + d.name }

func (d declaredType) hasMethod(name, firstParam string) bool {
	param, ok := d.methods[name]

	return ok && param == firstParam
}

func declaredTypes(t testing.TB, root string, dirs ...string) []declaredType {
	t.Helper()

	types := map[string]*declaredType{}
	get := func(pkg, name string) *declaredType {
		key := pkg + "." + name
		if types[key] == nil {
			types[key] = &declaredType{pkg: pkg, name: name, methods: map[string]string{}}
		}
		return types[key]
	}

	for _, f := range goFiles(t, root, false, dirs...) {
		pkg := f.file.Name.Name
		imports := f.imports()
		for _, decl := range f.file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					typ := get(pkg, ts.Name.Name)
					typ.at = f.at(ts)
					if st, ok := ts.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							for _, name := range field.Names {
								if fpkg, fname, ok := f.selector(field.Type, imports); ok && name.Name == "TenantID" && fpkg == "app/tenancy" && fname == "ID" {
									typ.tenantScoped = true
								}
								if field.Tag != nil && strings.Contains(reflect.StructTag(strings.Trim(field.Tag.Value, "`")).Get("queue"), "model") {
									typ.modelFields = append(typ.modelFields, name.Name)
								}
							}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil || len(d.Recv.List) == 0 {
					continue
				}
				recv := d.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				ident, ok := recv.(*ast.Ident)
				if !ok {
					continue
				}
				typ := get(pkg, ident.Name)
				typ.methods[d.Name.Name] = firstParam(f, d)
				if d.Name.Name == "Middleware" {
					typ.jobMiddlewareFirst = firstMiddlewareIsJob(f, d, imports)
				}
			}
		}
	}

	var out []declaredType
	for _, typ := range types {
		out = append(out, *typ)
	}
	slices.SortFunc(out, func(a, b declaredType) int { return strings.Compare(a.key(), b.key()) })

	return out
}

// firstParam renders the first parameter's type as "pkg.Name" or "*pkg.Name", or "" for none.
func firstParam(f sourceFile, fn *ast.FuncDecl) string {
	params := fn.Type.Params.List
	if len(params) == 0 {
		return ""
	}
	expr, star := params[0].Type, ""
	if s, ok := expr.(*ast.StarExpr); ok {
		expr, star = s.X, "*"
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok {
			return star + x.Name + "." + sel.Sel.Name
		}
	}

	return "?"
}

// firstMiddlewareIsJob reports whether Middleware returns a list whose first element is tenancy.Job(...).
func firstMiddlewareIsJob(f sourceFile, fn *ast.FuncDecl, imports map[string]string) bool {
	found := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		ret, ok := node.(*ast.ReturnStmt)
		if !ok || len(ret.Results) == 0 {
			return true
		}
		list, ok := ret.Results[0].(*ast.CompositeLit)
		if !ok || len(list.Elts) == 0 {
			return true
		}
		if call, ok := list.Elts[0].(*ast.CallExpr); ok {
			pkg, name, _ := f.selector(call.Fun, imports)
			found = pkg == "app/tenancy" && name == "Job"
		}
		return false
	})

	return found
}
