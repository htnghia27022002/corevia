package tenancy

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// PlatformLabels are the platform hosts under the platform domain. They are code, not data, so
// they win over any registry row (F-002 BR-3, D-5).
var PlatformLabels = []string{"admin", "app", "api", "www"}

// Availability is the shared availability check's answer for a proposed subdomain (BR-9).
type Availability string

const (
	Available Availability = "available"
	Invalid   Availability = "invalid"
	Reserved  Availability = "reserved"
	Taken     Availability = "taken"
)

// NameCheck is the answer of CheckName, with a human-readable reason.
type NameCheck struct {
	// Name is the normalised name that was checked: trimmed and lowercased.
	Name         string
	Availability Availability
	Reason       string
}

// Err returns nil when the name is available, and otherwise a *NameError whose text is Reason.
func (c NameCheck) Err() error {
	if c.Availability == Available {
		return nil
	}

	return &NameError{Check: c}
}

// NameError refuses a tenant name that is not available.
type NameError struct {
	Check NameCheck
}

func (e *NameError) Error() string { return e.Check.Reason }

// subdomainPattern keeps names usable as one DNS label (BR-8).
var subdomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CheckName answers whether name may become a new tenant's subdomain: invalid, reserved, taken or
// available. It writes nothing (BR-9, AC-6.6). Every way of creating a tenant uses it.
func CheckName(ctx context.Context, name string) (NameCheck, error) {
	check := NameCheck{Name: strings.ToLower(strings.TrimSpace(name))}
	if !subdomainPattern.MatchString(check.Name) || strings.HasPrefix(check.Name, "xn--") {
		return check.answer(Invalid, "%q is not a valid subdomain: use 1 to 63 lowercase letters, digits and hyphens, not starting or ending with a hyphen, and not starting with xn--"), nil
	}
	if slices.Contains(PlatformLabels, check.Name) {
		return check.answer(Reserved, "%q is reserved for the platform"), nil
	}

	held, err := db.SelectOne[heldName](Central(ctx), heldNameQuery, check.Name, check.Name)
	if err != nil {
		return NameCheck{}, fmt.Errorf("checking the name %q: %w", check.Name, err)
	}
	switch {
	case held.Reserved:
		return check.answer(Reserved, "%q is reserved for the platform"), nil
	case held.Taken:
		return check.answer(Taken, "%q is already taken"), nil
	}

	return check.answer(Available, "%q is available"), nil
}

// CreateTenant stores tenant's registry row under its checked, normalised slug, or refuses with
// the check's *NameError. Two creations that race past the check are settled by the unique slug
// index, and the loser gets the same "taken" answer (AC-6.10). It creates no database.
func CreateTenant(ctx context.Context, tenant models.Tenant) (models.Tenant, error) {
	check, err := CheckName(ctx, tenant.Slug)
	if err != nil {
		return models.Tenant{}, err
	}
	if err := check.Err(); err != nil {
		return models.Tenant{}, err
	}

	tenant.Slug = check.Name
	// A savepoint inside a caller's transaction, so a lost race leaves that transaction usable...
	err = db.Transaction(Central(ctx), func(ctx context.Context) error { return model.Create(ctx, &tenant) })
	if db.IsUniqueViolation(err) {
		return models.Tenant{}, check.answer(Taken, "%q is already taken").Err()
	}
	if err != nil {
		return models.Tenant{}, fmt.Errorf("creating the tenant %q: %w", check.Name, err)
	}

	return tenant, nil
}

func (c NameCheck) answer(availability Availability, reason string) NameCheck {
	c.Availability, c.Reason = availability, fmt.Sprintf(reason, c.Name)

	return c
}

const heldNameQuery = `
select exists (select 1 from core_reserved_slugs where slug = ?) as reserved,
       exists (select 1 from core_tenants where slug = ?) as taken`

type heldName struct {
	Reserved bool
	Taken    bool
}
