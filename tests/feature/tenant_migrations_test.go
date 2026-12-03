package feature_test

import (
	"regexp"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"app/bootstrap"
	"app/database/migrations/tenant"
	"app/services"
	"app/tests"
)

func TestTheTenantSetReachesServicesAndStaysOutOfTheCentralSet(t *testing.T) {
	client := tests.New(t)

	set := services.From(client.Context()).TenantMigrations
	if !slices.EqualFunc(set, bootstrap.TenantMigrations(), sameName) {
		t.Errorf("services TenantMigrations = %v, want bootstrap.TenantMigrations()", names(set))
	}
	if !slices.ContainsFunc(set, func(m db.Migration) bool { return m.Name == tenant.Required }) {
		t.Errorf("tenant.Required %q is not in the tenant set %v", tenant.Required, names(set))
	}

	central, err := laravel.Migrations(bootstrap.Options())
	if err != nil {
		t.Fatal(err)
	}
	format := regexp.MustCompile(`^\d{4}_\d{2}_\d{2}_\d{6}_`)
	for _, m := range set {
		if slices.ContainsFunc(central, func(c db.Migration) bool { return c.Name == m.Name }) {
			t.Errorf("tenant migration %q is also in the central set", m.Name)
		}
		if !format.MatchString(m.Name) {
			t.Errorf("tenant migration %q does not start with a timestamp", m.Name)
		}
	}
}

func sameName(a, b db.Migration) bool { return a.Name == b.Name }

func names(set []db.Migration) []string {
	out := make([]string, len(set))
	for i, m := range set {
		out[i] = m.Name
	}

	return out
}
