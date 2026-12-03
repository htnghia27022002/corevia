package tenancy

import (
	"context"
	"strconv"

	"go.laravel.com/queue"
	"go.laravel.com/workflow"
)

// The Core dispatcher (D-17, ADR-0009 §2.2): the only way to dispatch tenant work. In F-001a it
// checks the work's tenant and adds nothing else; COR-29 adds limits and lanes here.

// Dispatch queues a tenant job on its default queue. A job without a tenant, or for another
// tenant than ctx's unit, is refused and nothing is queued (AC-6.2, AC-1.6). A central context,
// such as a scheduler fan-out, may dispatch for any tenant.
func Dispatch(ctx context.Context, job Scoped) (queue.JobID, error) {
	if err := admit(ctx, job.Tenant()); err != nil {
		return "", err
	}

	return queue.Dispatch(ctx, job)
}

// Bulk queues tenant jobs after checking every one of them, so a refusal queues none.
func Bulk(ctx context.Context, jobs ...Scoped) ([]queue.JobID, error) {
	all := make([]any, len(jobs))
	for i, job := range jobs {
		if err := admit(ctx, job.Tenant()); err != nil {
			return nil, err
		}
		all[i] = job
	}

	return queue.Bulk(ctx, all...)
}

// StartWorkflow starts a tenant workflow run, labelled with its tenant.
func StartWorkflow(ctx context.Context, wf Scoped) (workflow.RunID, error) {
	if err := admit(ctx, wf.Tenant()); err != nil {
		return "", err
	}

	return workflow.Attribute("tenant", wf.Tenant().String()).Start(ctx, wf)
}

// StartWorkflowOnce starts a tenant workflow run unless an unfinished run holds key. The key is
// prefixed with tenants.<id>., because the same key in two tenants names two things (ADR-0008 §4).
func StartWorkflowOnce(ctx context.Context, key string, wf Scoped) (workflow.Started, error) {
	if err := admit(ctx, wf.Tenant()); err != nil {
		return workflow.Started{}, err
	}

	return workflow.Attribute("tenant", wf.Tenant().String()).StartOnce(ctx, KeyPrefix(wf.Tenant())+key, wf)
}

// KeyPrefix is tenants.<id>., the prefix of every StartOnce key and claimed token of tenant id.
func KeyPrefix(id ID) string {
	return "tenants." + id.String() + "."
}

func (id ID) String() string {
	return strconv.FormatInt(int64(id), 10)
}

func admit(ctx context.Context, id ID) error {
	if id == None {
		return ErrNoTenant
	}
	if current, ok := FromContext(ctx); ok && current != id {
		return ErrTenantSwitch
	}

	return nil
}
