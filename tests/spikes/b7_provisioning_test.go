//go:build roles

package spikes_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

// rolesHarness creates cluster roles named after the central test database, dropped at cleanup.
// It needs a superuser DATABASE_URL, as the CI roles job's setup SQL does (scripts/ci/roles.sql, T-31).
type rolesHarness struct {
	t      *testing.T
	ctx    context.Context
	prefix string
	admin  context.Context
	roles  []string
	dbs    []string
}

func newRolesHarness(t *testing.T, ctx context.Context) *rolesHarness {
	h := &rolesHarness{t: t, ctx: ctx, prefix: currentDatabase(t, ctx), admin: adminPool(t, ctx).Context(context.Background())}
	t.Cleanup(h.cleanup)
	return h
}

func (h *rolesHarness) name(suffix string) string { return h.prefix + "_" + suffix }

func (h *rolesHarness) exec(as context.Context, sql string) error {
	_, err := db.Exec(as, sql)
	return err
}

func (h *rolesHarness) mustExec(as context.Context, sql string) {
	h.t.Helper()
	if err := h.exec(as, sql); err != nil {
		h.t.Fatalf("%s: %v", sql, err)
	}
}

func (h *rolesHarness) role(suffix, attributes string) (name, password string) {
	h.t.Helper()
	name, password = h.name(suffix), randomPassword()
	h.exec(h.admin, fmt.Sprintf(`drop role if exists %q`, name))
	h.mustExec(h.admin, fmt.Sprintf(`create role %q login %s password '%s'`, name, attributes, password))
	h.roles = append(h.roles, name)
	return name, password
}

func (h *rolesHarness) connect(user, password, database string) context.Context {
	h.t.Helper()
	u, _ := url.Parse(databaseURL(h.t, h.ctx, database))
	u.User = url.UserPassword(user, password)
	pool, err := db.Open(db.Config{URL: u.String(), MaxConnections: 1}, postgres.Driver)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { pool.Close() })
	return pool.Context(context.Background())
}

func (h *rolesHarness) cleanup() {
	for _, name := range h.dbs {
		h.exec(h.admin, fmt.Sprintf(`drop database if exists %q with (force)`, name))
	}
	for i := len(h.roles) - 1; i >= 0; i-- {
		h.exec(h.admin, fmt.Sprintf(`drop owned by %q cascade`, h.roles[i]))
		h.exec(h.admin, fmt.Sprintf(`drop role if exists %q`, h.roles[i]))
	}
}

