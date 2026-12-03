// Package architecture_test holds the static and schema guards of ADR-0005 §8 and ADR-0008
// (F-001 §9). Each guard is a function over a source root, run on the real tree, where it must
// find nothing, and on a fixture tree under testdata, where it must fail and name the offender.
package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// repoRoot is the module root, two directories above this file.
func repoRoot(t testing.TB) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("architecture: cannot locate the repository root")
	}

	return filepath.Join(filepath.Dir(file), "..", "..")
}

func fixtureRoot(t testing.TB, name string) string {
	t.Helper()

	return filepath.Join(repoRoot(t), "tests", "architecture", "testdata", name)
}

// sourceFile is one parsed Go file with its path relative to the root.
type sourceFile struct {
	path string
	fset *token.FileSet
	file *ast.File
	test bool
}

// goFiles parses every Go file under root/dirs, skipping testdata, vendor, node_modules and
// hidden directories.
// With tests false, _test.go files are left out.
func goFiles(t testing.TB, root string, tests bool, dirs ...string) []sourceFile {
	t.Helper()

	var files []sourceFile
	for _, dir := range dirs {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				skip := slices.Contains([]string{"testdata", "vendor", "node_modules"}, entry.Name()) || strings.HasPrefix(entry.Name(), ".")
				if path != base && skip {
					return filepath.SkipDir
				}
				return nil
			}
			isTest := strings.HasSuffix(path, "_test.go")
			if !strings.HasSuffix(path, ".go") || (isTest && !tests) {
				return nil
			}

			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			files = append(files, sourceFile{path: filepath.ToSlash(rel), fset: fset, file: file, test: isTest})

			return nil
		})
		if err != nil {
			t.Fatalf("architecture: reading %s: %v", base, err)
		}
	}

	return files
}

// imports maps each import's local name in f to its path, so a guard matches on the package
// path and an alias does not escape it.
func (f sourceFile) imports() map[string]string {
	names := map[string]string{}
	for _, spec := range f.file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = path
	}

	return names
}

// at is "path:line" of node.
func (f sourceFile) at(node ast.Node) string {
	return f.path + ":" + strconv.Itoa(f.fset.Position(node.Pos()).Line)
}

// selector reports the package path and name of a pkg.Name expression.
func (f sourceFile) selector(expr ast.Expr, imports map[string]string) (string, string, bool) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	path, ok := imports[ident.Name]

	return path, sel.Sel.Name, ok
}

// assertNone fails t with every violation the guard found on the real tree.
func assertNone(t *testing.T, violations []string) {
	t.Helper()

	for _, v := range violations {
		t.Error(v)
	}
}

// assertNames fails t unless the guard found violations that mention every want.
func assertNames(t *testing.T, violations []string, want ...string) {
	t.Helper()

	text := strings.Join(violations, "\n")
	if len(violations) == 0 {
		t.Fatalf("the guard passed its fixture, want violations naming %v", want)
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("the guard's violations do not name %q:\n%s", w, text)
		}
	}
}
