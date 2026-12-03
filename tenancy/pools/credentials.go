package pools

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// DerivedPassword is a tenant role's password for the "derived:v<n>" secret form:
// hex(HMAC-SHA256(TENANT_DB_SECRET_V<n>, "tenant-db:" + id)) (ADR-0008 §2.1).
func DerivedPassword(secret []byte, tenantID int64) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("tenant-db:" + strconv.FormatInt(tenantID, 10)))

	return hex.EncodeToString(mac.Sum(nil))
}

var errNoCredentials = errors.New("the database row's secret form has no credentials here")

// databaseURL builds the tenant's connection URL in memory. It is never logged, stored or put
// into an error: every failure is the neutral ErrUnavailable.
func databaseURL(cfg Config, target Target) (string, error) {
	user, err := credentials(cfg, target)
	if err != nil {
		return "", because(ErrUnavailable, errNoCredentials)
	}

	host, port := target.Cluster.Host, target.Cluster.Port
	if target.Cluster.PoolerHost != nil && target.Cluster.PoolerPort != nil {
		host, port = *target.Cluster.PoolerHost, *target.Cluster.PoolerPort
	}

	u := url.URL{
		Scheme:   "postgres",
		User:     user,
		Host:     net.JoinHostPort(host, strconv.FormatInt(port, 10)),
		Path:     "/" + target.Database.Database,
		RawQuery: target.Cluster.Options,
	}

	return u.String(), nil
}

func credentials(cfg Config, target Target) (*url.Userinfo, error) {
	ref := target.Database.SecretRef
	switch {
	case ref == "local":
		return localCredentials(cfg)
	case strings.HasPrefix(ref, "derived:v"):
		version, err := strconv.Atoi(strings.TrimPrefix(ref, "derived:v"))
		secret := cfg.Secrets[version]
		if err != nil || len(secret) == 0 {
			return nil, errNoCredentials
		}

		return url.UserPassword(target.Database.Role, DerivedPassword(secret, target.Tenant.ID)), nil
	}

	// "sm:<path>" waits for the Phase 2 secret manager...
	return nil, errNoCredentials
}

// localCredentials serves the "local" form, used by tests and local demo tenants:
// DATABASE_URL's user and password, refused in production.
func localCredentials(cfg Config) (*url.Userinfo, error) {
	if cfg.Env == "production" || cfg.LocalURL == "" {
		return nil, errNoCredentials
	}
	u, err := url.Parse(cfg.LocalURL)
	if err != nil || u.User == nil {
		return nil, errNoCredentials
	}

	return u.User, nil
}
