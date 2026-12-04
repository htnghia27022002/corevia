package migrations

// CentralTables lists every table of the central database with the reason it is central (BR-14).
// The schema guard fails on a central table without an entry here.
var CentralTables = map[string]string{
	"users":                      "Operators and staff are platform-level identities, read before a tenant context exists (D17).",
	"sessions":                   "Framework session store, shared infrastructure (ADR-0008 §1.1).",
	"cache":                      "Framework cache store, shared infrastructure; tenant keys carry the tenant (ADR-0008 §1.1).",
	"cache_locks":                "Framework lock store, shared infrastructure; tenant lock names carry the tenant (ADR-0008 §1.1).",
	"jobs":                       "Framework queue, shared infrastructure; tenant jobs carry an explicit TenantID (ADR-0008 §1.1).",
	"failed_jobs":                "Framework failed-job store, shared infrastructure (ADR-0008 §1.1).",
	"job_batches":                "Framework batch store, shared infrastructure (ADR-0008 §1.1).",
	"job_batch_jobs":             "Framework batch store, shared infrastructure (ADR-0008 §1.1).",
	"migrations":                 "The central database's own migration history.",
	"core_tenants":               "Tenant registry, read before any tenant context exists.",
	"core_db_clusters":           "The PostgreSQL clusters that hold tenant databases (ADR-0008 §7.3).",
	"core_tenant_databases":      "Where each tenant's database lives, with its schema version (ADR-0008 §2.1).",
	"core_tenant_migration_runs": "Per-tenant schema rollout history (US-24).",
	"core_memberships":           "Links a central staff identity to a tenant; checked before the tenant database is bound (D17).",
	"core_reserved_slugs":        "Reserved tenant subdomains, checked before a tenant exists (COR-02, ADR-0007 §5.6).",
}

// DualHomed lists the only table names that exist in both the central and every tenant database (D-6).
var DualHomed = map[string]string{
	"users":      "One User model and one session user type map both tables: operators and staff centrally, end users per tenant (D-6). Both keep identical columns.",
	"migrations": "Each database keeps its own migration history (ADR-0008 §5.2).",
}
