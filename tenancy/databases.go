package tenancy

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

// ErrProduction refuses test and demo tenant creation in production (AC-21.4, BR-12).
var ErrProduction = errors.New("test and demo tenants are never created in production")

// EnsureNotProduction fails in the production environment. Test tenants (tenancytest) and
// local demo tenants (tenants:demo) call it before they create anything.
func EnsureNotProduction(ctx context.Context) error {
	if config.From(ctx).App.Env == "production" {
		return ErrProduction
	}

	return nil
}

// DatabaseSpec names a tenant database, its runtime role and the role that owns it.
type DatabaseSpec struct {
	Database string
	Role     string
	Password string
	// Owner is the tenant migrator, which owns the database and every object in it.
	Owner string
}

// CreateDatabase creates the tenant's role and database as the provisioner at provisionerURL,
// restricts CONNECT to the role, and grants it DML on the owner's future tables. Each step is
// skipped when it is already done, so a rerun creates nothing new. Steps only an owner may take
// run as the owner (SET ROLE), because a non-owner's REVOKE is silently a no-op (DV-5); the result
// is checked in pg_database. Only non-production code (tenants:demo, the roles suite) calls it;
// production provisioning is COR-05.
func CreateDatabase(ctx context.Context, provisionerURL string, spec DatabaseSpec) error {
	provisioner, err := openAs(provisionerURL, "")
	if err != nil {
		return err
	}
	defer provisioner.Close()
	admin := provisioner.Context(ctx)

	if err := ensure(admin, "select exists (select 1 from pg_roles where rolname = ?)", spec.Role,
		fmt.Sprintf(`create role %s login password %s`, ident(spec.Role), literal(spec.Password))); err != nil {
		return fmt.Errorf("creating role %s: %w", spec.Role, err)
	}
	if err := ensure(admin, "select exists (select 1 from pg_database where datname = ?)", spec.Database,
		fmt.Sprintf(`create database %s owner %s`, ident(spec.Database), ident(spec.Owner))); err != nil {
		return fmt.Errorf("creating database %s: %w", spec.Database, err)
	}

	restricted, err := isRestricted(admin, spec)
	if err != nil || restricted {
		return err
	}

	if err := grantDefaultPrivileges(ctx, provisionerURL, spec); err != nil {
		return err
	}
	err = asOwner(admin, spec.Owner,
		fmt.Sprintf(`revoke connect, temporary on database %s from public`, ident(spec.Database)),
		fmt.Sprintf(`grant connect on database %s to %s`, ident(spec.Database), ident(spec.Role)),
	)
	if err != nil {
		return fmt.Errorf("restricting CONNECT on %s: %w", spec.Database, err)
	}

	if restricted, err = isRestricted(admin, spec); err != nil {
		return err
	}
	if !restricted {
		return fmt.Errorf("CONNECT on %s is still open to PUBLIC or closed to %s", spec.Database, spec.Role)
	}

	return nil
}

// grantDefaultPrivileges lets the tenant role read and write the tables and sequences the owner
// creates later. Default privileges are per database, so this runs inside the tenant database.
func grantDefaultPrivileges(ctx context.Context, provisionerURL string, spec DatabaseSpec) error {
	tenant, err := openAs(provisionerURL, spec.Database)
	if err != nil {
		return err
	}
	defer tenant.Close()

	err = asOwner(tenant.Context(ctx), spec.Owner,
		fmt.Sprintf(`alter default privileges in schema public grant select, insert, update, delete on tables to %s`, ident(spec.Role)),
		fmt.Sprintf(`alter default privileges in schema public grant usage, select on sequences to %s`, ident(spec.Role)),
	)
	if err != nil {
		return fmt.Errorf("granting default privileges in %s: %w", spec.Database, err)
	}

	return nil
}

// isRestricted reports whether PUBLIC can no longer connect to the database and the role can.
func isRestricted(ctx context.Context, spec DatabaseSpec) (bool, error) {
	restricted, err := db.SelectOne[bool](ctx, `
		select d.datacl is not null
			and not exists (select 1 from aclexplode(d.datacl) a where a.grantee = 0 and a.privilege_type = 'CONNECT')
			and has_database_privilege(?, d.datname, 'CONNECT')
		from pg_database d where d.datname = ?`, spec.Role, spec.Database)
	if err != nil {
		return false, fmt.Errorf("reading the ACL of %s: %w", spec.Database, err)
	}

	return restricted, nil
}

func ensure(ctx context.Context, exists, name, create string) error {
	found, err := db.SelectOne[bool](ctx, exists, name)
	if err != nil || found {
		return err
	}
	_, err = db.Exec(ctx, create)

	return err
}

// asOwner runs statements in one transaction as owner, which the provisioner may SET ROLE to.
func asOwner(ctx context.Context, owner string, statements ...string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, statement := range append([]string{"set local role " + ident(owner)}, statements...) {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}

		return nil
	})
}

// openAs opens a one-connection pool at rawURL, on database when it is not empty.
func openAs(rawURL, database string) (*db.DB, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("the provisioner URL is not a valid URL")
	}
	if database != "" {
		u.Path = "/" + database
	}

	pool, err := db.Open(db.Config{URL: u.String(), MaxConnections: 1}, postgres.Driver)
	if err != nil {
		// db.Open's error may quote the URL, so only the fact is kept...
		return nil, errors.New("opening the provisioner's connection failed")
	}

	return pool, nil
}

func ident(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func literal(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
}
