//go:build roles

// Package roles_test is the role-refusal suite (F-001 C-1): real per-tenant roles, a central
// database the application reaches as a non-superuser, and tenant databases created by a
// non-superuser provisioner. scripts/ci/roles.sh prepares the roles and runs it; it never runs
// in the default go test ./....
package roles_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/bootstrap"
	"app/models"
	"app/services"
	"app/tenancy"
	"app/tenancy/pools"
	"app/tenancy/tenancytest"
	"app/tests"
)

// AC-4.4
func TestTenantRoleWorksOnItsOwnDatabase(t *testing.T) {
	client := newClient(t)
	a := provision(t, client)

	user := tenancytest.EndUser(t, client, a.tenant)

	err := tenancy.Run(client.Context(), tenancy.ID(a.tenant.ID), func(ctx context.Context) error {
		if role, err := db.SelectOne[string](ctx, "select current_user"); err != nil || role != a.spec.Role {
			return fmt.Errorf("the unit runs as %q (%v), want the tenant role %s", role, err, a.spec.Role)
		}
		if n, err := db.Table("users").WhereEq("id", user.ID).Count(ctx); err != nil || n != 1 {
			return fmt.Errorf("reading its own user: %d, %v", n, err)
		}
		if _, err := db.Exec(ctx, "create table intruder (id int)"); err == nil {
			return fmt.Errorf("the tenant role created a table, want DDL refused (only the migrator owns the schema)")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// AC-4.4
func TestTenantRoleCannotUseAnotherTenantsDatabase(t *testing.T) {
	client := newClient(t)
	a, b := provision(t, client), provision(t, client)
	tenancytest.EndUser(t, client, b.tenant)
	before := userCount(t, client, b)

	_, err := db.SelectOne[int](connectAs(t, client, a.spec.Role, a.spec.Password, b.spec.Database), "select count(*) from users")

	if err == nil {
		t.Fatalf("tenant A's role read tenant B's database %s", b.spec.Database)
	}
	if db.FailureOf(err) != db.ConnectionFailure || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("refusal = %v (failure %v), want a connect-time permission denial", err, db.FailureOf(err))
	}
	if after := userCount(t, client, b); after != before {
		t.Errorf("tenant B's users changed: %d -> %d", before, after)
	}
}

// AC-4.8, AC-23.8 (roles variant)
func TestTenantRoleCannotConnectToCentral(t *testing.T) {
	client := newClient(t)
	a := provision(t, client)
	central := currentDatabase(t, client.Context())

	_, err := db.SelectOne[int](connectAs(t, client, a.spec.Role, a.spec.Password, central), "select count(*) from core_tenants")

	if err == nil || db.FailureOf(err) != db.ConnectionFailure {
		t.Errorf("tenant role on the central database %s: %v, want a connect refusal", central, err)
	}
}

// AC-4.6 (roles variant)
func TestTheSelfCheckProvesRoleRefusal(t *testing.T) {
	client := newClient(t)
	a, b := provision(t, client), provision(t, client)

	if problems := roleRefusalProblems(t, client, a, b); len(problems) > 0 {
		t.Fatalf("the self-check failed on correctly provisioned tenants: %v", problems)
	}

	// Break the isolation the way a provisioning bug would: B's database accepts A's role...
	asOwner(t, client, fmt.Sprintf(`grant connect on database %q to %q`, b.spec.Database, a.spec.Role))
	t.Cleanup(func() {
		asOwner(t, client, fmt.Sprintf(`revoke connect on database %q from %q`, b.spec.Database, a.spec.Role))
	})

	problems := roleRefusalProblems(t, client, a, b)
	if len(problems) != 1 || !strings.Contains(problems[0], a.tenant.Slug) || !strings.Contains(problems[0], b.tenant.Slug) {
		t.Errorf("self-check problems = %v, want one naming both tenants", problems)
	}
}

// AC-4.1, AC-4.2, AC-4.3, AC-23.1 through the real Registry with derived:v1 credentials.
func TestIsolationHoldsWithRealRoles(t *testing.T) {
	client := newClient(t)
	a, b := provision(t, client), provision(t, client)
	userA := tenancytest.EndUser(t, client, a.tenant, func(u *models.User) { u.Email = "same@example.com" })
	snapshotA := usersSnapshot(t, client, a)

	err := tenancy.Run(client.Context(), tenancy.ID(b.tenant.ID), func(ctx context.Context) error {
		if database, err := db.SelectOne[string](ctx, "select current_database()"); err != nil || database != b.spec.Database {
			return fmt.Errorf("tenant B's unit runs on %q (%v), want %s", database, err, b.spec.Database)
		}
		if _, err := model.Find[models.User](ctx, userA.ID); err == nil {
			return fmt.Errorf("tenant B found tenant A's user %d through the model", userA.ID)
		}
		if n, err := db.Table("users").WhereEq("email", "same@example.com").Count(ctx); err != nil || n != 0 {
			return fmt.Errorf("tenant B's builder sees %d of A's rows (%v)", n, err)
		}
		if n, err := db.SelectOne[int](ctx, "select count(*) from users"); err != nil || n != 0 {
			return fmt.Errorf("tenant B's raw select sees %d rows (%v)", n, err)
		}
		if _, err := db.Exec(ctx, "insert into users (name, email, password, kind, created_at, updated_at) values ('B', 'same@example.com', 'x', 'end_user', now(), now())"); err != nil {
			return fmt.Errorf("a raw write in B: %w", err)
		}
		if _, err := db.Exec(ctx, "update users set name = 'changed by B' where id = ?", userA.ID); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "delete from users where id = ?", userA.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if after := usersSnapshot(t, client, a); after != snapshotA {
		t.Errorf("tenant A's users changed through tenant B's unit:\nbefore %s\nafter  %s", snapshotA, after)
	}
	if n := userCount(t, client, b); n != 0 {
		t.Errorf("tenant B kept %d users after deleting its own row, want 0", n)
	}
}

type provisioned struct {
	tenant models.Tenant
	spec   tenancy.DatabaseSpec
}

func newClient(t *testing.T) *laraveltest.Client {
	return laraveltest.New(t, bootstrap.Options(), tests.Environment)
}

var serial atomic.Int64

// provision creates a tenant with a real database as the non-superuser provisioner, migrates it as
// the migrator with tenants:migrate, and removes everything at cleanup. Central rows are
// committed, because the suite has no RefreshDatabase.
func provision(t *testing.T, client *laraveltest.Client) provisioned {
	t.Helper()

	ctx := client.Context()
	admin := services.From(ctx).TenantAdmin
	provisionerURL, err := admin.ProvisionerURL()
	if err != nil || len(admin.Secrets[1]) == 0 || admin.MigratorUser == "" {
		t.Fatalf("the roles suite needs TENANT_PROVISIONER_URL, TENANT_MIGRATOR_USER and TENANT_DB_SECRET_V1 (run scripts/ci/roles.sh): %v", err)
	}

	slug := fmt.Sprintf("roles-%d-%d", time.Now().UnixNano(), serial.Add(1))
	tenant := models.Tenant{Slug: slug, Name: slug, Status: models.Active}
	if err := model.Create(ctx, &tenant); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s_t_%d", currentDatabase(t, ctx), tenant.ID)
	p := provisioned{tenant: tenant, spec: tenancy.DatabaseSpec{
		Database: name, Role: name + "_app", Owner: admin.MigratorUser,
		Password: pools.DerivedPassword(admin.Secrets[1], tenant.ID),
	}}
	t.Cleanup(func() { deprovision(t, client, p) })

	if err := tenancy.CreateDatabase(ctx, provisionerURL, p.spec); err != nil {
		t.Fatalf("provisioning %s as the non-superuser provisioner: %v", name, err)
	}
	u := centralURL(t, client)
	port := int64(5432)
	fmt.Sscan(u.Port(), &port)
	cluster := models.DBCluster{Name: "roles-" + slug, Host: u.Hostname(), Port: port, Options: u.RawQuery, AcceptingNew: true, MaxDatabases: 500}
	if err := model.Create(ctx, &cluster); err != nil {
		t.Fatal(err)
	}
	row := models.TenantDatabase{
		TenantID: tenant.ID, ClusterID: cluster.ID, Database: p.spec.Database, Role: p.spec.Role,
		SecretRef: "derived:v1", Status: models.DatabaseReady, SchemaStatus: models.SchemaBehind,
	}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}

	client.Command(fmt.Sprintf("tenants:migrate --tenant=%d", tenant.ID)).AssertSuccessful()

	return p
}

func deprovision(t *testing.T, client *laraveltest.Client, p provisioned) {
	// The client's context ends before cleanups run...
	ctx := context.WithoutCancel(client.Context())
	for _, table := range []string{"core_tenant_migration_runs", "core_tenant_databases"} {
		if _, err := db.Table(table).WhereEq("tenant_id", p.tenant.ID).Delete(ctx); err != nil {
			t.Errorf("deleting %s rows: %v", table, err)
		}
	}
	if _, err := db.Table("core_tenants").WhereEq("id", p.tenant.ID).Delete(ctx); err != nil {
		t.Errorf("deleting the tenant: %v", err)
	}
	if _, err := db.Table("core_db_clusters").WhereEq("name", "roles-"+p.tenant.Slug).Delete(ctx); err != nil {
		t.Errorf("deleting the cluster: %v", err)
	}

	provisioner := provisionerPool(t, client)
	defer provisioner.Close()
	bg := provisioner.Context(context.Background())
	// DROP DATABASE cannot run in a transaction, so the single connection switches role around it...
	for _, statement := range []string{
		`set role "tenant_migrator"`,
		fmt.Sprintf(`drop database if exists %q with (force)`, p.spec.Database),
		`reset role`,
		fmt.Sprintf(`drop role if exists %q`, p.spec.Role),
	} {
		if _, err := db.Exec(bg, statement); err != nil {
			t.Errorf("deprovisioning %s: %s: %v", p.spec.Database, statement, err)
		}
	}
}

// roleRefusalProblems is the self-check's roles part (AC-4.6): each tenant's role must be refused
// by every other tenant's database and by the central database.
func roleRefusalProblems(t *testing.T, client *laraveltest.Client, tenants ...provisioned) []string {
	t.Helper()

	central := currentDatabase(t, client.Context())
	var problems []string
	for _, from := range tenants {
		if _, err := db.SelectOne[int](connectAs(t, client, from.spec.Role, from.spec.Password, central), "select 1"); err == nil {
			problems = append(problems, fmt.Sprintf("tenant %q's role can connect to the central database", from.tenant.Slug))
		}
		for _, to := range tenants {
			if from.tenant.ID == to.tenant.ID {
				continue
			}
			if _, err := db.SelectOne[int](connectAs(t, client, from.spec.Role, from.spec.Password, to.spec.Database), "select 1"); err == nil {
				problems = append(problems, fmt.Sprintf("tenant %q's role can connect to tenant %q's database", from.tenant.Slug, to.tenant.Slug))
			}
		}
	}

	return problems
}

// asOwner runs statement as the migrator, through the provisioner's SET membership (DV-5).
func asOwner(t *testing.T, client *laraveltest.Client, statement string) {
	t.Helper()

	provisioner := provisionerPool(t, client)
	defer provisioner.Close()
	err := db.Transaction(provisioner.Context(context.Background()), func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `set local role "tenant_migrator"`); err != nil {
			return err
		}
		_, err := db.Exec(ctx, statement)
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func usersSnapshot(t *testing.T, client *laraveltest.Client, p provisioned) string {
	t.Helper()

	var snapshot string
	err := tenancy.Run(client.Context(), tenancy.ID(p.tenant.ID), func(ctx context.Context) error {
		s, err := db.SelectOne[*string](ctx, "select json_agg(u order by u.id)::text from users u")
		if s != nil {
			snapshot = *s
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return snapshot
}

func userCount(t *testing.T, client *laraveltest.Client, p provisioned) int {
	t.Helper()

	var n int
	err := tenancy.Run(client.Context(), tenancy.ID(p.tenant.ID), func(ctx context.Context) (err error) {
		n, err = db.Table("users").Count(ctx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func connectAs(t *testing.T, client *laraveltest.Client, user, password, database string) context.Context {
	t.Helper()

	u := centralURL(t, client)
	u.User, u.Path = url.UserPassword(user, password), "/"+database

	return open(t, u.String())
}

func provisionerPool(t *testing.T, client *laraveltest.Client) *db.DB {
	t.Helper()

	provisionerURL, err := services.From(client.Context()).TenantAdmin.ProvisionerURL()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(db.Config{URL: provisionerURL, MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}

	return pool
}

func open(t *testing.T, rawURL string) context.Context {
	t.Helper()

	pool, err := db.Open(db.Config{URL: rawURL, MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })

	return pool.Context(context.Background())
}

func centralURL(t *testing.T, client *laraveltest.Client) *url.URL {
	t.Helper()

	u, err := url.Parse(config.From(client.Context()).Database.URL)
	if err != nil {
		t.Fatal(err)
	}

	return u
}

func currentDatabase(t *testing.T, ctx context.Context) string {
	t.Helper()

	name, err := db.SelectOne[string](ctx, "select current_database()")
	if err != nil {
		t.Fatal(err)
	}

	return name
}
