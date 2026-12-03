package pools

import (
	"errors"
	"net"
	"net/url"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

// Admin holds the credentials of the only paths that reach more than one tenant database: the
// schema rollout and local tenant database creation (BR-9). Tenant work never uses them.
type Admin struct {
	// Env is APP_ENV. Outside production the DATABASE_URL user stands in for both roles.
	Env string
	// LocalURL is DATABASE_URL.
	LocalURL string
	// MigratorUser and MigratorPassword are TENANT_MIGRATOR_USER and TENANT_MIGRATOR_PASSWORD.
	MigratorUser     string
	MigratorPassword string
	// Provisioner is TENANT_PROVISIONER_URL: a CREATEDB CREATEROLE role (DV-5).
	Provisioner string
	// Secrets holds TENANT_DB_SECRET_V<n> by version, for derived tenant role passwords.
	Secrets map[int][]byte
}

var (
	errMigratorCredentials = errors.New("no tenant migrator credentials: set TENANT_MIGRATOR_USER and TENANT_MIGRATOR_PASSWORD")
	errProvisionerURL      = errors.New("no tenant provisioner: set TENANT_PROVISIONER_URL")
)

// MigratorURL builds the migration runner's URL for target's database. It connects to the
// cluster itself, never through the pooler, because a migration run holds a session advisory lock.
func (a Admin) MigratorURL(target Target) (string, error) {
	user, err := a.migrator()
	if err != nil {
		return "", err
	}

	u := url.URL{
		Scheme:   "postgres",
		User:     user,
		Host:     net.JoinHostPort(target.Cluster.Host, strconv.FormatInt(target.Cluster.Port, 10)),
		Path:     "/" + target.Database.Database,
		RawQuery: target.Cluster.Options,
	}

	return u.String(), nil
}

// OpenMigrator opens a short-lived pool on target's database as the migrator, with two
// connections: one holds the migration lock, the other runs the migration.
func (a Admin) OpenMigrator(target Target) (*db.DB, error) {
	url, err := a.MigratorURL(target)
	if err != nil {
		return nil, err
	}

	pool, err := db.Open(db.Config{URL: url, Name: "tenant_migrator", MaxConnections: 2}, postgres.Driver)
	if err != nil {
		// db.Open's error may quote the URL, so only the fact is kept...
		return nil, errors.New("opening the migrator's connection failed")
	}

	return pool, nil
}

// MigratorName is the role that owns tenant databases and runs their migrations.
func (a Admin) MigratorName() string {
	user, err := a.migrator()
	if err != nil {
		return ""
	}

	return user.Username()
}

// ProvisionerURL is the URL of the role that creates tenant roles and databases.
func (a Admin) ProvisionerURL() (string, error) {
	if a.Provisioner != "" {
		return a.Provisioner, nil
	}
	if a.Env == "production" || a.LocalURL == "" {
		return "", errProvisionerURL
	}

	return a.LocalURL, nil
}

func (a Admin) migrator() (*url.Userinfo, error) {
	if a.MigratorUser != "" {
		return url.UserPassword(a.MigratorUser, a.MigratorPassword), nil
	}
	if a.Env == "production" {
		return nil, errMigratorCredentials
	}
	user, err := localCredentials(Config{Env: a.Env, LocalURL: a.LocalURL})
	if err != nil {
		return nil, errMigratorCredentials
	}

	return user, nil
}
