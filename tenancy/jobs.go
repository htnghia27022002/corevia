package tenancy

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/queue"
)

// Scoped is implemented by every tenant job and tenant workflow: `return j.TenantID`.
type Scoped interface {
	Tenant() ID
}

// Job is the first middleware of every tenant job and queued listener: it runs the job in its
// tenant's unit. A job without a tenant fails permanently before Handle runs (AC-6.3). A tenant
// database that cannot serve the job fails the attempt with ErrUnavailable, so the job retries per
// its JobOptions while other tenants' jobs run (AC-23.6).
func Job(id ID) queue.Middleware {
	return func(ctx context.Context, next func(ctx context.Context) error) error {
		if id == None {
			return queue.Fail(ErrNoTenant)
		}

		err := Run(ctx, id, next)
		if !isUnavailable(err) {
			return err
		}
		if !errors.Is(err, ErrNoTenantDatabase) && !errors.Is(err, ErrSchemaBehind) {
			// A driver error names the database and the role, which a job's failure must not keep...
			err = ErrUnavailable
		}

		return fmt.Errorf("tenant %d: tenant database unavailable: %w", id, err)
	}
}
