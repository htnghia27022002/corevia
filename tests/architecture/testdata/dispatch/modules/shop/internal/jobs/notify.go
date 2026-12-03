package jobs

import (
	"context"

	q "go.laravel.com/queue"
	wf "go.laravel.com/workflow"

	tn "app/tenancy"
)

type Notify struct {
	TenantID tn.ID
}

type Flow struct {
	TenantID tn.ID
}

func (f Flow) Handle(run *wf.Run) error { return nil }

func Send(ctx context.Context) {
	q.Dispatch(ctx, Notify{})
	q.From(ctx).Batch(Notify{})
	wf.Attribute("tenant", "1").Start(ctx, Flow{})
}
