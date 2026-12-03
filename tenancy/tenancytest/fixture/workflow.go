package fixture

import (
	"context"

	"go.laravel.com/workflow"

	"app/tenancy"
)

// ProbeFlow is the fixture's tenant workflow: a step, a wait, and a step after the wait. Every
// step re-enters its tenant (§4.5).
type ProbeFlow struct {
	TenantID tenancy.ID `json:"tenant_id"`
}

// ProbeFlowToken is the token a tenant's ProbeFlow waits for, prefixed with its tenant.
func ProbeFlowToken(id tenancy.ID) workflow.Token[string] {
	return workflow.Token[string](tenancy.KeyPrefix(id) + "fixture.probe-flow")
}

func (w ProbeFlow) Tenant() tenancy.ID { return w.TenantID }

func (w ProbeFlow) Handle(run *workflow.Run) error {
	if err := run.Do("before the wait", w.touch("flow-before")); err != nil {
		return err
	}
	if _, err := run.WaitFor(ProbeFlowToken(w.TenantID)); err != nil {
		return err
	}

	return run.Do("after the wait", w.touch("flow-after"))
}

func (w ProbeFlow) touch(slug string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return tenancy.Run(ctx, w.TenantID, func(ctx context.Context) error { return touch(ctx, slug) })
	}
}
