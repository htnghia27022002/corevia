package tenancy_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tenancy"
	"app/tests"
)

func TestHostsNormalise(t *testing.T) {
	cases := map[string]string{
		"ACME.Example.COM":      "acme.example.com",
		"acme.example.com:8000": "acme.example.com",
		"acme.example.com.":     "acme.example.com",
		"Acme.Example.com.:443": "acme.example.com",
		"acme.example.com..":    "acme.example.com.",
		"127.0.0.1:8000":        "127.0.0.1",
		"[::1]:8000":            "::1",
		"[::1]":                 "::1",
		" acme.localhost ":      "acme.localhost",
		"":                      "",
	}
	for host, want := range cases {
		if got := tenancy.Normalize(host); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", host, got, want)
		}
	}
}

// BR-3, BR-4, AC-1.3, AC-1.5, AC-2.3–AC-2.5, AC-3.1, AC-3.2, AC-5.2, AC-5.3, AC-6.9
func TestHostsClassifyEveryKindOfHost(t *testing.T) {
	client := tests.New(t)
	byStatus := map[models.TenantStatus]models.Tenant{}
	for _, status := range models.TenantStatuses {
		byStatus[status] = tenantWithSlug(t, client, "s-"+string(status[:4])+fmt.Sprint(len(byStatus)), status)
	}
	acme := tenantWithSlug(t, client, "acme", models.Active)
	tenantWithSlug(t, client, "admin", models.Active)
	tenantWithSlug(t, client, "app", models.Active)
	if _, err := factories.ReservedSlug.Create(client.Context(), func(r *models.ReservedSlug) { r.Slug = "acme" }); err != nil {
		t.Fatal(err)
	}

	separate := services.Platform{Domain: "platform.example", StorefrontDomain: "shops.example", HostTTL: 30 * time.Second, MaxHosts: 100}
	same := services.Platform{Domain: "example.com", StorefrontDomain: "example.com", HostTTL: 30 * time.Second, MaxHosts: 100}

	type want struct {
		id  tenancy.ID
		err error
	}
	served := func(tenant models.Tenant) want { return want{id: tenancy.ID(tenant.ID)} }
	platform, unknown, closed := want{err: tenancy.ErrNotTenantHost}, want{err: tenancy.ErrUnknownTenant}, want{err: tenancy.ErrClosedTenant}

	cases := map[string]struct {
		platform services.Platform
		host     string
		want     want
	}{
		"apex":                         {separate, "platform.example", platform},
		"admin":                        {separate, "admin.platform.example", platform},
		"app":                          {separate, "app.platform.example", platform},
		"api":                          {separate, "api.platform.example", platform},
		"www":                          {separate, "www.platform.example:8000", platform},
		"platform host in capitals":    {separate, "APP.Platform.Example.", platform},
		"other platform label":         {separate, "acme.platform.example", unknown},
		"tenant":                       {separate, "acme.shops.example", served(acme)},
		"tenant in capitals with port": {separate, "ACME.shops.example:8000", served(acme)},
		"tenant with trailing dot":     {separate, "acme.shops.example.", served(acme)},
		"two trailing dots":            {separate, "acme.shops.example..", unknown},
		"two trailing dots and a port": {separate, "acme.shops.example..:8000", unknown},
		"empty label":                  {separate, "acme..shops.example", unknown},
		"leading dot":                  {separate, ".acme.shops.example", unknown},
		"platform with two dots":       {separate, "app.platform.example..", unknown},
		"nested labels":                {separate, "shop.acme.shops.example", unknown},
		"bare storefront domain":       {separate, "shops.example", unknown},
		"unknown subdomain":            {separate, "nosuch.shops.example", unknown},
		"invalid label":                {separate, "ac_me.shops.example", unknown},
		"admin on storefront":          {separate, "admin.shops.example", unknown},
		"app on storefront":            {separate, "app.shops.example", unknown},
		"api on storefront":            {separate, "api.shops.example", unknown},
		"www on storefront":            {separate, "www.shops.example", unknown},
		"foreign host":                 {separate, "evil.example", unknown},
		"suffix lookalike":             {separate, "acme.evilshops.example", unknown},
		"IPv4":                         {separate, "127.0.0.1", unknown},
		"IPv6":                         {separate, "[::1]:8000", unknown},
		"empty":                        {separate, "", unknown},
		"same: apex":                   {same, "example.com", platform},
		"same: app wins over a tenant": {same, "app.example.com", platform},
		"same: admin":                  {same, "admin.example.com:8000", platform},
		"same: tenant":                 {same, "acme.example.com", served(acme)},
		"same: nested":                 {same, "shop.acme.example.com", unknown},
	}
	for status, tenant := range byStatus {
		var outcome want
		switch status {
		case models.Trial, models.Active, models.PastDue:
			outcome = served(tenant)
		case models.Provisioning, models.Suspended, models.Cancelled:
			outcome = closed
		default:
			outcome = unknown
		}
		cases["status "+string(status)] = struct {
			platform services.Platform
			host     string
			want     want
		}{separate, tenant.Slug + ".shops.example", outcome}
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			id, err := tenancy.NewHosts(tc.platform).Lookup(client.Context(), tc.host)
			if id != tc.want.id || !errors.Is(err, tc.want.err) || (tc.want.err == nil) != (err == nil) {
				t.Errorf("Lookup(%q) = %d, %v; want %d, %v", tc.host, id, err, tc.want.id, tc.want.err)
			}
		})
	}
}

