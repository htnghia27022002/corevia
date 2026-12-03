package pools

import (
	"net/url"
	"strings"
	"testing"
)

func TestTheMigratorConnectsDirectlyWithItsOwnCredentials(t *testing.T) {
	tenant := target("derived:v1")
	tenant.Cluster.PoolerHost, tenant.Cluster.PoolerPort = new("pooler.internal"), new(int64(6432))
	admin := Admin{Env: "production", MigratorUser: "tenant_migrator", MigratorPassword: "migrator-secret"}

	raw, err := admin.MigratorURL(tenant)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	password, _ := u.User.Password()
	if u.User.Username() != "tenant_migrator" || password != "migrator-secret" || u.Host != "db.internal:5432" || u.Path != "/t_42" || u.RawQuery != "sslmode=require" {
		t.Errorf("migrator URL = %s, want the migrator on the cluster's own host, never the pooler", raw)
	}
	if admin.MigratorName() != "tenant_migrator" {
		t.Errorf("MigratorName = %q", admin.MigratorName())
	}
}

func TestAdminCredentialsFallBackToTheLocalUserOutsideProduction(t *testing.T) {
	local := Admin{Env: "local", LocalURL: "postgres://local-user:local-pass@127.0.0.1:5432/corevia?sslmode=disable"}

	raw, err := local.MigratorURL(target("local"))
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := url.Parse(raw); u.User.Username() != "local-user" {
		t.Errorf("local migrator URL user = %q, want DATABASE_URL's user", u.User.Username())
	}
	if local.MigratorName() != "local-user" {
		t.Errorf("MigratorName = %q, want local-user", local.MigratorName())
	}
	provisioner, err := local.ProvisionerURL()
	if err != nil || provisioner != local.LocalURL {
		t.Errorf("ProvisionerURL = %q, %v; want DATABASE_URL", provisioner, err)
	}

	explicit := Admin{Env: "local", LocalURL: local.LocalURL, Provisioner: "postgres://provisioner:p@127.0.0.1/postgres"}
	if got, _ := explicit.ProvisionerURL(); got != explicit.Provisioner {
		t.Errorf("ProvisionerURL = %q, want TENANT_PROVISIONER_URL", got)
	}

	production := Admin{Env: "production", LocalURL: local.LocalURL}
	if _, err := production.MigratorURL(target("local")); err == nil {
		t.Error("production fell back to DATABASE_URL's user for the migrator")
	}
	if _, err := production.ProvisionerURL(); err == nil {
		t.Error("production fell back to DATABASE_URL for the provisioner")
	}
	for _, err := range []error{errMigratorCredentials, errProvisionerURL} {
		if strings.Contains(err.Error(), "local-pass") {
			t.Errorf("error %q quotes a password", err)
		}
	}
}
