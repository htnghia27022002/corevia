package services

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
)

// Platform holds the two configured domains and the host gate's settings (ADR-0011 §1).
type Platform struct {
	// Domain is the platform domain P: admin., app., api., www. and the apex.
	Domain string
	// StorefrontDomain is the storefront domain S: <tenant subdomain>.S.
	StorefrontDomain string
	// Locale is the language of the neutral pages when the browser prefers neither en nor vi.
	Locale string
	// HostTTL is how long the host gate trusts a cached lookup (BR-11).
	HostTTL time.Duration
	// MaxHosts bounds the host gate's cache.
	MaxHosts int
}

const localDomain = "localhost"

// LoadPlatform reads PLATFORM_DOMAIN, STOREFRONT_DOMAIN and the host gate's settings. Outside
// production the domains default to localhost; production refuses missing, local, IP, equal or
// nested domains. SESSION_DOMAIN must be empty everywhere, so sessions stay host-only (BR-12).
// The domain errors are returned rather than recorded on env, so startup reports each once.
func LoadPlatform(env *config.Env) (Platform, error) {
	production := config.Environment(env.String("APP_ENV", string(config.Production))) == config.Production
	platform := Platform{
		Locale:   env.String("PLATFORM_LOCALE", "en"),
		HostTTL:  env.Value("TENANT_HOST_TTL", 30*time.Second, time.ParseDuration),
		MaxHosts: env.Int("TENANT_HOSTS_MAX", 10000),
	}

	var errs []error
	var err error
	if platform.Domain, err = domain(env, "PLATFORM_DOMAIN", production); err != nil {
		errs = append(errs, err)
	}
	if platform.StorefrontDomain, err = domain(env, "STOREFRONT_DOMAIN", production); err != nil {
		errs = append(errs, err)
	}
	if production && len(errs) == 0 && overlaps(platform.StorefrontDomain, platform.Domain) {
		errs = append(errs, fmt.Errorf("STOREFRONT_DOMAIN is set to %q, which must be a separate registrable domain from PLATFORM_DOMAIN %q (ADR-0007)", platform.StorefrontDomain, platform.Domain))
	}
	if platform.Locale != "en" && platform.Locale != "vi" {
		errs = append(errs, fmt.Errorf("PLATFORM_LOCALE is set to %q, which isn't en or vi", platform.Locale))
	}
	if session := env.String("SESSION_DOMAIN", ""); session != "" {
		errs = append(errs, fmt.Errorf("SESSION_DOMAIN must be empty: sessions are host-only (ADR-0004 §3, BR-12), but it is set to %q", session))
	}

	return platform, errors.Join(errs...)
}

// StorefrontURL is the tenant's storefront home, with APP_URL's scheme and port.
func (p Platform) StorefrontURL(appURL, slug string) string {
	return address(appURL, slug+"."+p.StorefrontDomain, "/")
}

// BackOfficeURL is the tenant's back office, with APP_URL's scheme and port.
func (p Platform) BackOfficeURL(appURL, slug string) string {
	return address(appURL, "app."+p.Domain, "/t/"+slug)
}

func address(appURL, host, path string) string {
	scheme, port := "http", ""
	if u, err := url.Parse(appURL); err == nil && u.Host != "" {
		scheme, port = u.Scheme, u.Port()
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	}

	return scheme + "://" + host + path
}

func domain(env *config.Env, name string, production bool) (string, error) {
	raw, _ := env.Lookup(name)
	if strings.TrimSpace(raw) == "" {
		if production {
			return "", fmt.Errorf("%s is not set: production needs its domain (ADR-0011)", name)
		}

		return localDomain, nil
	}

	value := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	switch {
	case !isHostName(value):
		return "", fmt.Errorf("%s is set to %q, which isn't a domain: use dot-separated host labels, without a scheme, port or path", name, raw)
	case production && (value == localDomain || strings.HasSuffix(value, "."+localDomain)):
		return "", fmt.Errorf("%s is set to %q, which is the local default and can't serve production", name, value)
	case production && net.ParseIP(value) != nil:
		return "", fmt.Errorf("%s is set to %q, which is an IP address and can't serve production", name, value)
	}

	return value, nil
}

func isHostName(value string) bool {
	if value == "" || len(value) > 253 {
		return false
	}
	for label := range strings.SplitSeq(value, ".") {
		if !isHostLabel(label) {
			return false
		}
	}

	return true
}

func isHostLabel(label string) bool {
	if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}

	return true
}

func overlaps(a, b string) bool {
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
}
