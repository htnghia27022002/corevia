package architecture_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"app/bootstrap"
	"app/database/migrations/tenant"
)

var timestamped = regexp.MustCompile(`^\d{4}_\d{2}_\d{2}_\d{6}_[a-z0-9_]+$`)

// AC-18.1
func TestEveryMigrationIsInExactlyOneSet(t *testing.T) {
	assertNone(t, checkMigrationFiles(t, repoRoot(t)))
}

func TestTheMigrationFileGuardNamesAnUnregisteredOrMisplacedMigration(t *testing.T) {
	violations := checkMigrationFiles(t, fixtureRoot(t, "migrationsets"))

	assertNames(t, violations, "createStray", "2026_01_01_000001_create_widgets")
}

// AC-18.6
func TestNoMigrationIsInBothSetsOrCrossesDatabases(t *testing.T) {
	central, err := laravel.Migrations(bootstrap.Options())
	if err != nil {
		t.Fatal(err)
	}

	assertNone(t, checkSets(central, bootstrap.TenantMigrations(), tenant.Required))
}

func TestTheMigrationSetGuardNamesOverlapsBadNamesAndAMissingRequirement(t *testing.T) {
	central := []db.Migration{{Name: "2026_01_01_000000_create_users_table"}}
	tenantSet := []db.Migration{{Name: "2026_01_01_000000_create_users_table"}, {Name: "create_orders"}}

	violations := checkSets(central, tenantSet, "2026_02_02_000000_newer")

	assertNames(t, violations, "2026_01_01_000000_create_users_table", "create_orders", "2026_02_02_000000_newer")
}

// checkSets compares the registered sets: no name in both, timestamped tenant names (schema
// versions compare as strings), and tenant.Required in the tenant set.
func checkSets(central, tenantSet []db.Migration, required string) []string {
	var violations []string
	for _, m := range tenantSet {
		if slices.ContainsFunc(central, func(c db.Migration) bool { return c.Name == m.Name }) {
			violations = append(violations, fmt.Sprintf("migration %s is in both the central and the tenant set", m.Name))
		}
		if !timestamped.MatchString(m.Name) {
			violations = append(violations, fmt.Sprintf("tenant migration %s does not start with a YYYY_MM_DD_HHMMSS timestamp", m.Name))
		}
	}
	if !slices.ContainsFunc(tenantSet, func(m db.Migration) bool { return m.Name == required }) {
		violations = append(violations, fmt.Sprintf("tenant.Required %s is not a migration of the tenant set", required))
	}

	return violations
}

// migrationDirs are the directories that hold migration files: central, Core's tenant set, and
// each module's migrations.
func migrationDirs(root string) []string {
	dirs := []string{"database/migrations", "database/migrations/tenant"}
	modules, _ := filepath.Glob(filepath.Join(root, "modules", "*", "internal", "migrations"))
	for _, dir := range modules {
		rel, _ := filepath.Rel(root, dir)
		dirs = append(dirs, filepath.ToSlash(rel))
	}

	return dirs
}

// migrationDir is what one directory's Go files declare and register.
type migrationDir struct {
	listed map[string]bool // Name: values of db.Migration literals
	runs   map[string]bool // Run: functions of db.Migration literals
	files  map[string]*ast.File
}

// checkMigrationFiles fails when a migration func in a timestamped file is in no list, or when a
// list names a migration whose file sits in another set's directory.
func checkMigrationFiles(t testing.TB, root string) []string {
	t.Helper()

	dirs := map[string]migrationDir{}
	for _, dir := range migrationDirs(root) {
		dirs[dir] = readMigrationDir(t, filepath.Join(root, dir))
	}
	fileDir := func(stem string) string {
		for dir, d := range dirs {
			if _, ok := d.files[stem]; ok {
				return dir
			}
		}
		return ""
	}

	var violations []string
	for dir, d := range dirs {
		for stem, file := range d.files {
			if !timestamped.MatchString(stem) {
				continue
			}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && !d.runs[fn.Name.Name] {
					violations = append(violations, fmt.Sprintf("%s/%s.go: migration func %s is in no migration list", dir, stem, fn.Name.Name))
				}
			}
		}
		for name := range d.listed {
			if other := fileDir(name); other != "" && other != dir {
				violations = append(violations, fmt.Sprintf("migration %s is listed in %s, but its file sits in %s", name, dir, other))
			}
		}
	}
	slices.Sort(violations)

	return violations
}

func readMigrationDir(t testing.TB, dir string) migrationDir {
	t.Helper()

	d := migrationDir{listed: map[string]bool{}, runs: map[string]bool{}, files: map[string]*ast.File{}}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return d
	}
	if err != nil {
		t.Fatalf("architecture: reading %s: %v", dir, err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("architecture: %v", err)
		}
		d.files[strings.TrimSuffix(name, ".go")] = file

		ast.Inspect(file, func(node ast.Node) bool {
			kv, ok := node.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			key, _ := kv.Key.(*ast.Ident)
			switch {
			case key == nil:
			case key.Name == "Name":
				if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					value, _ := strconv.Unquote(lit.Value)
					d.listed[value] = true
				}
			case key.Name == "Run":
				if ident, ok := kv.Value.(*ast.Ident); ok {
					d.runs[ident.Name] = true
				}
			}
			return true
		})
	}

	return d
}
