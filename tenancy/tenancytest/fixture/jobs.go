package fixture

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/tenancy"
)

// TouchProbes is the fixture's tenant job: it counts its tenant's probes and records the count in
// a new probe named Slug.
type TouchProbes struct {
	TenantID tenancy.ID `json:"tenant_id"`
	Slug     string     `json:"slug"`
}

func (j TouchProbes) Tenant() tenancy.ID { return j.TenantID }

func (j TouchProbes) Middleware() []queue.Middleware {
	return []queue.Middleware{tenancy.Job(j.TenantID)}
}

func (TouchProbes) JobOptions() queue.Options {
	return queue.Options{RetryFor: time.Hour, MaxErrors: 3}
}

func (j TouchProbes) Handle(ctx context.Context) error {
	return touch(ctx, j.Slug)
}

// ProbeCreated is raised in a tenant's context; AuditProbe handles it on the queue.
type ProbeCreated struct {
	TenantID tenancy.ID `json:"tenant_id"`
	ProbeID  int64      `json:"probe_id"`
}

// AuditProbe is the job of the fixture's queued listener: it marks the probe as audited.
type AuditProbe struct {
	TenantID tenancy.ID `json:"tenant_id"`
	ProbeID  int64      `json:"probe_id"`
}

func QueueAudit(e ProbeCreated) AuditProbe {
	return AuditProbe(e)
}

func (j AuditProbe) Tenant() tenancy.ID { return j.TenantID }

func (j AuditProbe) Middleware() []queue.Middleware {
	return []queue.Middleware{tenancy.Job(j.TenantID)}
}

func (AuditProbe) JobOptions() queue.Options {
	return queue.Options{RetryFor: time.Hour, MaxErrors: 3}
}

func (j AuditProbe) Handle(ctx context.Context) error {
	probe, err := model.Find[Probe](ctx, j.ProbeID)
	if err != nil {
		return fmt.Errorf("auditing probe %d: %w", j.ProbeID, err)
	}
	probe.Name += " (audited)"

	return model.Save(ctx, &probe)
}

// touch records how many probes ctx's tenant has in a new probe named slug.
func touch(ctx context.Context, slug string) error {
	n, err := db.Table(Table).Count(ctx)
	if err != nil {
		return err
	}

	return model.Create(ctx, &Probe{Slug: slug, Name: fmt.Sprintf("saw %d", n)})
}
