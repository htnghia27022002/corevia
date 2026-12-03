package pools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"app/models"
)

// Registry is the production Source. It opens each tenant's pool lazily, caches the registry
// row for RegistryTTL, and closes idle pools lazily on later acquires (D-9): there is no
// background goroutine.
type Registry struct {
	cfg Config

	mu      sync.Mutex
	entries map[int64]*entry
	swept   time.Time
}

type entry struct {
	pool       *db.DB
	target     Target
	location   string
	resolvedAt time.Time
	lastUsed   time.Time
	refs       int
	retired    bool
}

// held is an entry with a reference taken, and the pool and tenant read under the lock.
type held struct {
	entry  *entry
	pool   *db.DB
	tenant models.Tenant
}

// take adds a reference. The registry's lock must be held.
func (e *entry) take(now time.Time) held {
	e.refs++
	e.lastUsed = now

	return held{entry: e, pool: e.pool, tenant: e.target.Tenant}
}

const (
	pingTimeout = 5 * time.Second
	sweepEvery  = 30 * time.Second
)

func NewRegistry(cfg Config) *Registry {
	return &Registry{cfg: cfg, entries: map[int64]*entry{}}
}

// Config returns the settings the registry was built with.
func (r *Registry) Config() Config {
	return r.cfg
}

// Acquire leases the tenant's pool. ctx must be bound to the central database.
func (r *Registry) Acquire(ctx context.Context, tenantID int64) (Lease, error) {
	now := date.Now(ctx)

	if h, closing, ok := r.warm(tenantID, now); ok {
		closeAll(closing)
		return r.lease(ctx, h), nil
	}

	target, err := Resolve(ctx, r.cfg, tenantID)
	if err != nil {
		return Lease{}, err
	}
	location := locationOf(target)

	if h, closing, ok := r.refresh(tenantID, target, location, now); ok {
		closeAll(closing)
		return r.lease(ctx, h), nil
	}

	pool, err := r.open(ctx, target)
	if err != nil {
		return Lease{}, err
	}

	h, closing := r.insert(tenantID, &entry{pool: pool, target: target, location: location, resolvedAt: now}, now)
	closeAll(closing)

	return r.lease(ctx, h), nil
}

// Close closes every pool. Leases still in use fail afterwards.
func (r *Registry) Close() error {
	r.mu.Lock()
	var closing []*db.DB
	for id, e := range r.entries {
		closing = append(closing, e.pool)
		delete(r.entries, id)
	}
	r.mu.Unlock()

	return closeAll(closing)
}

// warm takes a reference on a cached entry whose registry row is younger than RegistryTTL.
func (r *Registry) warm(tenantID int64, now time.Time) (held, []*db.DB, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	e := r.entries[tenantID]
	if e == nil || now.Sub(e.resolvedAt) >= r.cfg.RegistryTTL {
		return held{}, nil, false
	}
	h := e.take(now)

	var closing []*db.DB
	if now.Sub(r.swept) >= sweepEvery {
		closing = r.evict(now)
	}

	return h, closing, true
}

// refresh keeps a cached pool whose tenant still lives at the same location, with the fresh row.
func (r *Registry) refresh(tenantID int64, target Target, location string, now time.Time) (held, []*db.DB, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	e := r.entries[tenantID]
	if e == nil || e.location != location {
		return held{}, nil, false
	}
	e.target, e.resolvedAt = target, now

	return e.take(now), r.evict(now), true
}

// insert stores a newly opened pool. When another acquire won the race to the same location,
// it keeps the winner and closes ours. A pool at an old location is retired: it closes once
// its last lease is released.
func (r *Registry) insert(tenantID int64, fresh *entry, now time.Time) (held, []*db.DB) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var closing []*db.DB
	if e := r.entries[tenantID]; e != nil {
		if e.location == fresh.location {
			return e.take(now), []*db.DB{fresh.pool}
		}
		delete(r.entries, tenantID)
		e.retired = true
		if e.refs == 0 {
			closing = append(closing, e.pool)
		}
	}

	r.entries[tenantID] = fresh

	return fresh.take(now), append(closing, r.evict(now)...)
}

// evict removes entries without leases that are idle longer than PoolIdle, then the least
// recently used ones while there are more than MaxPools. Callers close the pools outside the lock.
func (r *Registry) evict(now time.Time) []*db.DB {
	r.swept = now

	var closing []*db.DB
	for id, e := range r.entries {
		if e.refs == 0 && now.Sub(e.lastUsed) > r.cfg.PoolIdle {
			closing = append(closing, e.pool)
			delete(r.entries, id)
		}
	}

	for r.cfg.MaxPools > 0 && len(r.entries) > r.cfg.MaxPools {
		var oldest int64
		var found *entry
		for id, e := range r.entries {
			if e.refs == 0 && (found == nil || e.lastUsed.Before(found.lastUsed)) {
				oldest, found = id, e
			}
		}
		if found == nil {
			break
		}
		closing = append(closing, found.pool)
		delete(r.entries, oldest)
	}

	return closing
}

func (r *Registry) lease(ctx context.Context, h held) Lease {
	e, pool := h.entry, h.pool
	if encrypter, err := crypt.From(ctx); err == nil {
		pool = pool.WithEncrypter(encrypter)
	}

	release := sync.OnceFunc(func() {
		r.mu.Lock()
		e.refs--
		e.lastUsed = date.Now(ctx)
		closing := e.retired && e.refs == 0
		r.mu.Unlock()

		if closing {
			h.pool.Close()
		}
	})

	return Lease{DB: pool, Tenant: h.tenant, Release: release}
}

// open connects to the tenant's database and pings it, so a missing or unreachable database
// fails here as ErrUnavailable.
func (r *Registry) open(ctx context.Context, target Target) (*db.DB, error) {
	url, err := databaseURL(r.cfg, target)
	if err != nil {
		return nil, err
	}

	pool, err := db.Open(db.Config{
		URL:            url,
		Name:           "tenant",
		MaxConnections: r.cfg.MaxConnections,
		IdleTimeout:    r.cfg.IdleTimeout,
		MaxLifetime:    r.cfg.MaxLifetime,
		Logger:         slog.Default(),
	}, postgres.Driver)
	if err != nil {
		// db.Open's error may quote the URL, so only the fact is kept...
		return nil, because(ErrUnavailable, errors.New("opening the tenant pool failed"))
	}

	ping, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Pool().PingContext(ping); err != nil {
		pool.Close()
		return nil, because(ErrUnavailable, err)
	}

	return pool, nil
}

// locationOf identifies where and as whom a pool connects, without the password.
func locationOf(target Target) string {
	c, d := target.Cluster, target.Database
	pooler := ""
	if c.PoolerHost != nil && c.PoolerPort != nil {
		pooler = fmt.Sprintf("%s:%d", *c.PoolerHost, *c.PoolerPort)
	}

	return fmt.Sprintf("%s:%d|%s|%s|%s|%s|%s", c.Host, c.Port, pooler, c.Options, d.Database, d.Role, d.SecretRef)
}

func closeAll(pools []*db.DB) error {
	var errs []error
	for _, pool := range pools {
		errs = append(errs, pool.Close())
	}

	return errors.Join(errs...)
}
