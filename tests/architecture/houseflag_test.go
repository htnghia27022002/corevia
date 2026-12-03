package architecture_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC-16.3
func TestModulesDoNotReadTheHouseFlag(t *testing.T) {
	assertNone(t, checkHouseFlag(t, repoRoot(t)))
}

func TestTheHouseFlagGuardNamesTheFile(t *testing.T) {
	violations := checkHouseFlag(t, fixtureRoot(t, "houseflag"))

	assertNames(t, violations, "modules/cms/internal/pages/pages.go:6", "modules/cms/internal/pages/pages_test.go:5")
}

// checkHouseFlag fails when is_house or IsHouse appears in any Go file under modules/: the house
// tenant is a tenant like any other to module code (ADR-0007).
func checkHouseFlag(t testing.TB, root string) []string {
	t.Helper()

	var violations []string
	for _, f := range goFiles(t, root, true, "modules") {
		file, err := os.Open(filepath.Join(root, f.path))
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(file)
		for n := 1; lines.Scan(); n++ {
			if text := lines.Text(); strings.Contains(text, "is_house") || strings.Contains(text, "IsHouse") {
				violations = append(violations, fmt.Sprintf("%s:%d: module code reads the house flag", f.path, n))
			}
		}
		file.Close()
	}

	return violations
}
