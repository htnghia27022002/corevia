package feature_test

import (
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/services"
	"app/tenancy/tenancytest"
	"app/tests"
)

// productionDomains appends valid production domains to env pairs, so a production test
// application starts (AC-8.2).
func productionDomains(env ...string) []string {
	return append(env, "PLATFORM_DOMAIN", "corevia.example", "STOREFRONT_DOMAIN", "corevia-shops.example")
}

func productionEnv(vars map[string]string) map[string]string {
	env := map[string]string{
		"APP_ENV":           "production",
		"APP_KEY":           "base64:5eYHfSpcj+IjRv+xHgZVYWOd72oLjqzPW84F3uYjJcg=",
		"PLATFORM_DOMAIN":   "corevia.example",
		"STOREFRONT_DOMAIN": "corevia-shops.example",
	}
	for name, value := range vars {
		env[name] = value
	}

	return env
}

// AC-8.2
func TestProductionRefusesToStartWithoutValidDomains(t *testing.T) {
	cases := map[string]struct {
		vars map[string]string
		want string
	}{
		"missing platform domain":     {map[string]string{"PLATFORM_DOMAIN": ""}, "PLATFORM_DOMAIN is not set"},
		"missing storefront domain":   {map[string]string{"STOREFRONT_DOMAIN": ""}, "STOREFRONT_DOMAIN is not set"},
		"local platform domain":       {map[string]string{"PLATFORM_DOMAIN": "localhost"}, `PLATFORM_DOMAIN is set to "localhost"`},
		"local storefront domain":     {map[string]string{"STOREFRONT_DOMAIN": "shop.localhost"}, `STOREFRONT_DOMAIN is set to "shop.localhost"`},
		"equal domains":               {map[string]string{"STOREFRONT_DOMAIN": "corevia.example"}, "STOREFRONT_DOMAIN"},
		"storefront under platform":   {map[string]string{"STOREFRONT_DOMAIN": "shops.corevia.example"}, "separate registrable domain"},
		"platform under storefront":   {map[string]string{"PLATFORM_DOMAIN": "app.corevia-shops.example"}, "separate registrable domain"},
		"IP address":                  {map[string]string{"PLATFORM_DOMAIN": "10.0.0.1"}, "PLATFORM_DOMAIN"},
		"session cookie domain":       {map[string]string{"SESSION_DOMAIN": ".corevia.example"}, "SESSION_DOMAIN must be empty"},
		"domain with a scheme":        {map[string]string{"PLATFORM_DOMAIN": "https://corevia.example"}, "PLATFORM_DOMAIN"},
		"domain with a port":          {map[string]string{"STOREFRONT_DOMAIN": "corevia-shops.example:8000"}, "STOREFRONT_DOMAIN"},
		"invalid host label":          {map[string]string{"STOREFRONT_DOMAIN": "shops_.example"}, "STOREFRONT_DOMAIN"},
		"session domain outside prod": {map[string]string{"APP_ENV": "local", "SESSION_DOMAIN": ".localhost"}, "SESSION_DOMAIN must be empty"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := productionEnv(tc.vars)

			_, err := services.LoadPlatform(config.NewEnv(env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("LoadPlatform error = %v, want one containing %q", err, tc.want)
			}

			options := bootstrap.Options()
			options.Env = config.NewEnv(env)
			app, err := laravel.New(options)
			if err == nil {
				app.Close()
				t.Fatal("the application started")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("startup error = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

func TestProductionAcceptsSeparateDomains(t *testing.T) {
	platform, err := services.LoadPlatform(config.NewEnv(productionEnv(map[string]string{
		"PLATFORM_DOMAIN":   " Corevia.Example. ",
		"STOREFRONT_DOMAIN": "corevia-shops.example",
	})))
	if err != nil {
		t.Fatal(err)
	}
	if platform.Domain != "corevia.example" || platform.StorefrontDomain != "corevia-shops.example" {
		t.Errorf("domains = %q and %q, want them normalised", platform.Domain, platform.StorefrontDomain)
	}
}

// AC-8.3
func TestNonProductionDefaultsToTheLocalDomains(t *testing.T) {
	platform, err := services.LoadPlatform(config.NewEnv(map[string]string{"APP_ENV": "local"}))
	if err != nil {
		t.Fatal(err)
	}
	if platform.Domain != "localhost" || platform.StorefrontDomain != "localhost" {
		t.Errorf("domains = %q and %q, want localhost and localhost", platform.Domain, platform.StorefrontDomain)
	}
	if platform.Locale != "en" || platform.HostTTL != 30*time.Second || platform.MaxHosts != 10000 {
		t.Errorf("locale %q, host TTL %s, max hosts %d, want en, 30s and 10000", platform.Locale, platform.HostTTL, platform.MaxHosts)
	}
}

func TestThePlatformSettingsReadTheEnvironment(t *testing.T) {
	platform, err := services.LoadPlatform(config.NewEnv(map[string]string{
		"APP_ENV":           "staging",
		"PLATFORM_DOMAIN":   "platform.example",
		"STOREFRONT_DOMAIN": "shops.example",
		"PLATFORM_LOCALE":   "vi",
		"TENANT_HOST_TTL":   "5s",
		"TENANT_HOSTS_MAX":  "50",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if platform.Locale != "vi" || platform.HostTTL != 5*time.Second || platform.MaxHosts != 50 {
		t.Errorf("locale %q, host TTL %s, max hosts %d", platform.Locale, platform.HostTTL, platform.MaxHosts)
	}

	_, err = services.LoadPlatform(config.NewEnv(map[string]string{"APP_ENV": "local", "PLATFORM_LOCALE": "fr"}))
	if err == nil || !strings.Contains(err.Error(), "PLATFORM_LOCALE") {
		t.Errorf("PLATFORM_LOCALE=fr: error = %v, want a refusal naming the setting", err)
	}
}

// AC-7.2: addresses take the scheme and port from APP_URL and the hosts from the domains.
func TestThePlatformBuildsTenantAddresses(t *testing.T) {
	platform := services.Platform{Domain: "localhost", StorefrontDomain: "localhost"}

	if got := platform.StorefrontURL("http://localhost:8000", "demo"); got != "http://demo.localhost:8000/" {
		t.Errorf("StorefrontURL = %q", got)
	}
	if got := platform.BackOfficeURL("http://localhost:8000", "demo"); got != "http://app.localhost:8000/t/demo" {
		t.Errorf("BackOfficeURL = %q", got)
	}

	live := services.Platform{Domain: "platform.example", StorefrontDomain: "shops.example"}
	if got := live.StorefrontURL("https://platform.example", "acme"); got != "https://acme.shops.example/" {
		t.Errorf("StorefrontURL = %q", got)
	}
	if got := live.BackOfficeURL("https://platform.example", "acme"); got != "https://app.platform.example/t/acme" {
		t.Errorf("BackOfficeURL = %q", got)
	}
}

// AC-8.1
func TestConfiguredDomainsServeTheStorefrontAndTheBackOffice(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLATFORM_DOMAIN": "platform.example", "STOREFRONT_DOMAIN": "shops.example"}))
	a := tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"))

	if got := tenancytest.StorefrontURL(client, a, "/"); got != "http://acme.shops.example/" {
		t.Fatalf("StorefrontURL = %s", got)
	}
	client.Get("http://acme.shops.example/").AssertOK().AssertInertia("Storefront/Home").AssertProp("tenant.name", "Acme Shop")
	tenancytest.ActingAsStaff(t, client, a).Get("http://app.platform.example/t/acme").AssertOK().AssertInertia("BackOffice/Home").AssertProp("tenant.name", "Acme Shop")

	client.Get("http://platform.example/").AssertOK().AssertInertia("Welcome")
	client.Get("http://acme.localhost/").AssertNotFound()
	client.Get("http://app.example.com/t/acme").AssertNotFound()
}
