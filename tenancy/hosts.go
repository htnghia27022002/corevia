package tenancy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/services"
)

// ErrClosedTenant is a ResolveHost lookup's answer for a known tenant that cannot be served now:
// provisioning, suspended or cancelled (F-002 BR-4). It becomes the neutral 503.
var ErrClosedTenant = errors.New("tenancy: the tenant is not open")

// Hosts classifies request hosts by the configured domains and looks storefront subdomains up in
// the registry by slug (ADR-0011 §2). Its Lookup is ResolveHost's. Answers, including unknown and
// closed ones, are cached in process for HostTTL (BR-11).
type Hosts struct {
	platform services.Platform

	mu      sync.Mutex
	entries map[string]hostEntry
}

type hostEntry struct {
	id         ID
	err        error
	resolvedAt time.Time
}

func NewHosts(platform services.Platform) *Hosts {
	return &Hosts{platform: platform, entries: map[string]hostEntry{}}
}

// Lookup returns the tenant that serves host, ErrNotTenantHost for a platform host,
// ErrUnknownTenant for every other host, or ErrClosedTenant (BR-3, BR-4). host is normalised once;
// a host that is still not canonical, such as one with two trailing dots, is unknown.
func (h *Hosts) Lookup(ctx context.Context, host string) (ID, error) {
	host = Normalize(host)
	label, ok := h.storefrontLabel(host)
	switch {
	case !isCanonical(host):
		return None, ErrUnknownTenant
	case h.isPlatformHost(host):
		return None, ErrNotTenantHost
	case !ok:
		return None, ErrUnknownTenant
	}

	now := date.Now(ctx)
	if entry, ok := h.cached(host, now); ok {
		return entry.id, entry.err
	}

	id, err := lookupSlug(ctx, label)
	if err != nil && !errors.Is(err, ErrUnknownTenant) && !errors.Is(err, ErrClosedTenant) {
		return None, err
	}
	h.store(host, hostEntry{id: id, err: err, resolvedAt: now})

	return id, err
}

// Normalize lowercases host and drops its port, a trailing dot and IPv6 brackets (BR-3).
func Normalize(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")

	return strings.TrimSuffix(host, ".")
}

// isCanonical reports whether a normalised host has no empty label left, such as a second
// trailing dot, which a second normalisation would silently remove.
func isCanonical(host string) bool {
	return host == Normalize(host) && !strings.Contains(host, "..") && !strings.HasPrefix(host, ".")
}

func (h *Hosts) isPlatformHost(host string) bool {
	if host == h.platform.Domain {
		return true
	}
	label, ok := strings.CutSuffix(host, "."+h.platform.Domain)

	return ok && slices.Contains(PlatformLabels, label)
}

// storefrontLabel returns the one subdomain label in front of the storefront domain. Platform
// labels are never storefront hosts, and a label outside the subdomain format needs no query.
func (h *Hosts) storefrontLabel(host string) (string, bool) {
	label, ok := strings.CutSuffix(host, "."+h.platform.StorefrontDomain)
	if !ok || !subdomainPattern.MatchString(label) || slices.Contains(PlatformLabels, label) {
		return "", false
	}

	return label, true
}

func lookupSlug(ctx context.Context, slug string) (ID, error) {
	rows, err := db.Select[hostRow](Central(ctx), "select id, status from core_tenants where slug = ?", slug)
	if err != nil {
		return None, fmt.Errorf("looking up the tenant host: %w", err)
	}
	if len(rows) == 0 {
		return None, ErrUnknownTenant
	}

	switch rows[0].Status {
	case models.Trial, models.Active, models.PastDue:
		return ID(rows[0].ID), nil
	case models.Provisioning, models.Suspended, models.Cancelled:
		return None, ErrClosedTenant
	}

	return None, ErrUnknownTenant
}

type hostRow struct {
	ID     int64
	Status models.TenantStatus
}

func (h *Hosts) cached(host string, now time.Time) (hostEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[host]

	return entry, ok && h.isFresh(entry, now)
}

// store keeps the cache within MaxHosts: expired entries go first, and if it is still full, all of
// them, so a burst of random subdomains cannot grow it.
func (h *Hosts) store(host string, entry hostEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.entries[host]; !ok && len(h.entries) >= h.platform.MaxHosts {
		for known, old := range h.entries {
			if !h.isFresh(old, entry.resolvedAt) {
				delete(h.entries, known)
			}
		}
		if len(h.entries) >= h.platform.MaxHosts {
			clear(h.entries)
		}
	}
	h.entries[host] = entry
}

func (h *Hosts) isFresh(entry hostEntry, now time.Time) bool {
	return now.Sub(entry.resolvedAt) < h.platform.HostTTL
}
