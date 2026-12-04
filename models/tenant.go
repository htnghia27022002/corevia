package models

import "time"

// Tenant is a tenant's entry in the central registry (ADR-0007, ADR-0008).
type Tenant struct {
	ID            int64        `json:"id"`
	Slug          string       `json:"slug"`
	Name          string       `json:"name"`
	Status        TenantStatus `json:"status" db:",default"`
	StatusReason  *string      `json:"status_reason"`
	IsHouse       bool         `json:"is_house" db:",default"`
	RolloutCohort string       `json:"rollout_cohort" db:",default"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`

	Database *TenantDatabase `json:"database,omitzero" model:"has_one"`
}

func (Tenant) TableName() string { return "core_tenants" }

// IsEnterable reports whether work may run in the tenant's context.
func (t Tenant) IsEnterable() bool {
	switch t.Status {
	case PendingVerification, PendingApproval, PendingPayment, Provisioning, Purged:
		return false
	}

	return true
}

// IsScheduleEligible reports whether per-tenant scheduled work runs for the tenant (BR-11).
func (t Tenant) IsScheduleEligible(includeSuspended bool) bool {
	switch t.Status {
	case Trial, Active, PastDue:
		return true
	case Suspended:
		return includeSuspended
	}

	return false
}

type TenantStatus string

const (
	PendingVerification TenantStatus = "pending_verification"
	PendingApproval     TenantStatus = "pending_approval"
	PendingPayment      TenantStatus = "pending_payment"
	Provisioning        TenantStatus = "provisioning"
	Trial               TenantStatus = "trial"
	Active              TenantStatus = "active"
	PastDue             TenantStatus = "past_due"
	Suspended           TenantStatus = "suspended"
	Cancelled           TenantStatus = "cancelled"
	Purged              TenantStatus = "purged"
)

// TenantStatuses lists every lifecycle state (ADR-0007 §5.2).
var TenantStatuses = []TenantStatus{
	PendingVerification, PendingApproval, PendingPayment, Provisioning,
	Trial, Active, PastDue, Suspended, Cancelled, Purged,
}

// ReservedSlug is a word that can never be a tenant subdomain (F-002 BR-7). Only
// tenancy.CheckName reads it.
type ReservedSlug struct {
	ID        int64          `json:"id"`
	Slug      string         `json:"slug"`
	Reason    ReservedReason `json:"reason"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func (ReservedSlug) TableName() string { return "core_reserved_slugs" }

type ReservedReason string

const (
	ReservedPlatformHost  ReservedReason = "platform_host"
	ReservedFutureFeature ReservedReason = "future_feature"
	ReservedBrand         ReservedReason = "brand"
	ReservedAbuse         ReservedReason = "abuse"
)

// TenantDatabase records where a tenant's database lives and its schema version.
type TenantDatabase struct {
	ID            int64          `json:"id"`
	TenantID      int64          `json:"tenant_id"`
	ClusterID     int64          `json:"cluster_id"`
	Database      string         `json:"database"`
	Role          string         `json:"role"`
	SecretRef     string         `json:"-"`
	Status        DatabaseStatus `json:"status" db:",default"`
	SchemaVersion *string        `json:"schema_version"`
	SchemaStatus  SchemaStatus   `json:"schema_status" db:",default"`
	SchemaError   *string        `json:"schema_error"`
	MigratedAt    *time.Time     `json:"migrated_at"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`

	Tenant  *Tenant    `json:"tenant,omitzero" model:"belongs_to"`
	Cluster *DBCluster `json:"cluster,omitzero" model:"belongs_to"`
}

func (TenantDatabase) TableName() string { return "core_tenant_databases" }

type DatabaseStatus string

const (
	DatabaseCreating  DatabaseStatus = "creating"
	DatabaseReady     DatabaseStatus = "ready"
	DatabaseRestoring DatabaseStatus = "restoring"
	DatabaseDropping  DatabaseStatus = "dropping"
	DatabaseDropped   DatabaseStatus = "dropped"
)

type SchemaStatus string

const (
	SchemaCurrent SchemaStatus = "current"
	SchemaBehind  SchemaStatus = "behind"
	SchemaFailed  SchemaStatus = "failed"
)

// DBCluster is a PostgreSQL cluster that holds tenant databases (ADR-0008 §7.3).
type DBCluster struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	Port         int64     `json:"port"`
	PoolerHost   *string   `json:"pooler_host"`
	PoolerPort   *int64    `json:"pooler_port"`
	Options      string    `json:"options" db:",default"`
	AcceptingNew bool      `json:"accepting_new" db:",default"`
	MaxDatabases int64     `json:"max_databases" db:",default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (DBCluster) TableName() string { return "core_db_clusters" }

// TenantMigrationRun is one tenant's schema rollout attempt (US-24).
type TenantMigrationRun struct {
	ID              int64              `json:"id"`
	TenantID        int64              `json:"tenant_id"`
	Release         *string            `json:"release"`
	FromVersion     *string            `json:"from_version"`
	ToVersion       *string            `json:"to_version"`
	FailedMigration *string            `json:"failed_migration"`
	Status          MigrationRunStatus `json:"status"`
	Error           *string            `json:"error"`
	StartedAt       time.Time          `json:"started_at"`
	FinishedAt      *time.Time         `json:"finished_at"`
}

func (TenantMigrationRun) TableName() string { return "core_tenant_migration_runs" }

type MigrationRunStatus string

const (
	RunRunning   MigrationRunStatus = "running"
	RunSucceeded MigrationRunStatus = "succeeded"
	RunFailed    MigrationRunStatus = "failed"
)
