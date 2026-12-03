package tenancy

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/model"

	"app/models"
)

// EachOption changes which tenants Each visits.
type EachOption func(*eachOptions)

type eachOptions struct {
	includeSuspended bool
}

// IncludeSuspended makes Each visit suspended tenants too (BR-11).
var IncludeSuspended EachOption = func(o *eachOptions) { o.includeSuspended = true }

// Each calls fn once for each tenant eligible for per-tenant scheduled work (trial, active,
// past due, and suspended with IncludeSuspended), from ctx's central context. It continues after
// a failure and returns the failures joined, each tagged with its tenant's ID only (AC-7.1 to
// AC-7.3). fn enters the tenant itself, usually by dispatching one tenant job.
func Each(ctx context.Context, fn func(ctx context.Context, id ID) error, options ...EachOption) error {
	if _, ok := FromContext(ctx); ok {
		return ErrTenantSwitch
	}

	var o eachOptions
	for _, option := range options {
		option(&o)
	}
	var eligible []models.TenantStatus
	for _, status := range models.TenantStatuses {
		if (models.Tenant{Status: status}).IsScheduleEligible(o.includeSuspended) {
			eligible = append(eligible, status)
		}
	}

	tenants, err := model.Query[models.Tenant]().WhereIn("status", eligible).OrderBy("id").Get(ctx)
	if err != nil {
		return fmt.Errorf("listing the tenants: %w", err)
	}

	var failures []error
	for _, tenant := range tenants {
		if err := fn(ctx, ID(tenant.ID)); err != nil {
			failures = append(failures, fmt.Errorf("tenant %d: %w", tenant.ID, err))
		}
	}

	return errors.Join(failures...)
}
