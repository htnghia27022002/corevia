package architecture_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// AC-20.3
func TestTheQualityGateRunsTheIsolationChecks(t *testing.T) {
	assertNone(t, checkGate(t, repoRoot(t)))
}

func TestTheGateGuardNamesEveryMissingStep(t *testing.T) {
	violations := checkGate(t, fixtureRoot(t, "gate"))

	assertNames(t, violations, "isolation guards", "isolation roles", "isolation-roles", "--skip-roles")
}

// checkGate fails when scripts/verify.sh lacks the guard step, the full test run or the roles
// step, or when CI lacks the verify run, the isolation-roles job, or skips the roles suite.
func checkGate(t testing.TB, root string) []string {
	t.Helper()

	verify := read(t, filepath.Join(root, "scripts", "verify.sh"))
	ci := read(t, filepath.Join(root, ".github", "workflows", "ci.yml"))

	var violations []string
	require := func(ok bool, problem string) {
		if !ok {
			violations = append(violations, problem)
		}
	}

	require(strings.Contains(verify, `step "isolation guards"`) && strings.Contains(verify, "go test -count=1 ./tests/architecture/..."),
		`scripts/verify.sh has no "isolation guards" step running go test ./tests/architecture/...`)
	require(strings.Contains(verify, "go test -count=1 ./..."), "scripts/verify.sh does not run go test ./...")
	require(strings.Contains(verify, `step "isolation roles"`) && strings.Contains(verify, "scripts/ci/roles.sh"),
		`scripts/verify.sh has no "isolation roles" step running scripts/ci/roles.sh`)
	require(strings.Index(verify, `step "isolation guards"`) < strings.Index(verify, `step "go test"`),
		"scripts/verify.sh must run the isolation guards before the full suite, so their name shows")

	job := regexp.MustCompile(`(?m)^    isolation-roles:\n((?:        .*\n|\s*\n)*)`).FindStringSubmatch(ci)
	require(job != nil && strings.Contains(job[1], "run: scripts/ci/roles.sh"), "ci.yml has no isolation-roles job running scripts/ci/roles.sh")
	require(strings.Contains(ci, "run: scripts/verify.sh"), "ci.yml does not run scripts/verify.sh")
	require(!strings.Contains(ci, "--skip-roles"), "ci.yml skips the isolation roles suite (--skip-roles)")

	return violations
}

func read(t testing.TB, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("architecture: %v", err)
	}

	return string(data)
}
