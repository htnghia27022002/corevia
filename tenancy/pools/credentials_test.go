package pools

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"testing"

	"app/models"
)

func target(secretRef string) Target {
	return Target{
		Tenant:   models.Tenant{ID: 42},
		Database: models.TenantDatabase{Database: "t_42", Role: "t_42_app", SecretRef: secretRef},
		Cluster:  models.DBCluster{Host: "db.internal", Port: 5432, Options: "sslmode=require"},
	}
}

func TestDerivedPasswordsAreTheHMACOfTheTenantID(t *testing.T) {
	mac := hmac.New(sha256.New, []byte("master-v2"))
	mac.Write([]byte("tenant-db:42"))
	want := hex.EncodeToString(mac.Sum(nil))

	if got := DerivedPassword([]byte("master-v2"), 42); got != want {
		t.Errorf("DerivedPassword = %s, want %s", got, want)
	}
	if DerivedPassword([]byte("master-v2"), 43) == want || DerivedPassword([]byte("master-v1"), 42) == want {
		t.Error("the password does not depend on the tenant and the key")
	}
}

func TestURLsUseTheRoleAndPasswordOfTheSecretForm(t *testing.T) {
	cfg := Config{Env: "local", LocalURL: "postgres://local-user:local-pass@127.0.0.1/corevia", Secrets: map[int][]byte{2: []byte("master-v2")}}

	derived, err := databaseURL(cfg, target("derived:v2"))
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(derived)
	password, _ := u.User.Password()
	if u.User.Username() != "t_42_app" || password != DerivedPassword([]byte("master-v2"), 42) || u.Host != "db.internal:5432" || u.Path != "/t_42" || u.RawQuery != "sslmode=require" {
		t.Errorf("derived URL = %s", derived)
	}

	local, err := databaseURL(cfg, target("local"))
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(local)
	password, _ = u.User.Password()
	if u.User.Username() != "local-user" || password != "local-pass" || u.Path != "/t_42" {
		t.Errorf("local URL = %s", local)
	}

	pooled := target("local")
	pooled.Cluster.PoolerHost, pooled.Cluster.PoolerPort = new("pooler.internal"), new(int64(6432))
	viaPooler, _ := databaseURL(cfg, pooled)
	if u, _ := url.Parse(viaPooler); u.Host != "pooler.internal:6432" {
		t.Errorf("pooled URL host = %s, want the pooler", u.Host)
	}
}

func TestUnsupportedSecretFormsAreRefusedWithoutDetail(t *testing.T) {
	cfg := Config{Env: "local", LocalURL: "postgres://local-user:local-pass@127.0.0.1/corevia", Secrets: map[int][]byte{1: []byte("master-v1")}}
	production := cfg
	production.Env = "production"

	for name, tc := range map[string]struct {
		cfg Config
		ref string
	}{
		"local in production":  {production, "local"},
		"missing key version":  {cfg, "derived:v9"},
		"malformed version":    {cfg, "derived:vx"},
		"secret manager":       {cfg, "sm:tenants/42"},
		"unknown form":         {cfg, "plain:hunter2"},
		"empty":                {cfg, ""},
		"local without a URL":  {Config{Env: "local"}, "local"},
		"derived without keys": {Config{Env: "local"}, "derived:v1"},
	} {
		url, err := databaseURL(tc.cfg, target(tc.ref))
		if !errors.Is(err, ErrUnavailable) || url != "" {
			t.Errorf("%s: url %q, err %v; want ErrUnavailable", name, url, err)
		}
		if err != nil && (strings.Contains(err.Error(), "local-pass") || strings.Contains(err.Error(), "t_42") || strings.Contains(err.Error(), "hunter2")) {
			t.Errorf("%s: error %q leaks a detail", name, err)
		}
	}
}
