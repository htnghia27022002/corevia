package jobs

import (
	"context"

	"go.laravel.com/queue"

	"app/models"
	tn "app/tenancy"
)

type Scoped struct {
	TenantID tn.ID `json:"tenant_id"`
}

func (j Scoped) Tenant() tn.ID                    { return j.TenantID }
func (j Scoped) Middleware() []queue.Middleware   { return []queue.Middleware{tn.Job(j.TenantID)} }
func (j Scoped) Handle(ctx context.Context) error { return nil }

type WithoutMiddleware struct {
	TenantID tn.ID
}

func (j WithoutMiddleware) Tenant() tn.ID                    { return j.TenantID }
func (j WithoutMiddleware) Handle(ctx context.Context) error { return nil }

type MiddlewareNotFirst struct {
	TenantID tn.ID
}

func (j MiddlewareNotFirst) Tenant() tn.ID { return j.TenantID }
func (j MiddlewareNotFirst) Middleware() []queue.Middleware {
	return []queue.Middleware{nil, tn.Job(j.TenantID)}
}
func (j MiddlewareNotFirst) Handle(ctx context.Context) error { return nil }

type WithModel struct {
	TenantID tn.ID
	User     models.User `queue:"model"`
}

func (j WithModel) Tenant() tn.ID                    { return j.TenantID }
func (j WithModel) Middleware() []queue.Middleware   { return []queue.Middleware{tn.Job(j.TenantID)} }
func (j WithModel) Handle(ctx context.Context) error { return nil }

type Platform struct{}

func (Platform) Handle(ctx context.Context) error { return nil }

type PruneSessions struct{}

func (PruneSessions) Handle(ctx context.Context) error { return nil }