// BR-11, AC-9.1, AC-9.3: answers, including negative ones, are trusted for HostTTL, and the cache
// never holds more than MaxHosts entries.
func TestTheHostCacheExpiresAndStaysBounded(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	hosts := tenancy.NewHosts(services.Platform{Domain: "platform.example", StorefrontDomain: "shops.example", HostTTL: 30 * time.Second, MaxHosts: 3})
	acme := tenantWithSlug(t, client, "acme", models.Active)

	if id, err := hosts.Lookup(ctx, "acme.shops.example"); err != nil || id != tenancy.ID(acme.ID) {
		t.Fatalf("Lookup = %d, %v", id, err)
	}
	if _, err := db.Table("core_tenants").WhereEq("id", acme.ID).Update(ctx, db.Values{"status": models.Suspended}); err != nil {
		t.Fatal(err)
	}
	if id, err := hosts.Lookup(ctx, "acme.shops.example"); err != nil || id != tenancy.ID(acme.ID) {
		t.Errorf("within the TTL: Lookup = %d, %v; want the cached tenant", id, err)
	}
	if _, err := hosts.Lookup(ctx, "newshop.shops.example"); !errors.Is(err, tenancy.ErrUnknownTenant) {
		t.Fatalf("newshop before it exists: %v", err)
	}
	newshop := tenantWithSlug(t, client, "newshop", models.Active)
	if _, err := hosts.Lookup(ctx, "newshop.shops.example"); !errors.Is(err, tenancy.ErrUnknownTenant) {
		t.Errorf("within the TTL: newshop = %v, want the cached unknown answer", err)
	}

	client.Travel(31 * time.Second)
	if _, err := hosts.Lookup(ctx, "ACME.shops.example:8000"); !errors.Is(err, tenancy.ErrClosedTenant) {
		t.Errorf("after the TTL: Lookup = %v, want ErrClosedTenant", err)
	}
	if id, err := hosts.Lookup(ctx, "newshop.shops.example"); err != nil || id != tenancy.ID(newshop.ID) {
		t.Errorf("after the TTL: newshop = %d, %v", id, err)
	}

	for i := range 10 {
		if _, err := hosts.Lookup(ctx, fmt.Sprintf("random%d.shops.example", i)); !errors.Is(err, tenancy.ErrUnknownTenant) {
			t.Fatal(err)
		}
		if n := hosts.CachedHosts(); n > 3 {
			t.Fatalf("the cache holds %d hosts, want at most 3", n)
		}
	}
	if _, err := hosts.Lookup(ctx, "app.platform.example"); !errors.Is(err, tenancy.ErrNotTenantHost) {
		t.Fatal(err)
	}

	client.Travel(31 * time.Second)
	if _, err := hosts.Lookup(ctx, "fresh.shops.example"); !errors.Is(err, tenancy.ErrUnknownTenant) {
		t.Fatal(err)
	}
	if n := hosts.CachedHosts(); n != 1 {
		t.Errorf("after the TTL the cache holds %d hosts, want only the fresh one", n)
	}
}

// BR-13: a registry failure is not cached, so the next request tries again.
func TestARegistryFailureIsNotCached(t *testing.T) {
	client := tests.New(t)
	hosts := tenancy.NewHosts(services.Platform{Domain: "platform.example", StorefrontDomain: "shops.example", HostTTL: 30 * time.Second, MaxHosts: 3})

	broken, cancel := context.WithCancel(client.Context())
	cancel()
	if _, err := hosts.Lookup(broken, "acme.shops.example"); err == nil || errors.Is(err, tenancy.ErrUnknownTenant) {
		t.Fatalf("Lookup on a broken connection = %v, want the failure", err)
	}
	if n := hosts.CachedHosts(); n != 0 {
		t.Errorf("the failure was cached (%d hosts)", n)
	}
}

func tenantWithSlug(t *testing.T, client *laraveltest.Client, slug string, status models.TenantStatus) models.Tenant {
	t.Helper()

	tenant, err := factories.Tenant.Create(client.Context(), func(tenant *models.Tenant) { tenant.Slug, tenant.Status = slug, status })
	if err != nil {
		t.Fatal(err)
	}

	return tenant
}
