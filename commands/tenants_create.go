package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/console"

	"app/models"
	"app/tenancy"
)

// TenantsCreate creates one local tenant with a database of its own at the current tenant
// schema. Like tenants:demo it is a test-and-seed path that refuses production (BR-12); real
// provisioning is ProvisionTenant (COR-05).
type TenantsCreate struct {
	slug   string
	name   string
	cohort string
}

func (*TenantsCreate) Name() string { return "tenants:create" }

func (*TenantsCreate) Description() string {
	return "Create a local tenant and its database"
}

func (t *TenantsCreate) Flags(flags *flag.FlagSet) {
	flags.StringVar(&t.slug, "slug", "", "tenant `slug`, its subdomain: lowercase letters, digits and hyphens")
	flags.StringVar(&t.name, "name", "", "display `name` (defaults to the slug)")
	flags.StringVar(&t.cohort, "cohort", "rest", "rollout `cohort`: canary or rest")
}

func (t *TenantsCreate) Run(ctx context.Context, c *console.Console) error {
	if t.slug == "" {
		return errors.New("pass the tenant slug with --slug")
	}
	if !slices.Contains([]string{"canary", "rest"}, t.cohort) {
		return fmt.Errorf("unknown cohort %q: use canary or rest", t.cohort)
	}
	name := t.name
	if name == "" {
		name = strings.ToLower(strings.TrimSpace(t.slug))
	}

	// The shared availability check refuses an invalid, reserved or taken slug, so a rerun fails
	// instead of reporting the existing tenant as ready (F-002 D-9, AC-6.5)...
	tenant := models.Tenant{Slug: t.slug, Name: name, Status: models.Active, RolloutCohort: t.cohort}

	return createLocalTenants(ctx, c, []models.Tenant{tenant}, tenancy.CreateTenant, "The tenant is ready.")
}
