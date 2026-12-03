package fixture

import (
	"context"
	"flag"

	"go.laravel.com/console"
	"go.laravel.com/schedule"

	"app/tenancy"
)

// TouchProbesCommand is the fixture's tenant command: it touches the probes of the tenant named
// with --tenant, and fails without one (AC-7.5, AC-7.6).
type TouchProbesCommand struct {
	tenant int64
}

func (*TouchProbesCommand) Name() string { return "fixture:probes-touch" }

func (*TouchProbesCommand) Description() string { return "Touch the probes of one tenant" }

func (c *TouchProbesCommand) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&c.tenant, "tenant", 0, "the tenant's `id`")
}

func (c *TouchProbesCommand) Run(ctx context.Context, out *console.Console) error {
	return tenancy.Run(ctx, tenancy.ID(c.tenant), func(ctx context.Context) error {
		if err := touch(ctx, "command"); err != nil {
			return err
		}
		out.Linef("Touched the probes of tenant %d.", c.tenant)

		return nil
	})
}

// Schedule runs TouchEveryTenant on one runner, the pattern of a per-tenant scheduled task (§4.7).
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("fixture:touch-every-tenant", TouchEveryTenant).Hourly().OnOneRunner()
}

// TouchEveryTenant dispatches one TouchProbes job per eligible tenant from the central context;
// each job enters its own tenant.
func TouchEveryTenant(ctx context.Context) error {
	return tenancy.Each(ctx, func(ctx context.Context, id tenancy.ID) error {
		_, err := tenancy.Dispatch(ctx, TouchProbes{TenantID: id, Slug: "scheduled"})

		return err
	})
}
