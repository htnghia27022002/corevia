// Package pools opens and leases tenant databases (ADR-0008 §2.2). Only Core's tenancy
// package and tests use it; everything else enters a tenant with tenancy.Run.
package pools

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/models"
)

// Source leases a tenant's database: the production Registry, or tenancytest's fake.
type Source interface {
	// Acquire resolves the tenant on ctx, which must be bound to the central database.
	Acquire(ctx context.Context, tenantID int64) (Lease, error)
}

// Lease is a tenant database handed to one unit of work. Release returns it.
type Lease struct {
	DB      *db.DB
	Tenant  models.Tenant
	Release func()
}

// Config holds the pool settings that services.New reads from the environment.
type Config struct {
	// Required is the oldest schema version this code accepts (tenant.Required).
	Required string
	// Env is APP_ENV. The "local" secret form is refused in production.
	Env string
	// LocalURL is DATABASE_URL, whose credentials serve the "local" secret form.
	LocalURL string

	MaxConnections int
	MaxPools       int
	IdleTimeout    time.Duration
	MaxLifetime    time.Duration
	PoolIdle       time.Duration
	RegistryTTL    time.Duration

	// Secrets holds TENANT_DB_SECRET_V<n> by version, for "derived:v<n>" secret refs.
	Secrets map[int][]byte
}

// Target is a tenant's resolved registry entry: the tenant, its database row and its cluster.
type Target struct {
	Tenant   models.Tenant
	Database models.TenantDatabase
	Cluster  models.DBCluster
}

// Resolve reads the tenant's registry entry on ctx (the central database) and applies the gates
// in order: unknown or not enterable, no ready database, schema older than cfg.Required.
func Resolve(ctx context.Context, cfg Config, tenantID int64) (Target, error) {
	rows, err := db.Select[targetRow](ctx, resolveQuery, tenantID)
	if err != nil {
		return Target{}, fmt.Errorf("resolving tenant %d: %w", tenantID, err)
	}
	if len(rows) == 0 {
		return Target{}, ErrUnknownTenant
	}

	target := rows[0].target()
	switch {
	case !target.Tenant.IsEnterable():
		return Target{}, ErrUnknownTenant
	case target.Database.ID == 0 || target.Database.Status != models.DatabaseReady:
		return Target{}, ErrNoTenantDatabase
	case target.Database.SchemaVersion == nil || *target.Database.SchemaVersion < cfg.Required:
		return Target{}, ErrSchemaBehind
	}

	return target, nil
}

const resolveQuery = `
select t.id, t.slug, t.name, t.status, t.status_reason, t.is_house, t.rollout_cohort, t.created_at, t.updated_at,
	d.id as database_id, d.cluster_id, d.database, d.role, d.secret_ref, d.status as database_status,
	d.schema_version, d.schema_status, d.migrated_at,
	c.name as cluster_name, c.host, c.port, c.pooler_host, c.pooler_port, c.options
from core_tenants t
left join core_tenant_databases d on d.tenant_id = t.id
left join core_db_clusters c on c.id = d.cluster_id
where t.id = ?`

type targetRow struct {
	ID            int64
	Slug          string
	Name          string
	Status        models.TenantStatus
	StatusReason  *string
	IsHouse       bool
	RolloutCohort string
	CreatedAt     time.Time
	UpdatedAt     time.Time

	DatabaseID     *int64
	ClusterID      *int64
	Database       *string
	Role           *string
	SecretRef      *string
	DatabaseStatus *models.DatabaseStatus
	SchemaVersion  *string
	SchemaStatus   *models.SchemaStatus
	MigratedAt     *time.Time

	ClusterName *string
	Host        *string
	Port        *int64
	PoolerHost  *string
	PoolerPort  *int64
	Options     *string
}

func (r targetRow) target() Target {
	target := Target{Tenant: models.Tenant{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Status: r.Status, StatusReason: r.StatusReason,
		IsHouse: r.IsHouse, RolloutCohort: r.RolloutCohort, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}}
	if r.DatabaseID == nil {
		return target
	}

	target.Database = models.TenantDatabase{
		ID: *r.DatabaseID, TenantID: r.ID, ClusterID: *r.ClusterID, Database: *r.Database, Role: *r.Role,
		SecretRef: *r.SecretRef, Status: *r.DatabaseStatus, SchemaVersion: r.SchemaVersion,
		SchemaStatus: *r.SchemaStatus, MigratedAt: r.MigratedAt,
	}
	target.Cluster = models.DBCluster{
		ID: *r.ClusterID, Name: *r.ClusterName, Host: *r.Host, Port: *r.Port,
		PoolerHost: r.PoolerHost, PoolerPort: r.PoolerPort, Options: *r.Options,
	}

	return target
}
