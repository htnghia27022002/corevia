package fixture

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/tenancy"
)

// The fixture's handlers live in this package rather than in handler packages of their own,
// because those would import Probe while Option imports them.

type NewProbe struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

func (f *NewProbe) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Slug, rule.Required, rule.Max(63), model.Unique[Probe]()),
		rule.Field(&f.Name, rule.Required),
		rule.Field(&f.ParentID, model.Exists[Probe]()),
	)
}

type ProbeChanges struct {
	Name string `json:"name"`
}

func (f *ProbeChanges) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required))
}

func indexProbes(r *web.Request) *web.Response {
	probes, err := model.Query[Probe]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": probes, "total": len(probes)})
}

func storeProbe(r *web.Request) *web.Response {
	probe, res := createProbe(r)
	if res != nil {
		return res
	}

	return web.Created(probe)
}

func showProbe(r *web.Request) *web.Response {
	probe, err := model.FromRoute[Probe](r, "probe")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(probe)
}

func updateProbe(r *web.Request) *web.Response {
	probe, err := model.FromRoute[Probe](r, "probe")
	if err != nil {
		return web.Fail(err)
	}
	changes, err := r.Validate[ProbeChanges]()
	if err != nil {
		return web.Fail(err)
	}

	probe.Name = changes.Name
	if err := model.Save(r, &probe); err != nil {
		return web.Fail(err)
	}

	return web.JSON(probe)
}

func destroyProbe(r *web.Request) *web.Response {
	probe, err := model.FromRoute[Probe](r, "probe")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &probe); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// storeFailingProbe writes a probe and then fails, so the request transaction must roll it back (AC-3.7).
func storeFailingProbe(r *web.Request) *web.Response {
	if _, res := createProbe(r); res != nil {
		return res
	}

	return web.Fail(errors.New("fixture: failing after the write"))
}

// showLeakyProbe loads the probe from the oldest test tenant's database instead of the current
// tenant's, so AssertIsolated has a leak to name (AC-19.2).
func showLeakyProbe(r *web.Request) *web.Response {
	id, err := r.PathInt("probe")
	if err != nil {
		return web.Fail(err)
	}
	central := tenancy.Central(r)
	fixed, err := model.Query[models.TenantDatabase]().OrderBy("tenant_id").First(central)
	if err != nil {
		return web.Fail(err)
	}
	ctx := context.Context(r)
	if current, _ := tenancy.FromContext(r); int64(current) != fixed.TenantID {
		lease, err := services.From(r).TenantPools.Acquire(central, fixed.TenantID)
		if err != nil {
			return web.Fail(err)
		}
		defer lease.Release()
		ctx = lease.DB.Context(r)
	}

	probe, err := model.Find[Probe](ctx, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(probe)
}

func createProbe(r *web.Request) (Probe, *web.Response) {
	form, err := r.Validate[NewProbe]()
	if err != nil {
		return Probe{}, web.Fail(err)
	}

	probe := Probe{Slug: form.Slug, Name: form.Name, ParentID: form.ParentID}
	// A savepoint, so a unique violation leaves the request transaction usable on a real pool...
	err = db.Transaction(r, func(ctx context.Context) error { return model.Create(ctx, &probe) })
	if db.IsUniqueViolation(err) {
		return Probe{}, web.Invalid("slug", "The slug has already been taken.")
	}
	if err != nil {
		return Probe{}, web.Fail(err)
	}

	return probe, nil
}