func randomPassword() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// B7 partial (T-10): a CREATEDB CREATEROLE provisioner that is not a superuser provisions a tenant.
func TestB7ANonSuperuserProvisionerCreatesAndDropsATenant(t *testing.T) {
	client := newClient(t)
	h := newRolesHarness(t, client.Context())

	migrator, migratorPassword := h.role("tenant_migrator", "")
	provisioner, provisionerPassword := h.role("tenant_provisioner", "createdb createrole")
	asProvisioner := h.connect(provisioner, provisionerPassword, "postgres")

	app, appPassword := h.name("t_1_app"), randomPassword()
	other, otherPassword := h.name("t_2_app"), randomPassword()
	tenantDB, otherDB := h.name("t_1"), h.name("t_2")
	h.roles = append(h.roles, app, other)
	h.dbs = append(h.dbs, tenantDB, otherDB)

	// Without membership in the migrator, the provisioner cannot make it a database owner.
	err := h.exec(asProvisioner, fmt.Sprintf(`create database %q owner %q`, tenantDB, migrator))
	t.Logf("create database owner migrator, without membership: %v", err)
	if err == nil {
		t.Fatal("a provisioner without membership created a database owned by the migrator")
	}
	h.mustExec(h.admin, fmt.Sprintf(`grant %q to %q with set true, inherit false`, migrator, provisioner))

	for _, step := range []string{
		fmt.Sprintf(`create role %q login password '%s'`, app, appPassword),
		fmt.Sprintf(`create role %q login password '%s'`, other, otherPassword),
		fmt.Sprintf(`create database %q owner %q`, tenantDB, migrator),
		fmt.Sprintf(`create database %q owner %q`, otherDB, migrator),
	} {
		h.mustExec(asProvisioner, step)
	}

	// A REVOKE by a role that does not own the database is only a warning: nothing changes.
	h.mustExec(asProvisioner, fmt.Sprintf(`revoke connect, temporary on database %q from public`, tenantDB))
	if acl := databaseACL(t, h.admin, tenantDB); acl != "" && !strings.Contains(acl, "{=Tc/") {
		t.Errorf("the provisioner's REVOKE removed PUBLIC's CONNECT: %q", acl)
	}

	// With SET but not INHERIT, the provisioner cannot set the migrator's default privileges either.
	err = h.exec(h.connect(provisioner, provisionerPassword, tenantDB), fmt.Sprintf(`alter default privileges for role %q in schema public grant select on tables to %q`, migrator, app))
	t.Logf("alter default privileges as the provisioner: %v", err)
	if err == nil {
		t.Error("the provisioner changed the migrator's default privileges without inheriting them")
	}

	// The owner (the migrator) restricts CONNECT.
	asMigratorCentral := h.connect(migrator, migratorPassword, "postgres")
	for _, step := range []string{
		fmt.Sprintf(`revoke connect, temporary on database %q from public`, tenantDB),
		fmt.Sprintf(`revoke connect, temporary on database %q from public`, otherDB),
		fmt.Sprintf(`grant connect on database %q to %q`, tenantDB, app),
		fmt.Sprintf(`grant connect on database %q to %q`, otherDB, other),
	} {
		h.mustExec(asMigratorCentral, step)
	}
	t.Logf("tenant database ACL: %s", databaseACL(t, h.admin, tenantDB))
	// The migrator, which owns the database, sets the default privileges itself.
	asMigrator := h.connect(migrator, migratorPassword, tenantDB)
	h.mustExec(asMigrator, fmt.Sprintf(`alter default privileges in schema public grant select, insert, update, delete on tables to %q`, app))
	h.mustExec(asMigrator, fmt.Sprintf(`alter default privileges in schema public grant usage, select on sequences to %q`, app))
	h.mustExec(asMigrator, `create table spike_probes (id bigserial primary key, slug text not null unique)`)

	asApp := h.connect(app, appPassword, tenantDB)
	h.mustExec(asApp, `insert into spike_probes (slug) values ('works')`)
	if n := count(t, asApp, "spike_probes"); n != 1 {
		t.Errorf("tenant role reads %d rows, want 1", n)
	}
	if err := h.exec(asApp, `create table intruder (id int)`); err == nil {
		t.Error("the tenant app role created a table")
	}

	_, err = db.SelectOne[int](h.connect(app, appPassword, otherDB), "select 1")
	t.Logf("tenant role on another tenant's database: failure=%v err=%v", failureName(db.FailureOf(err)), err)
	if err == nil {
		t.Fatal("a tenant role connected to another tenant's database")
	}
	if db.FailureOf(err) != db.ConnectionFailure {
		t.Errorf("connect refusal classified as %s, want ConnectionFailure", failureName(db.FailureOf(err)))
	}

	_, err = db.SelectOne[int](h.connect(app, "wrong", tenantDB), "select 1")
	t.Logf("wrong password: failure=%v", failureName(db.FailureOf(err)))
	_, err = db.SelectOne[int](h.connect(app, appPassword, h.name("t_missing")), "select 1")
	t.Logf("missing database: failure=%v", failureName(db.FailureOf(err)))
	if db.FailureOf(err) != db.MissingDatabase {
		t.Errorf("missing database classified as %s, want MissingDatabase", failureName(db.FailureOf(err)))
	}

	err = h.exec(asProvisioner, fmt.Sprintf(`drop database %q with (force)`, tenantDB))
	t.Logf("drop database as the provisioner: %v", err)
	if err == nil {
		t.Error("the provisioner dropped a database it does not own")
	}
	// FORCE terminates the tenant role's sessions, which needs pg_signal_backend (a superuser grant).
	err = h.exec(asMigratorCentral, fmt.Sprintf(`drop database %q with (force)`, tenantDB))
	t.Logf("drop database with force as the owner, without pg_signal_backend: %v", err)
	if err == nil {
		t.Error("the owner terminated other roles' sessions without pg_signal_backend")
	}
	h.mustExec(h.admin, fmt.Sprintf(`grant pg_signal_backend to %q`, migrator))
	h.mustExec(asMigratorCentral, fmt.Sprintf(`drop database %q with (force)`, tenantDB))

	setRole := h.connect(provisioner, provisionerPassword, "postgres")
	h.mustExec(setRole, fmt.Sprintf(`set role %q`, migrator))
	h.mustExec(setRole, fmt.Sprintf(`drop database %q with (force)`, otherDB))
	h.mustExec(setRole, `reset role`)

	h.mustExec(asProvisioner, fmt.Sprintf(`drop role %q`, app))
	h.mustExec(asProvisioner, fmt.Sprintf(`drop role %q`, other))
}

func databaseACL(t *testing.T, admin context.Context, name string) string {
	t.Helper()
	acl, err := db.SelectOne[*string](admin, "select datacl::text from pg_database where datname = ?", name)
	if err != nil {
		t.Fatal(err)
	}
	if acl == nil {
		return ""
	}
	return *acl
}

func failureName(f db.Failure) string {
	return map[db.Failure]string{
		db.OtherFailure: "OtherFailure", db.ConnectionFailure: "ConnectionFailure",
		db.MissingDatabase: "MissingDatabase", db.LostConnection: "LostConnection",
	}[f]
}
