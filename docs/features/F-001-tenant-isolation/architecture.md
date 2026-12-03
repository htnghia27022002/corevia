---
feature: F-001-tenant-isolation
title: Tenant model and data isolation (delivery half F-001a)
stage: architecture
status: approved         # draft | approved
owner: tech-architect
requirements: ./requirements.md
updated: 2026-12-03
---

# F-001 Tenant model and data isolation — Technical design (F-001a)

## 0. Scope of this document

- **This document covers F-001a only:** US-1 to US-7, US-14 to US-21, US-23 and US-24 (product-owner split at G1, 2026-12-03).
- **F-001b** (US-8 to US-13 and US-22: cache, files, broadcasts, search, logs, traces, fail-closed visibility) gets its own design section or document **after ADR-0009** (per-tenant workers, queues, storage) is accepted. Nothing here depends on ADR-0009's limits, lanes or storage. ADR-0009 was accepted on 2026-12-03; one part of it is adopted early, without limits: the Core dispatcher `tenancy.Dispatch` / `tenancy.StartWorkflow` as the only way to dispatch tenant work (D-17), so that COR-29 later changes no module code. The files service with the `tenants/{id}/` prefix stays in F-001b. AC-22.1 and AC-22.2 are not in F-001a and are ignored here.
- **Binding design:** ADR-0008 (accepted). Every deviation from it is listed in §7 and in the G2 summary of the stage report. The still-valid parts of ADR-0004, plus ADR-0005, ADR-0006, ADR-0007, `domain-model.md`, `roles-and-permissions.md` and `state-machines.md`, apply.
- **Not built here** (owned elsewhere): host and custom-domain resolution, reserved names and the neutral page (COR-02); production provisioning and `ProvisionTenant` (COR-05); plans and `RequireModule` (COR-04); lifecycle transitions (COR-08); sign-in and invitation flows (ADM-01, CUS-01); `tenancy.Permit` and the role map (ADM-01 / PLT-07); the operator console (COR-03).
- **Framework:** `go.laravel.com` v0.1.1. Guides are cited as `file.md#anchor`. Signatures marked "go doc" were read with `go doc` from the installed module.

## 1. Solution summary

F-001a builds the Core tenancy layer that every later feature runs inside:
- a central **tenant registry** (`core_tenants`, `core_db_clusters`, `core_tenant_databases`, `core_tenant_migration_runs`, `core_memberships`);
- a **pool registry service** (`tenancy/pools`) that opens each tenant's database lazily with `db.Open` and binds it to a context;
- **`tenancy.Run`**, the single way into a tenant, plus `tenancy.Scope` (back office), `tenancy.ResolveHost` (storefront binding mechanism, installed in production by COR-02), `tenancy.Realm` (session realm check), the Core dispatcher `tenancy.Dispatch` / `tenancy.StartWorkflow` (dispatch time, D-17) and `tenancy.Job` (job middleware, execution time);
- **two migration sets**, with the `tenants:migrate` and `tenants:migrate-status` commands built on `db.Migrator`;
- **`tenancytest`**, which keeps four pre-built tenant test databases per test package and gives each test tenant a transaction on its own database, plus `AssertIsolated`;
- the guard tests in `tests/architecture`, and a separate CI job that proves role refusal with non-superuser roles.

Main trade-offs:
- Isolation is physical. A query without a tenant goes to the central database, where tenant tables do not exist. So "refused" means a PostgreSQL undefined-table error, which `tenancy.IsMissingTenant` classifies (C-8).
- Many mechanisms rely on framework behaviour that the guides do not document. Each one becomes an early spike (T-1 to T-10) with a stated fallback.

## 2. Data model

### 2.1 Where each table lives

| Table | Database | Created by | Reason (central allow-list text, BR-14) |
|---|---|---|---|
| `users` (operators, staff) | Central | existing `0001_01_01_000000_create_users_table` + new alter | Platform-level identities (D17). Read before a tenant context exists. |
| `sessions`, `cache`, `cache_locks`, `jobs`, `failed_jobs`, `job_batches`, `job_batch_jobs`, `migrations` | Central | framework helpers (existing) | Shared framework infrastructure (ADR-0008 §1.1). Keys written by tenant code carry the tenant (F-001b). |
| `core_tenants` | Central | new | Tenant registry. Read before any tenant context exists. |
| `core_db_clusters` | Central | new | The Postgres clusters that hold tenant databases (ADR-0008 §7.3) |
| `core_tenant_databases` | Central | new | Where each tenant's database lives, with its schema version (ADR-0008 §2.1) |
| `core_tenant_migration_runs` | Central | new | Per-tenant rollout history (US-24) |
| `core_memberships` | Central | new | Links a central staff identity to a tenant. Checked before the tenant database is bound (D17). |
| `users` (end users) | Tenant | new tenant migration | End-user accounts belong to one tenant (D17, Q33(a)) |
| `migrations` | Tenant | `db.Migrator` | The tenant database's own migration history (ADR-0008 §5.2) |
| `isolation_probes` | Tenant, **test databases only** | `tenancytest` fixture migration | Test-only fixture table chosen for F-001 ACs ("a tenant-owned table"). Never in a production migration set. |

**Dual-homed names.** `users` and `migrations` are the only table names that exist in both kinds of database. The schema guard (§9) allows exactly these two, through a reasoned list `migrations.DualHomed`. Every other name must appear in only one set (see design decision D-6 and clarification C-9).

### 2.2 Models (`models/`)

| Model (file) | Key fields | Relationships / notes |
|---|---|---|
| `Tenant` (`models/tenant.go`) | `ID int64`, `Slug`, `Name`, `Status TenantStatus`, `StatusReason *string`, `IsHouse bool` (`db:",default"`), `RolloutCohort string` (`db:",default"`), `CreatedAt`, `UpdatedAt`. `TableName() = "core_tenants"` | `TenantStatus` enum in the same file with all ten values of ADR-0007 §5.2. Helpers: `IsEnterable()` (not `pending_*`, not `provisioning`, not `purged`) and `IsScheduleEligible(includeSuspended bool)` (BR-11). Has one `TenantDatabase`. |
| `TenantDatabase` (`models/tenant.go`) | `ID`, `TenantID`, `ClusterID`, `Database`, `Role`, `SecretRef` (`json:"-"`), `Status DatabaseStatus` (`creating`, `ready`, `restoring`, `dropping`, `dropped`), `SchemaVersion *string`, `SchemaStatus SchemaStatus` (`current`, `behind`, `failed`), `SchemaError *string`, `MigratedAt *time.Time`, timestamps. `TableName() = "core_tenant_databases"` | `Cluster *DBCluster` (`model:"belongs_to"`) |
| `DBCluster` (`models/tenant.go`) | `ID`, `Name`, `Host`, `Port int64`, `PoolerHost *string`, `PoolerPort *int64`, `Options string` (URL query such as `sslmode=require`), `AcceptingNew bool`, `MaxDatabases int64`, timestamps. `TableName() = "core_db_clusters"` | — |
| `TenantMigrationRun` (`models/tenant.go`) | `ID`, `TenantID`, `Release *string`, `FromVersion *string`, `ToVersion *string`, `FailedMigration *string`, `Status` (`running`, `succeeded`, `failed`), `Error *string`, `StartedAt`, `FinishedAt *time.Time`. `TableName() = "core_tenant_migration_runs"` | — |
| `Membership` (`models/membership.go`) | `ID`, `TenantID`, `UserID`, `Role` (`owner`, `admin`), `Status MembershipStatus` (`invited`, `active`, `deactivated`), `InvitedBy *int64`, `JoinedAt *time.Time`, timestamps. `TableName() = "core_memberships"` | Central only. Read by `tenancy.Scope`. |
| `User` (`models/user.go`, changed) | adds `Kind UserKind` (`operator`, `staff`, `end_user`; `db:",default"`) and `DeactivatedAt *time.Time` | **One model maps both `users` tables** (one `auth.Session` user type, `authentication.md#the-session-middleware`). Rule D-6: both tables keep identical columns. A column that applies to only one kind is nullable in both tables and checked `null` in the other. |
| `Users` provider (`models/users.go`, new) | embeds `auth.ModelUsers[User]`. `Find` and `FindForLogin` exclude rows with `deactivated_at` set | `authentication.md#finding-users-yourself`. Registered with `Users: []laravel.UserProvider{laravel.Users[models.User](models.Users{})}`. The database bound to the context decides which `users` table it reads. |

No money fields. No tenant table has a `tenant_id` column.

### 2.3 Central migrations (`database/migrations/`, registered in `migrations.All`)

All of them are additive, safe on populated tables, and run once on the central database.

| File | Change | Indexes / constraints |
|---|---|---|
| `2026_12_04_100000_add_identity_kind_to_users_table.go` | `users`: add `kind` string(16) not null default `'staff'`; add `deactivated_at` timestamp nullable; drop `users_email_unique`; add unique (`kind`, `email`) | `users_kind_email_unique` (per-kind uniqueness of staff and operator emails, BR-10, AC-17.8). Check `users_kind_check`: `kind in ('operator','staff')`. |
| `2026_12_04_100100_create_core_tenants_table.go` | `id`, `slug` string(63), `name`, `status` string(32) default `'provisioning'`, `status_reason` nullable, `is_house` boolean default false, `rollout_cohort` string(16) default `'rest'`, timestamps | `core_tenants_slug_unique`. Check `core_tenants_status_check` over the ten states. Check `core_tenants_rollout_cohort_check`: `canary`, `rest`. COR-25 adds "at most one house tenant"; COR-05 and COR-08 add their own columns by expand migrations. |
| `2026_12_04_100200_create_core_db_clusters_table.go` | `id`, `name`, `host`, `port` integer, `pooler_host` nullable, `pooler_port` nullable, `options` string default `''`, `accepting_new` boolean default true, `max_databases` integer default 500, timestamps | `core_db_clusters_name_unique` |
| `2026_12_04_100300_create_core_tenant_databases_table.go` | `id`, `tenant_id` FK `References("core_tenants")` restrict on delete, `cluster_id` FK `References("core_db_clusters")`, `database` string(63), `role` string(63), `secret_ref` string, `status` string(16) default `'creating'`, `schema_version` nullable, `schema_status` string(16) default `'behind'`, `schema_error` text nullable, `migrated_at` timestamp nullable, timestamps | `core_tenant_databases_tenant_id_unique` (one database per tenant). **`core_tenant_databases_cluster_id_database_unique`**: two tenants can never point at the same database (AC-21.7, BR-13). Checks on `status` and `schema_status`. |
| `2026_12_04_100400_create_core_tenant_migration_runs_table.go` | `id`, `tenant_id` FK `core_tenants`, `release` nullable, `from_version` nullable, `to_version` nullable, `failed_migration` nullable, `status` string(16), `error` text nullable, `started_at` timestamp, `finished_at` timestamp nullable | index (`tenant_id`, `started_at`) |
| `2026_12_04_100500_create_core_memberships_table.go` | `id`, `tenant_id` FK `core_tenants`, `user_id` FK `users`, `role` string(16), `status` string(16) default `'invited'`, `invited_by` nullable, `joined_at` timestamp nullable, timestamps | `core_memberships_tenant_id_user_id_unique`; index (`user_id`). The "one owner per tenant" partial index is deferred to ADM-01, because `schema.md` documents no partial index and no F-001a AC needs it. |

`database/migrations/central.go` (new) holds:
- `CentralTables map[string]string`: every table of §2.1 marked Central, each with its reason;
- `DualHomed map[string]string`: `users` and `migrations`, each with a reason.

The schema guard reads both (AC-18.5).

### 2.4 Tenant migration set (`database/migrations/tenant/`, package `tenant`)

| File | Change | Indexes / constraints |
|---|---|---|
| `tenant.go` | `var All = []db.Migration{...}` (Core's tenant list) and `const Required = "2026_12_04_200000_create_users_table"`: the newest tenant migration the code needs (ADR-0008 §5.3) | — |
| `2026_12_04_200000_create_users_table.go` | Tenant `users` with the same columns as the central one after §2.3: `id`, `kind` default `'end_user'`, `name`, `email`, `email_verified_at` nullable, `password`, `remember_token` nullable, `deactivated_at` nullable, timestamps | `users_email_unique` (one account per email per tenant, AC-17.1, AC-17.2). Check `users_kind_check`: `kind = 'end_user'`. No `contact_id` yet: COR-06 adds it to both tables under rule D-6. |

- **The tenant set is assembled in `bootstrap`**: `bootstrap.TenantMigrations() []db.Migration` returns `tenant.All` plus each module's exported list (none yet). Modules never call `app.Migrations` (ADR-0005 §3).
- **It is never passed to `Options.Migrations`.** It reaches the app through `services.New(env, app, bootstrap.TenantMigrations())`, so commands read it from `services.From(ctx).TenantMigrations` without importing `bootstrap` (`services.md#avoiding-import-cycles`).
- **Every tenant migration name must match `^\d{4}_\d{2}_\d{2}_\d{6}_`**, so the lexicographic comparison of `schema_version` with `Required` is correct. The migration-set guard checks this.

### 2.5 Factories and seeders

- `database/factories/tenant.go`: `Tenant` (active, unique slug `t-<faker word><n>`), `Membership`, `StaffUser` (kind `staff`). `database/factories/user.go` keeps `User`. Its default kind becomes `staff` through the column default.
- **No seeder creates tenant databases.** Every seeder in a run shares one database transaction (`go doc go.laravel.com Seeder`), and `CREATE DATABASE` cannot run inside one. Local demo tenants come from the `tenants:demo` command (§4, T-26), which `scripts/setup.sh` runs. The existing `database` seeder now creates the test user with kind `staff`.

## 3. Packages, files and APIs

### 3.1 Layout

Import direction (no cycles): `bootstrap → commands, routes → tenancy → services → tenancy/pools → models`.

```
tenancy/
  tenancy.go     ID, None, FromContext, Run, Current, Central, errors, IsMissingTenant
  http.go        Scope, ResolveHost, Realm, MarkRealm, RenderError, request transaction
  jobs.go        Job (queue.Middleware), Scoped
  dispatch.go    Dispatch, Bulk, StartWorkflow, StartWorkflowOnce (Core dispatcher, D-17)
  each.go        Each, IncludeSuspended
  databases.go   CreateDatabase (role + database + grants), EnsureNotProduction
  pools/
    pools.go       Source, Lease, Registry (map + mutex, refcount, LRU, TTL), Resolve
    credentials.go URL building, derived passwords, secret_ref forms
    pools_test.go  unit tests (eviction, refcount, credentials, URL never logged)
  tenancytest/
    tenancytest.go NewTenant, options, Committed, Context, Staff, EndUser, ActingAsStaff, test database set, fake Source, self-check, ScratchDatabases
    isolated.go    AssertIsolated, Resource, Between
    fixture/       Fixture option: isolation_probes migration, test-only routes and handlers, job, queued listener, workflow, command
models/          tenant.go, membership.go, user.go (changed), users.go (provider)
database/migrations/  central.go, new central migrations, tenant/ (tenant set)
database/factories/   tenant.go
services/services.go  TenantPools pools.Source, TenantMigrations []db.Migration
bootstrap/app.go      TenantMigrations(), Users provider, Realm middleware, Errors.Render, services wiring
commands/        tenants_migrate.go, tenants_migrate_status.go, tenants_demo.go
jobs/platform.go PlatformJobs allow-list (empty in F-001a)
tests/architecture/   guards (§9)
tests/feature/        tenancy_*_test.go, tenants_*_test.go
tests/roles/          role-refusal suite (build tag roles), run by verify.sh and the CI roles job
scripts/ci/roles.sql  role and database setup for the roles suite
```

### 3.2 `tenancy` API (Core only. Modules use only `Run`, `FromContext`, `Current`, `Job`, `Scoped`, `Dispatch`, `Bulk`, `StartWorkflow`, `StartWorkflowOnce`, `Each`, `ID`.)

```go
type ID int64                                // the tenant's registry id
const None ID = 0                            // "no tenant"; never a real tenant (AC-1.5, AC-21.5)
func (id ID) MarshalJSON() ([]byte, error)   // refuses None: backstop for paths outside the dispatcher, e.g. queued listeners (AC-6.2, B22)

func FromContext(ctx context.Context) (ID, bool)                   // AC-1.4, AC-1.5
func Run(ctx context.Context, id ID, fn func(ctx context.Context) error) error
func Current(ctx context.Context) (models.Tenant, error)           // registry entry of the context's tenant only (AC-23.9)
func Central(ctx context.Context) context.Context                  // Core contracts only; banned under modules/ (AC-23.7)
func IsMissingTenant(err error) bool                               // SQLSTATE 42P01 on a context with no tenant (C-8)
func Job(id ID) queue.Middleware                                   // queues.md#job-middleware

type Scoped interface{ Tenant() ID }                                // every tenant job and tenant workflow implements it: `return j.TenantID`
func Dispatch(ctx context.Context, job Scoped) (queue.JobID, error)                   // go doc queue.Dispatch
func Bulk(ctx context.Context, jobs ...Scoped) ([]queue.JobID, error)                 // go doc queue.Bulk
func StartWorkflow(ctx context.Context, wf Scoped) (workflow.RunID, error)            // go doc workflow.PendingStart.Start
func StartWorkflowOnce(ctx context.Context, key string, wf Scoped) (workflow.Started, error) // go doc workflow.PendingStart.StartOnce
func Each(ctx context.Context, fn func(ctx context.Context, id ID) error, opts ...EachOption) error
var IncludeSuspended EachOption

type Scope struct{}                                                // route-group middleware, path parameter {tenant} = slug
type ResolveHost struct{ Lookup func(ctx context.Context, host string) (ID, error) } // global; Lookup supplied by COR-02
type Realm struct{}                                                // web group, right after auth.Session
func MarkRealm(r *web.Request) error                               // called by every login flow right after auth.Login
func RenderError(r *web.Request, err error) *web.Response          // Options.Errors.Render: neutral 503
func CreateDatabase(ctx context.Context, admin *db.DB, spec DatabaseSpec) error // non-production, tests, roles suite
func EnsureNotProduction(ctx context.Context) error                // AC-21.4

var (
	ErrNoTenant          // "no tenant is established"                 (status 404 in requests)
	ErrTenantSwitch      // entering another tenant inside a unit       (AC-1.6)
	ErrUnknownTenant     // not in the registry, not enterable, purged  (404)
	ErrNoTenantDatabase  // no ready database row                       (503, neutral)
	ErrUnavailable       // database unreachable                        (503, neutral)
	ErrSchemaBehind      // schema_version < tenant.Required            (503, neutral, AC-24.5)
)
```

- The sentinel errors use unexported types with `StatusCode()` (`errors.md#errors-with-their-own-status`).
- Their messages are fixed and neutral: "Service temporarily unavailable." for every 503. They contain no tenant id, database name or host (Q-13). The cause is kept in an unexported field, so it can be logged in F-001b (AC-22.2), and is never put into `Error()`.

### 3.3 `tenancy/pools`

```go
type Source interface {
	Acquire(ctx context.Context, tenantID int64) (Lease, error)
}
type Lease struct {
	DB      *db.DB         // tenant pool (production) or tenant transaction (tests)
	Tenant  models.Tenant
	Release func()
}
type Config struct {
	Required, Env string
	MaxConnections, MaxPools int
	IdleTimeout, PoolIdle, RegistryTTL time.Duration
	Secrets map[int][]byte
	...
}
func NewRegistry(cfg Config) *Registry                              // production Source
func Resolve(ctx context.Context, cfg Config, tenantID int64) (Target, error) // shared by Registry and the tenancytest fake
```

**`Resolve`** reads `core_tenants` joined with `core_tenant_databases` and `core_db_clusters`, on the context it receives. That context is always central, because `Run` refuses nesting. Then it applies the gates, in order:
1. no row, or the tenant is not enterable → `ErrUnknownTenant`;
2. no database row, or its status is not `ready` → `ErrNoTenantDatabase`;
3. `schema_version` is null or `< Required` → `ErrSchemaBehind`.

**`Registry`**:
- It keeps `map[int64]*entry` behind a `sync.Mutex` (`database.md#opening-databases-at-runtime`, `services.md#shared-state-and-concurrency`). An entry holds `*db.DB`, `refs`, `lastUsed`, the resolved row and `resolvedAt`.
- **Warm path:** the entry exists and its row is younger than `RegistryTTL` (default 30 s) → `refs++`. No database round trip.
- **Cold path:** `Resolve`, build the URL in memory, then:
  - `db.Open(db.Config{URL, Name: "tenant", MaxConnections: 3, IdleTimeout: 60s, MaxLifetime: 30m, Listener, Logger}, postgres.Driver)` (go doc `db.Config`, `db.Open`);
  - `.WithEncrypter(crypt.From(ctx))` (go doc `DB.WithEncrypter`, B3);
  - one `PingContext` on `Pool()` (`database.md#using-databasesql-directly`) to fail fast on a missing or unreachable database (`ErrUnavailable`);
  - insert under the lock. If another goroutine won the race, `Close` our pool.
- **Eviction** is lazy. On each cold path, and at most every 30 s on the warm path, entries with `refs == 0` that are idle longer than `PoolIdle` (5 min), or the least recently used ones when the map exceeds `MaxPools` (100), are removed under the lock and closed outside it (go doc `DB.Close`). A pool with work in flight is never closed. There is no background goroutine to manage, and `IdleTimeout` already returns idle connections to the server (D-9).
- **Credentials.** `secret_ref` has three forms:
  - `derived:v<n>` → `hex(HMAC-SHA256(TENANT_DB_SECRET_V<n>, "tenant-db:" + id))` (ADR-0008 §2.1);
  - `local` → the user and password of `DATABASE_URL`, refused when `APP_ENV=production` (used by `tenancytest` committed mode);
  - `sm:<path>` → not supported until Phase 2, so `ErrUnavailable`.

  The URL is built in memory and never logged, stored or wrapped into an error.

### 3.4 Services (`services/services.go`)

```go
type Services struct {
	TenantPools      pools.Source     // interface: production Registry, or tenancytest's fake (services.md#interfaces-and-concrete-types)
	TenantMigrations []db.Migration   // tenant set from bootstrap.TenantMigrations()
}
func New(env *config.Env, app *laravel.App, tenantMigrations []db.Migration) Services
```

`services.New` reads these settings with `env.Int` and `env.String` (`configuration.md#your-own-settings`):

| Variable | Default | Meaning |
|---|---|---|
| `TENANT_DB_MAX_CONNECTIONS` | 3 | Pool size per tenant database |
| `TENANT_POOLS_MAX` | 100 | Most open tenant pools per process |
| `TENANT_POOL_IDLE` | 5m | Idle time before a pool may be evicted |
| `TENANT_REGISTRY_TTL` | 30s | Age of the cached registry row |
| `TENANT_DB_SECRET_V1` … `V<n>` | — | Read until the first missing version. Empty fallbacks, as `services.md` advises. |
| `TENANT_MIGRATOR_USER`, `TENANT_MIGRATOR_PASSWORD` | the `DATABASE_URL` credentials outside production | Credentials of the tenant migration runner |

`bootstrap/app.go` wires it with `Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services { return services.New(env, app, TenantMigrations()) })` (go doc `BuildServices`).

### 3.5 `bootstrap/app.go` changes

- `Users: []laravel.UserProvider{laravel.Users[models.User](models.Users{})}`.
- `m.Web.Append(tenancy.Realm{})` right after `auth.Session[models.User]{}` and before `inertia.Middleware` (`middleware.md#ordering`).
- `Errors: web.Errors{Render: tenancy.RenderError}` (go doc `web.Errors`). For a request bound to a tenant, it maps `tenancy` 503 errors and `db.FailureOf(err)` in {`ConnectionFailure`, `MissingDatabase`, `LostConnection`} to the framework's 503 error response with no cause. Otherwise it returns nil, which keeps the default rendering.
- `tenancy.ResolveHost` is **not** installed in production in F-001a. COR-02 adds `m.Global.Prepend(tenancy.ResolveHost{Lookup: ...})` with its domain lookup. `tenancytest/fixture` installs it in tests with a lookup for `<slug>.tenant.test` hosts, so B1 and US-17 are proven now.
- `func TenantMigrations() []db.Migration` (§2.4).

## 4. Flows

### 4.1 `tenancy.Run` (every entry point ends here)

```
Run(ctx, id, fn)
 ├─ id == None                       → ErrNoTenant
 ├─ FromContext(ctx) == other tenant → ErrTenantSwitch (AC-1.6). Same tenant → a fresh lease, rebound (safe for background work).
 ├─ central := db.From(ctx)          (captured before binding; D-3)
 ├─ lease := services.From(ctx).TenantPools.Acquire(ctx, id)   (errors pass through unchanged)
 ├─ defer lease.Release()
 └─ fn( lease.DB.Context( withTenant( log.With(ctx, "tenant", id), id, central, lease.Tenant ) ) )
```

- `withTenant` stores `{id, central *db.DB, tenant models.Tenant}` behind a package-private key (`context.md#adding-values-of-your-own`).
- `lease.DB.Context` binds models, the query builder, raw SQL and `db.Transaction` to the tenant database (go doc `DB.Context`).
- `Central(ctx)` returns `central.Context(ctx)`. So Core contracts called from tenant code read the central database (or the test's central transaction), not the tenant database.
- `Current(ctx)` returns the registry entry carried by the context for the context's own tenant, and refreshes it through `Central(ctx)` when it is older than `RegistryTTL`. It takes no tenant argument (AC-23.9).

### 4.2 Back-office request: `app.<domain>/t/{tenant}/...` (`tenancy.Scope`)

```
global middleware → web group: StartSession → auth.Session (central users) → Realm → inertia → route group: auth.Authenticate → tenancy.Scope → handler
tenancy.Scope:
 1. slug := r.PathValue("tenant"); user := models.CurrentUser(r)
 2. one central query: tenant by slug LEFT JOIN membership(tenant, user)           (in-process slug cache: RegistryTTL)
 3. tenant missing / not enterable / user nil / user.Kind != staff / membership not active → web.Abort(404)   (AC-2.4, AC-17.5, AC-17.7, AC-17.10)
 4. tenancy.Run(r, tenant.ID, func(ctx) {
        db.Transaction(ctx, func(ctx) { res = next(r.WithContext(ctx)); if res.Status >= 500 { return errRollback } })   (AC-3.7, B6)
    })
 5. Run error → web.Fail(err): ErrNoTenantDatabase / ErrUnavailable / ErrSchemaBehind → neutral 503 (AC-23.3, AC-23.5, AC-24.5)
```

- The membership is put into the tenant context value for the future `tenancy.Permit` (ADM-01).
- Route models load with `model.FromRoute` on the bound request, so another tenant's ID is a `*db.NotFoundError`, which answers `404` with the same body as an ID that exists nowhere (`database.md#handling-errors`, AC-3.1 to AC-3.5).
- `model.Exists` runs on the bound request, so a reference to another tenant's record fails validation (`validation.md#database-records`, AC-3.6).

### 4.3 Storefront request (`tenancy.ResolveHost`, binding mechanism; resolution is COR-02)

```
ResolveHost (global, prepended): id, err := Lookup(r, r.Host)
 ├─ ErrNotTenantHost → next(r) untouched (platform hosts)
 ├─ ErrUnknownTenant → 404
 └─ tenancy.Run(r, id, func(ctx) { db.Transaction(ctx, … next(r.WithContext(ctx)) …) })
      → StartSession → auth.Session: models.Users.Find(ctx, id) reads the tenant's users (B1) → Realm → handler
```

- `Realm` compares the session value `realm` with the binding: `"tenant:<id>"` when a tenant is bound, `"central"` otherwise. A missing value counts as `"central"` (D-8).
- On a mismatch, `Realm` calls `auth.Logout(r)` and continues as a guest with `auth.WithUser[models.User](r, nil)` (go doc `auth.Logout`, `auth.WithUser`).
- So an end user of tenant A is never accepted in tenant B, even when B has a user with the same ID (AC-17.4), and a staff identity and an end-user account are never interchangeable (AC-17.9).
- `MarkRealm` must be called right after `auth.Login` by every login flow (ADM-01, CUS-01). The fixture's test login route calls it.

### 4.4 Jobs and queued listeners

- **Job shape.** A tenant job is a struct with `TenantID tenancy.ID`, plain IDs, and `func (j T) Tenant() tenancy.ID { return j.TenantID }`. `queue:"model"` fields are banned on tenant jobs until B4 is verified (C-5).
- **Dispatch (D-17).** Tenant jobs are dispatched only through the Core dispatcher, `tenancy.Dispatch(ctx, job)` or `tenancy.Bulk(ctx, jobs...)`. In F-001a it applies only ADR-0009 §2.2 admission step 1, with no limits, lanes or counters:
  1. `job.Tenant() == None` → `ErrNoTenant`, nothing queued (AC-6.2);
  2. the context has a tenant and it differs from `job.Tenant()` → `ErrTenantSwitch`, nothing queued (AC-1.6). A central context (scheduler fan-out, Core contracts) may dispatch for any tenant;
  3. `queue.Dispatch(ctx, job)` / `queue.Bulk(ctx, jobs...)` (go doc), on the job's default queue from `JobOptions` (module queue, ADR-0006). `Bulk` checks every job before pushing any.

  Inside the request transaction (D-7), `queue.Dispatch` pushes after the outermost transaction commits and discards the job on rollback (go doc `queue.Dispatch`). Spike T-4 confirms that this holds for a transaction on the tenant pool. COR-29 later adds profile reads, classes, lane choice (`queue.OnQueue`) and counters inside these same functions, so module call sites do not change. Chain and batch helpers are not built in F-001a. The guard bans `queue.Chain`/`Batch` under `modules/` until COR-29 adds tenant-aware helpers.
- **Backstop.** `ID.MarshalJSON` refuses `None`, so a tenant job that reaches the queue by another path (a queued listener whose event lacks a tenant, or Core code that bypasses the dispatcher) fails to encode and is not queued (B22). If B22 fails, the backstop is dropped. The dispatcher, the guard and `tenancy.Job(None)` (AC-6.3) still hold.
- **Worker.** `Middleware()` returns `[]queue.Middleware{tenancy.Job(j.TenantID)}` first (`queues.md#assigning-middleware-to-jobs`). `tenancy.Job(id)`:
  - `id == None` → `queue.Fail(ErrNoTenant)`: the job fails permanently with a reason that names the missing tenant, and `Handle` never runs (AC-6.3, `queues.md#releasing-deleting-and-failing`);
  - otherwise `tenancy.Run(ctx, id, next)`. A connection-class failure inside is wrapped as `ErrUnavailable`, so the job retries per its `JobOptions` or fails with "tenant database unavailable" (AC-23.6). Jobs for other tenants are unaffected.
- **Queued listeners** (`laravel.ListenQueued`) build the same kind of job from an event that carries `TenantID` (`events.md#queued-listeners`, AC-6.4). The event system pushes them, not the dispatcher (ADR-0009 §2.2). A listener does little work, or dispatches a job through `tenancy.Dispatch`.
- **Not in F-001a:** per-tenant fairness, rate limits and queues (ADR-0009, F-001b). The log values of the dispatching context travel with the job (`context.md#adding-to-the-context`), but the database binding does not. The explicit `TenantID` is the only source of truth.

### 4.5 Workflows

The workflow struct carries `TenantID tenancy.ID` (JSON tag) and implements `Scoped`. Every `run.Step` / `run.Do` body calls `tenancy.Run(ctx, w.TenantID, …)` (`workflows.md#steps`). A step after a wait re-enters its tenant like any other step (AC-6.5).

Runs are started only through `tenancy.StartWorkflow(ctx, wf)` or `tenancy.StartWorkflowOnce(ctx, key, wf)` (D-17). These apply the same checks as `Dispatch` (`None` → `ErrNoTenant`, other tenant → `ErrTenantSwitch`). They then call `workflow.Attribute("tenant", id).Start(ctx, wf)` (go doc `workflow.PendingStart`). `StartWorkflowOnce` prefixes the key with `tenants.<id>.`, so a `StartOnce` key always includes the tenant (ADR-0008 §4) without each caller remembering it. Tokens claimed in steps follow the same prefix rule by convention.

`go doc workflow.Start` says a run "captures context values from ctx … and restores them on every advance". Spike T-8 (B11) records whether that includes the tenant database binding. Either way, steps re-enter `tenancy.Run`, which accepts the same tenant when it is already bound (§4.1).

### 4.6 Background work (`r.Background`, `laravel.Background`, `db.Outside`, goroutines)

The rule (AGENTS.md checklist): re-enter `tenancy.Run` with the explicit ID. What F-001a guarantees, and tests (C-10):
- background work never reaches another tenant's database or central tenant data;
- a goroutine started with the request context fails once the response is sent (`context.md#background-work`);
- work started from a context without the binding is refused.

Spike B11 records whether the framework carries the binding into `r.Background`. If it does, background work without re-entry reads tenant A's own database, with a lease that has already been released.

### 4.7 Per-tenant scheduled work and commands

- **`tenancy.Each(ctx, fn, opts...)`.** It lists eligible tenants from the central registry: `trial`, `active`, `past_due`, plus `suspended` with `IncludeSuspended` (BR-11). It calls `fn(ctx, id)` once per tenant, from the central context, continues after a failure, and returns `errors.Join` of the failures, each tagged with the tenant ID only (AC-7.1 to AC-7.3).
- **A per-tenant scheduled task** is an `OnOneRunner` `s.Call` whose named function calls `Each` and dispatches one tenant job per tenant with `tenancy.Dispatch` from the central context (`scheduling.md#running-on-one-runner`, `scheduling.md#testing`). Each job binds its own tenant. ADR-0009's `FanOutDue` control-plane job replaces the `s.Call` body in COR-29 without changing the per-tenant jobs.
- **A platform task** does not call `Run`. A read of a tenant table from it is refused (AC-7.4).
- **Commands that touch tenant data** declare `--tenant` with `Flags` (`console.md#arguments-and-options`) and call `tenancy.Run(ctx, tenancy.ID(c.tenant), …)`. Without `--tenant` the ID is `None`, so `Run` returns `ErrNoTenant`: exit status 1, and the message is printed (`console.md#exit-status`, AC-7.5). Fan-out commands use `Each`.

### 4.8 Schema rollout: `tenants:migrate` and `tenants:migrate-status` (US-24)

**`tenants:migrate`** (`commands/tenants_migrate.go`)
- Options: `--tenant=<id>`, `--cohort=canary|rest|all` (default `all`), `--concurrency=N` (default 8), `--force` (required when `APP_ENV=production`, as `migrate` does), `--dry-run`.
- **Targets:** tenants whose database row is `ready` and whose status is not `purged`. Suspended and cancelled tenants are included (BR-16, AC-24.1). A tenant recorded as `current` at the newest version of `services.From(ctx).TenantMigrations` is skipped (AC-24.4).
- **Workers** (bounded by `--concurrency`) do only tenant-database work, for each target:
  1. open a short-lived pool as `tenant_migrator` (`db.Open`), ping it;
  2. `db.Migrator{DB: pool, Migrations: set, Starting: record}.Migrate(ctx)` (go doc `Migrator`; it runs pending migrations in name order, keeps a PostgreSQL advisory lock, stops at the first failure and keeps earlier ones);
  3. `Close` the pool.
- **The coordinating goroutine alone writes central bookkeeping**, after each result: `schema_version` (name of the last applied migration), `schema_status`, `schema_error`, `migrated_at`, and one `core_tenant_migration_runs` row with `failed_migration` taken from the `Starting` callback. So no concurrent use of the central transaction is needed, including in tests (`database.md#concurrent-work-in-a-transaction`).
- **Failures:** each tenant is independent (BR-16). The command prints a report table (tenant, from, to, status, failed migration). If any tenant failed, it returns an error that names every failed tenant, so the exit status is 1 (AC-24.2). A transactional migration that fails leaves no part of itself applied (go doc `Migration`). `NoTransaction` migrations must be idempotent.
- **Rerun** migrates only `behind` and `failed` tenants (AC-24.4).

**`tenants:migrate-status`** (`commands/tenants_migrate_status.go`)
- Prints every non-purged tenant with ID, slug, `schema_version` and a status: `failed` when `schema_status = failed`; `behind` when the version is older than the newest migration of the set; `current` otherwise (AC-24.3).
- Exits 3 (`console.Exit(3)`) when any tenant is `behind` or `failed`, for the post-deploy check (ADR-0008 §5.4).

**Deploy order** (ADR-0008 §5.4, unchanged): central `migrate --force`, then `tenants:migrate --cohort=canary --force` (stop on failure), then `--cohort=rest`, then the traffic shift, then `tenants:migrate-status`. Wiring it into Cloud deploy commands is B8 (COR-05 spike), not F-001a.

### 4.9 Local demo tenants: `tenants:demo` (US-21, AC-21.8)

- It refuses in production (`EnsureNotProduction`, AC-21.4).
- It ensures a `local` cluster row from the `DATABASE_URL` host, port and options.
- It ensures two demo tenants (`demo`, and `house` with `is_house`), looked up by slug.
- For each tenant:
  - `CreateDatabase` creates role `t_<id>_app` with the derived password, database `t_<id>` owned by the migrator user, `REVOKE CONNECT … FROM PUBLIC`, `GRANT CONNECT … TO t_<id>_app`, and default DML privileges. Each step is skipped when `pg_roles` / `pg_database` already have it;
  - it writes the `core_tenant_databases` row (`derived:v1`, `ready`);
  - it runs the same migration routine as `tenants:migrate --tenant=<id>`.
- A second run creates nothing new (AC-21.8). `scripts/setup.sh` runs it after `migrate --force`.

## 5. HTTP surface

**There are no production routes.** F-001a provides middleware, used by later features. The following routes are **test-only**: `tenancytest/fixture` registers them through a `laraveltest.OptionFunc` that wraps `Options.Routes.Web` (go doc `laraveltest.OptionFunc`). They are never in `bootstrap.Options()`.

| Method | URI | Handler (package.Func) | Middleware / policy | Response |
|---|---|---|---|---|
| GET | `/_fixture/t/{tenant}/probes` | `fixture/probes.Index` | `auth.Authenticate`, `tenancy.Scope` | JSON list + `total` |
| POST | `/_fixture/t/{tenant}/probes` | `fixture/probes.Store` | same | 201 / 422 |
| GET | `/_fixture/t/{tenant}/probes/{probe}` | `fixture/probes.Show` | same; `model.FromRoute` | 200 / 404 |
| PUT | `/_fixture/t/{tenant}/probes/{probe}` | `fixture/probes.Update` | same | 200 / 404 |
| DELETE | `/_fixture/t/{tenant}/probes/{probe}` | `fixture/probes.Destroy` | same | 204 / 404 |
| POST | `/_fixture/t/{tenant}/failing-probes` | `fixture/failingprobes.Store` | same | writes a probe, then `500` (AC-3.7) |
| GET | `/_fixture/t/{tenant}/leaky-probes/{probe}` | `fixture/leakyprobes.Show` | same; loads from a fixed tenant pool on purpose | AC-19.2 negative case |
| POST | `/_fixture/login` (host `<slug>.tenant.test`) | `fixture/endusersessions.Store` | `ResolveHost` (global, fixture lookup) | `auth.Login` + `tenancy.MarkRealm` |
| GET | `/_fixture/me` (host `<slug>.tenant.test`) | `fixture/endusers.Show` | same | current end user, or 404 for a guest (C-11) |

**Input** (`validation-and-input`), `fixture/probes.NewProbe`:
- `Slug` with `rule.Required`, `rule.Max(63)` and `model.Unique[Probe]()`;
- `Name` with `rule.Required`;
- `ParentID *int64` with `model.Exists[Probe]()`.

`Store` maps `db.IsUniqueViolation` to `web.Invalid("slug", …)` (`database.md#handling-errors`, AC-5.2, AC-5.3).

## 6. Background work

| Kind | Name | Trigger | Idempotent? | Retry |
|---|---|---|---|---|
| Core dispatcher | `tenancy.Dispatch`, `Bulk`, `StartWorkflow`, `StartWorkflowOnce` | every tenant job dispatch and tenant workflow start | n/a (refuses before pushing; pushes after commit inside a transaction) | the caller gets `ErrNoTenant` / `ErrTenantSwitch` or the queue's error |
| job middleware | `tenancy.Job(id)` | every tenant job and queued listener | n/a (binds only) | `ErrNoTenant` → `queue.Fail`. `ErrUnavailable` → the job's `JobOptions`. |
| schedule pattern | `tenancy.Each` + one job per tenant | `OnOneRunner` task (later features) | each job is idempotent (later features) | per job |
| command | `tenants:migrate` | deploy step | yes: `Migrate` skips applied migrations; reruns touch only behind/failed tenants | rerun |
| command | `tenants:migrate-status` | post-deploy check | read-only | — |
| command | `tenants:demo` | `scripts/setup.sh` (local, preview) | yes: existence checks per step | rerun |
| test fixtures | `fixture.TouchProbes` job, `fixture.AuditProbe` queued listener, `fixture.ProbeFlow` workflow, `fixture:probes-touch` command | tests only | — | — |

**The platform-job allow-list (`jobs.PlatformJobs`) is empty in F-001a.** Adding an entry needs a reason and the tech lead's approval in the feature's architecture doc (BR-14).

## 7. Design decisions

| # | Decision | Rejected alternatives | Rationale |
|---|---|---|---|
| D-1 | Follow ADR-0008 as binding: central default connection, per-tenant `db.Open` pools, per-tenant roles, two migration sets, `db.Migrator` runner | — | Accepted ADR |
| D-2 | `pools.Source` is an **interface** on `Services`, with two implementations: the production `Registry` and the `tenancytest` fake that returns a transaction per tenant | A concrete type with test hooks | The test fake is a real second caller. `services.md#interfaces-and-concrete-types` recommends an interface for an in-memory test replacement. Both share `pools.Resolve`, so the registry gates are tested for real. |
| D-3 | **Central access from tenant code goes through `tenancy.Central(ctx)`**, the central `*db.DB` captured from `db.From(ctx)` before binding. There is **no named `central` connection** in F-001a. | ADR-0008 §3.4 `db.Connection(ctx, "central")` | In tests, a named connection opens the URL from configuration (the development database), outside `RefreshDatabase`'s test copy and transaction. That would break every test that reads central data from tenant code. The captured handle is the test transaction in tests and the default pool in production. This is the shape of ADR-0008's B2 fallback. **Deviation, ADR-0008 amendment candidate** (OQ-1). |
| D-4 | Registry rows are cached **in process** per pool entry with a TTL of 30 s. No shared-cache key yet. | Shared cache key `t:{id}:registry` invalidated by Core | No F-001a code changes status or placement. COR-08 / COR-05 add invalidation when they add the transitions. Keeps the warm path to zero round trips (§7 budget). |
| D-5 | "Refused for lack of a tenant" = the central database's undefined-table error (SQLSTATE `42P01`, `db.QueryError.Code`), classified by `tenancy.IsMissingTenant` | Trip-wire views in the central database that raise "no tenant" | Trip-wire views would put tenant table names into the central schema, couple the two migration sets, and collide with `users`. The explicit warning log belongs to AC-22.1 (F-001b). See C-8. |
| D-6 | `users` is **dual-homed**: central rows are `operator`/`staff`, tenant rows are `end_user`, enforced by check constraints. One `User` model maps both, and **both tables keep identical columns**. | Rename the tenant table (`core_end_users`) | The framework allows one `auth.Session` user type, and the provider reads its model's table. Renaming needs two user types. Consequence: a no-tenant read of `users` returns central staff/operator rows, never end users (C-9). **ADR candidate** (OQ-2). |
| D-7 | Request transaction in `Scope` / `ResolveHost` (roll back when `res.Status >= 500`) | Per-action transactions | ADR-0008 §2.3 and AC-3.7. If B6 fails, the fallback is per-action transactions (C-3). |
| D-8 | Session realm marker `realm` (`central` / `tenant:<id>`), written by `MarkRealm` and checked by `Realm` after `auth.Session`. **A missing marker counts as `central`.** | A missing marker counts as a mismatch | Fail closed for end users: an end-user login that forgets `MarkRealm` is logged out on storefronts, which is loud and safe. It also keeps `client.ActingAs` usable for staff tests, because `ActingAs` bypasses the session (`authentication.md#testing`). |
| D-9 | Lazy pool eviction on acquire. No sweeper goroutine. | A 30 s background sweep (ADR-0008 §2.2) | `IdleTimeout` already releases idle server connections. An idle process holding closed-connection pools costs memory only. Avoids goroutine lifecycle in every command, since `services.New` runs for every command. |
| D-10 | `tenancy.ID.MarshalJSON` refuses `None`, as a **backstop** behind the dispatcher (D-17) | Rely on the dispatcher alone | The framework has no dispatch hook, and queued listeners are pushed by the event system, not the dispatcher. The type covers those paths. Needs B22. If B22 fails, the backstop is dropped, and AC-6.2 still holds through D-17 and its guard. |
| D-11 | `tenancytest` keeps **four pre-built tenant test databases per test package**: `<central test db>_t1 … _t4` (for example `ecom_test_1_t1`). Each test tenant gets one of them and a transaction on it. At most 4 tenants per test. | `CREATE DATABASE` per test tenant | Meets "test tenant ≤ 1 s p95" (Q-12). Like `RefreshDatabase`, databases persist between runs and are rebuilt when the tenant set changes (`Migrator.Status` shows an applied migration that is no longer registered). |
| D-12 | `tenancytest` **committed mode** (`tenancytest.Committed(client)`): the real `Registry` on the same test databases with `secret_ref = local`, and a `TRUNCATE` of the tenant tables at cleanup. Used only where real connections or real commits matter (AC-3.7, AC-5.3, AC-14.x, AC-23.5). | Every test committed | Real pools and concurrency where an AC needs them, and fast rollback everywhere else |
| D-13 | Tenant test pools are opened with `db.Config{StatementSavepoints: true}` (go doc `db.Config`) | — | A failing statement (a unique violation in AC-5.2) must not abort the test's tenant transaction, as `RefreshDatabase` does for the central one (go doc `RefreshDatabase`) |
| D-14 | Spike tests live in `tests/spikes/` during development. Each is promoted into the feature test that covers the mechanism, or deleted before review. | Keep permanent framework-contract tests | AGENTS.md: do not test framework behaviour itself. The feature tests exercise the same behaviour through application code, and they are re-run on every framework upgrade (ADR-0008 consequences). |
| D-15 | Local demo tenants come from a command (`tenants:demo`), not a seeder | A seeder with `db.Outside` | Seeders share one transaction (go doc `Seeder`). A command can refuse production cleanly and is idempotent per step. |
| D-17 | **Core dispatcher adopted from ADR-0009 (accepted 2026-12-03), without limits.** `tenancy.Dispatch`, `tenancy.Bulk`, `tenancy.StartWorkflow` and `tenancy.StartWorkflowOnce` are the only way to dispatch tenant work. In F-001a they check the tenant (`None` → `ErrNoTenant`, other tenant → `ErrTenantSwitch`), add the `tenant` workflow attribute and prefix `StartOnce` keys, then call `queue.Dispatch` / `queue.Bulk` / `workflow.Attribute(...).Start`. A guard bans the direct calls under `modules/` and in Core outside `tenancy` (§9). | (a) `MarshalJSON` only (previous D-10); (b) wait for COR-29 | (a) cannot check that the job's tenant matches the context (AC-1.6) and does not add workflow attributes or key prefixes. (b) would mean editing every module's dispatch sites later. The F-001a version has no dependency on ADR-0009's tables, caches or limits, so it is valid whether or not ADR-0009 is accepted. If ADR-0009 is rejected, the dispatcher is still the AC-6.2 enforcement point. |
| D-16 | `tenancy.ResolveHost` takes its `Lookup` as a field and is installed only by COR-02 (production) and by the fixture (tests) | Build host lookup over `core_tenant_domains` now | Host resolution is COR-02 scope. The binding order (before `StartSession`) is what B1 must prove, and the fixture proves it. |

**Central tables added with reasons (BR-14, tech-lead approval requested at G2):** `core_tenants`, `core_db_clusters`, `core_tenant_databases`, `core_tenant_migration_runs`, `core_memberships`, plus the change to `users`. Reasons are in §2.1. **Platform jobs added:** none.

### 7.1 Requirement clarifications (approved requirements, applied as stated)

Items marked **⚑** change or narrow an AC's meaning and are flagged in the G2 summary.

| # | AC / item | Clarification |
|---|---|---|
| C-1 | AC-4.4, AC-4.8 | Role refusal cannot be proven with the superuser test database. A separate suite, `tests/roles` (build tag `roles`), creates non-superuser roles and real per-tenant roles. The CI job `isolation-roles` runs it, and it is a required check and part of the gate (AC-20.3). `scripts/verify.sh` runs it by default as well. |
| C-2 | AC-22.1, AC-22.2 | Not in F-001a (US-22 is F-001b). Ignored here. |
| C-3 ⚑ | AC-3.7 | Depends on B6. If B6 fails, the fallback is per-action transactions: AC-3.7 then holds for writes made inside the action's `db.Transaction`. A handler that writes outside it and later fails would keep its write. The review checklist then requires every writing handler to use one. |
| C-4 ⚑ | US-21 (AC-21.6, AC-21.7) | In tests, "creates a tenant with its own database" means the tenant is assigned one of the four pre-built, migrated, empty tenant test databases of its test package, inside a transaction. A test may create at most 4 tenants; a fifth fails the test with a clear message. Local demo tenants (AC-21.8) get real `CREATE DATABASE`. |
| C-5 | US-6 | Tenant jobs carry plain IDs. `queue:"model"` fields are banned on tenant jobs (job registry guard) until B4 is verified. |
| C-6 | US-17 | Session realm marker (D-8). If B1 fails and its fallback fails too, escalate to the product owner, because end-user accounts would have to move to the central database. |
| C-7 | Q-13, Q-14 | Assumed answers apply: the neutral error is `503` "Service temporarily unavailable.", identical for every tenant. Tenant roles have no `CONNECT` on the central database. |
| C-8 ⚑ | AC-2.1–2.3, 4.7, 7.4, 14.2, 16.2 ("an error that says no tenant is established") | The refusal is the central database's "relation does not exist" error, recognised by `tenancy.IsMissingTenant(err)`. The tests assert that classification and that no row was read or written. The message itself names the table, not "no tenant". The explicit "tenant context is missing" log arrives with AC-22.1 (F-001b). Code that calls `Run` without a tenant gets `ErrNoTenant`, whose message does say it. |
| C-9 ⚑ | AC-2.1, AC-4.7, AC-16.2, BR-3, for the table `users` only | `users` exists in the central database too (D-6). A no-tenant read of `users` returns central staff/operator rows, which are central data, and never end users. All other tenant tables fail as in C-8. The guarantee "no tenant context, no tenant data" holds. The literal "fails" does not hold for this one name. |
| C-10 ⚑ | AC-6.7 | Under ADR-0008 the binding is a context value. `db.Outside` on a tenant-bound context keeps the tenant pool. `r.Background` may keep it too (B11). The guaranteed outcome: work started outside the unit without re-entering `tenancy.Run` either runs against tenant A's own database or is refused. It never reaches another tenant's database or central tenant data. A goroutine started with the request context fails after the response, and work started from a context without the binding is refused. The AC-6.7 test asserts exactly this. |
| C-11 ⚑ | AC-17.4 | The foreign session is dropped, so the request becomes a guest request and no tenant B data is read. On the fixture's account route, a guest gets `404`. Real storefront routes (CUS-01) choose between a login redirect and `404`. |
| C-12 | AC-6.2 | Enforced by the Core dispatcher (D-17) and its guard. The JSON encoding of `tenancy.ID` is a backstop (D-10, B22). |
| C-13 | AC-2.4, AC-15.3, AC-23.3 | Unknown, pending, provisioning or purged tenant → `404` (`state-machines.md` §1.1). Known tenant whose database row is missing, not `ready`, unreachable or behind → neutral `503`. `Run` returns `ErrUnknownTenant` or `ErrNoTenantDatabase` respectively. |
| C-14 | AC-3.6 | The `422` message is the framework's `model.Exists` message ("The selected parent id is invalid."). It is identical for another tenant's ID and an ID that exists nowhere. |
| C-15 ⚑ | §7 budget ("one extra database round trip per unit of work") | Establishing the context costs at most one central round trip: tenant + membership in one query, zero when cached. The request transaction's `BEGIN`/`COMMIT` on the tenant pool is the cost of AC-3.7. It is counted separately and measured by the ADR-0006 load test. Tech lead to confirm. |
| C-16 | AC-24.4 | "Only tenant A is migrated": the runner skips tenants recorded `current` at the newest version, so B's database receives no statement. |
| C-17 | AC-21.8 | "The local seed" = `tenants:demo`, run by `scripts/setup.sh` (D-15) |

## 8. Test plan (AC → test)

**Conventions**
- Feature tests use `tests.New(t, fixture.Option)` and `tenancytest`. Two tenants A and B are always in two separate tenant test databases.
- "tx" = per-tenant transaction mode; "committed" = D-12.
- Roles tests run only in the roles suite (C-1).
- Every test name below is a Go function in the named file.

### US-1, US-2, US-4, US-23 — context and fail closed (`tests/feature/tenancy_context_test.go`, tx)

| AC | Test | Kind |
|---|---|---|
| AC-1.1 | `TestRecordsCreatedInATenantAreStoredOnlyInItsDatabase` (create in A; count in A = 1, in B = 0, `schema.HasTable` false in central) | feature |
| AC-1.4 | `TestCurrentTenantIsTheTenantOfTheUnit` | feature |
| AC-1.5 | `TestNoTenantContextAnswersNone` (also asserts `None` ≠ every tenant ID, house included) | feature |
| AC-1.6 | `TestEnteringAnotherTenantInsideAUnitFails` (`ErrTenantSwitch`; B's probe count unchanged). The dispatch variant is under AC-6.2. | feature |
| AC-2.1 | `TestReadingATenantTableWithoutATenantIsRefused` (`IsMissingTenant`, zero rows) | feature |
| AC-2.2 | `TestWritingATenantTableWithoutATenantIsRefused` (A and B counts unchanged) | feature |
| AC-2.3 | `TestUpdatingOrDeletingByIDWithoutATenantIsRefused` | feature |
| AC-2.5 | `TestPlatformCodeReadsTheRegistryWithoutATenant` | feature |
| AC-4.1 | `TestRawReadsInTenantBSeeNoneOfTenantAsRows` (model, builder and raw `select`) | feature |
| AC-4.2 | `TestRawWritesInTenantBLandOnlyInTenantB` | feature |
| AC-4.3 | `TestRawUpdateOrDeleteByTenantAsIDLeavesTenantAUnchanged` (same IDs in both databases) | feature |
| AC-4.7 | `TestRawStatementWithoutATenantFails` | feature |
| AC-23.1 | `TestEachTenantReadsAndWritesOnlyItsOwnDatabase` (asserts `current_database()` per unit = registry database) | feature |
| AC-23.8 | `TestCentralTablesAreNotReachableThroughTheTenantBinding` (`core_tenants` through a tenant context → undefined table). Roles variant: `tests/roles` `TestTenantRoleCannotConnectToCentral`. | feature + roles |
| AC-23.9 | `TestCurrentReturnsOnlyTheContextsTenant` (in A's context → A; the signature takes no ID) | feature |

### US-3, US-5, US-23, US-24 — requests (`tests/feature/tenancy_requests_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-2.4 | `TestTenantScopedRouteWithoutATenantAnswers404` (unknown slug; pending and purged tenants) | feature |
| AC-3.1 | `TestShowingAnotherTenantsRecordAnswers404` | feature |
| AC-3.2 | `TestUpdatingAnotherTenantsRecordAnswers404AndChangesNothing` | feature |
| AC-3.3 | `TestDeletingAnotherTenantsRecordAnswers404AndKeepsIt` | feature |
| AC-3.4 | `TestIndexListsOnlyTheCurrentTenantsRecords` (items and `total`) | feature |
| AC-3.5 | `TestAnotherTenantsIDAndAMissingIDGetTheSameResponse` (status and body equal, `APP_DEBUG=false`) | feature |
| AC-3.6 | `TestReferencingAnotherTenantsRecordFailsValidation` (422, nothing stored) | feature |
| AC-3.7 | `TestARequestThatEndsWithAServerErrorStoresNothing` (committed) | feature |
| AC-5.1 | `TestTheSameSlugIsAcceptedInAnotherTenant` | feature |
| AC-5.2 | `TestADuplicateSlugInTheSameTenantIsAValidationError` | feature |
| AC-23.3 | `TestATenantWithoutADatabaseGetsTheNeutralError` (`503`, same body for two such tenants; no other database touched) | feature |
| AC-23.5 | `TestAnUnreachableTenantDatabaseGetsTheNeutralErrorWhileOthersWork` (committed; registry points at a missing database) | feature |
| AC-24.5 | `TestATenantBehindTheRequiredSchemaGetsTheNeutralError` (current tenant 200, behind tenant 503, nothing written) | feature |

### US-5, US-14 — concurrency and pooling (`tests/feature/tenancy_concurrency_test.go`, committed, `TENANT_DB_MAX_CONNECTIONS=1`)

| AC | Test | Kind |
|---|---|---|
| AC-5.3 | `TestConcurrentDuplicateSlugsStoreExactlyOne` (two concurrent POSTs; one 201, one 422; count 1) | feature |
| AC-14.1 | `TestThousandInterleavedUnitsNeverReadAcrossTenants` (A, B, C; 1,000 units; marker per tenant; run with `-race`) | feature |
| AC-14.2 | `TestAUnitWithoutATenantAfterATenantUnitIsRefused` | feature |
| AC-14.3 | `TestAFailedUnitDoesNotLeakIntoTheNextTenantsUnit` | feature |

### US-6 — background work (`tests/feature/tenancy_jobs_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-6.1 | `TestATenantJobSeesOnlyItsTenantsData` (`client.Attempt`; same probe IDs in A and B) | job |
| AC-6.2 | `TestDispatchingATenantJobWithoutATenantFails` (`queuetest.New`: `tenancy.Dispatch` and `tenancy.Bulk` with a `None` job → `ErrNoTenant`, `AssertNothingPushed`; `workflowtest.New`: `tenancy.StartWorkflow` with `None` → `AssertNothingStarted`). `TestDispatchingForAnotherTenantInsideAUnitFails` (`ErrTenantSwitch`, nothing pushed). `TestTheIDEncodingRefusesNone` (backstop, B22). Guard: `dispatch_test.go` (§9). | feature + guard |
| AC-6.3 | `TestATenantJobWithoutATenantFailsWithoutRunning`: a raw payload with `TenantID` 0 in `jobs`, `laraveltest.Queue("database")`, `queue:work --stop-when-empty`; failed with "no tenant"; `Handle` marker not written. Plus a unit test of `tenancy.Job(None)`. | job |
| AC-6.4 | `TestAQueuedListenerSeesOnlyItsTenantsData` | job |
| AC-6.5 | `TestEveryWorkflowStepRunsInItsTenantIncludingAfterAWait` (`workflowtest.Start`, `Resume`). `TestStartWorkflowOnceKeysIncludeTheTenant` (the same key for A and B starts two runs). | job |
| AC-6.7 | `TestBackgroundWorkWithoutReEnteringNeverReachesAnotherDatabase` (C-10: `r.Background`, `db.Outside`, a goroutine with `r` after the response, a context without the binding) | feature |
| AC-23.6 | `TestAJobForAnUnreachableTenantFailsWithTheReasonWhileOthersRun` (`AssertFailedWith(tenancy.ErrUnavailable)`, B's job `AssertSucceeded`) | job |

### US-7 — schedules and commands (`tests/feature/tenancy_schedule_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-7.1 | `TestAPerTenantTaskRunsOnceForEachEligibleTenant` (`queuetest`: two pushes with A's and B's IDs; each `Attempt` touches only its own tenant) | feature |
| AC-7.2 | `TestAFailingTenantDoesNotStopTheOthers` (A unreachable; B done; returned error names A's ID) | feature |
| AC-7.3 | `TestSuspendedTenantsAreSkippedUnlessIncluded` | feature |
| AC-7.4 | `TestAPlatformTaskCannotReadTenantTables` | feature |
| AC-7.5 | `TestATenantCommandWithoutATenantExitsNonZero` (`client.Command("fixture:probes-touch")` → exit 1, message, no change) | feature |
| AC-7.6 | `TestATenantCommandChangesOnlyTheNamedTenant` | feature |

### US-15, US-16 — status and house tenant (`tests/feature/tenancy_status_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-15.1 | `TestASuspendedTenantsRowsStayInvisibleToOthers` | feature |
| AC-15.2 | `TestACancelledTenantsRowsStayInvisibleToOthers` | feature |
| AC-15.3 | `TestAPurgedTenantCannotBeEntered` (`ErrUnknownTenant`; request 404; B sees zero) | feature |
| AC-15.4 | `TestAStatusChangeDoesNotTouchTenantData` (row snapshots before and after) | feature |
| AC-16.1 | `TestTheHouseTenantIsIsolatedBothWays` (`AssertIsolated` with `Between(house, a)`) | feature |
| AC-16.2 | `TestHouseTenantRowsAreRefusedWithoutATenant` | feature |
| AC-16.3 | `tests/architecture/houseflag_test.go` `TestModulesDoNotReadTheHouseFlag` (plus a fixture directory case that must fail and name the file) | guard |

### US-17 — identity (`tests/feature/tenancy_identity_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-17.1 | `TestTheSameEndUserEmailMakesTwoAccountsInTwoTenants` | feature |
| AC-17.2 | `TestADuplicateEndUserEmailInOneTenantIsRefused` | feature |
| AC-17.3 | `TestEndUserLookupByEmailReturnsOnlyTheTenantsAccount` | feature |
| AC-17.4 | `TestAnEndUserOfTenantAIsUnknownInTenantB` (real session login on A's host, then B's host where an end user with the same ID exists → guest, 404, B's user not loaded; B1) | feature |
| AC-17.5 | `TestStaffWithoutAMembershipGet404` | feature |
| AC-17.6 | `TestStaffWithTwoMembershipsSeeEachTenantSeparately` | feature |
| AC-17.7 | `TestInvitedOrDeactivatedMembershipsGet404` | feature |
| AC-17.8 | `TestADuplicateStaffEmailIsRefused` | feature |
| AC-17.9 | `TestStaffAndEndUserWithTheSameEmailStayDistinct` (lookups in both databases; realm swap both ways logs out) | feature |
| AC-17.10 | `TestOperatorsGet404InEveryTenant` | feature |

### US-18, US-20, US-23 — guards (`tests/architecture/`)

| AC | Test | Kind |
|---|---|---|
| AC-18.1 | `migrationsets_test.go` `TestEveryMigrationIsInExactlyOneSet` (fixture case: an unregistered migration func → fails naming it) | guard |
| AC-18.5 | `schema_test.go` `TestEveryCentralTableHasAReason` (fixture: a missing or empty reason → fails naming the table) | guard |
| AC-18.6 | `migrationsets_test.go` `TestNoMigrationIsInBothSetsOrCrossesDatabases` (both lists; a central migration that creates a module-prefixed or tenant-set table; a tenant migration file under the central directory; name format) | guard |
| AC-18.7 | `schema_test.go` `TestCentralAndTenantSchemasDoNotOverlap` (central test DB vs tenant test DB through `schema.Tables`; only `DualHomed` shared; no tenant table has `tenant_id`) | guard |
| AC-20.1 | `coverage_test.go` `TestEveryTenantTableIsCoveredByAnIsolationTest` (fixture: an uncovered table → fails naming it) | guard |
| AC-20.2 | `coverage_test.go` same test on the real tree passes: tenant `users` is covered by `tests/feature/tenancy_identity_test.go` `TestTenantUsersAreIsolated` (database-only form) | guard |
| AC-20.3 | `gate_test.go` `TestTheQualityGateRunsTheIsolationChecks` (parses `scripts/verify.sh` and `.github/workflows/ci.yml`: the guard step, the roles step and job, `go test ./...`). Evidence at QA: the verify output lists each step. | guard |
| AC-23.7 | `centralaccess_test.go` `TestModulesDoNotAddressTheCentralDatabase` (`db.Open`, `db.Connection(`, `"central"`, `tenancy.Central`, central models; fixture case names the file) | guard |
| AC-6.6 | `jobs_test.go` `TestEveryJobTypeIsTenantScopedOrAllowListed` (`TenantID tenancy.ID` + `tenancy.Job` in `Middleware`, no `queue:"model"` field; otherwise an allow-list entry with a reason; fixture case names the type) | guard |

### US-19, US-21, US-23 — test tooling (`tests/feature/tenancytest_test.go`, `tests/feature/tenants_demo_test.go`)

| AC | Test | Kind |
|---|---|---|
| AC-4.6 | `TestTheSelfCheckFailsWhenTwoTenantsShareADatabase` and `TestTheSelfCheckFailsWhenATenantDatabaseHasCentralTables` (recorder `testing.TB`). Roles variant: `tests/roles` `TestTheSelfCheckProvesRoleRefusal`. | feature + roles |
| AC-19.1 | `TestAssertIsolatedPassesForAnIsolatedResource` (probes, all checks) | feature |
| AC-19.2 | `TestAssertIsolatedNamesTheLeakingAction` (leaky route; the failure message names `Show`) | feature |
| AC-19.3 | `TestAssertIsolatedNamesBothTenantsWhenTheyShareADatabase` (broken `Source`) | feature |
| AC-19.4 | `TestAssertIsolatedDatabaseOnlyForm` (passes for `users`; fails on an injected cross-write) | feature |
| AC-21.1 | `TestNewTenantCreatesAnActiveRegistryEntry` | feature |
| AC-21.2 | `TestTwoTenantsHaveDifferentIDsAndSlugs` | feature |
| AC-21.3 | `TestNewTenantCanBeTheHouseTenant` | feature |
| AC-21.4 | `TestTestTenantCreationRefusesProduction` (`tenancytest.NewTenant` and `tenants:demo` with `APP_ENV=production` → error; no registry row, no new database) | feature |
| AC-21.5 | `TestNoTenantCreatedForTestsEqualsNone` | feature |
| AC-21.6 | `TestANewTenantHasAnEmptyDatabaseAtTheCurrentSchema` | feature |
| AC-21.7 | `TestTwoTenantsPointToTwoDatabases` (registry rows and `current_database()` differ) | feature |
| AC-21.8 | `TestTheDemoCommandIsIdempotent` (`tenants_demo_test.go`; real databases dropped at cleanup) | feature |
| AC-23.2 | `TestAssertIsolatedRunsBothDirections` | feature |

### US-24 — rollout (`tests/feature/tenants_migrate_test.go`, scratch databases)

| AC | Test | Kind |
|---|---|---|
| AC-24.1 | `TestRolloutBringsActiveAndSuspendedTenantsToTheNewVersion` (central unchanged: same `migrations` rows before and after) | feature |
| AC-24.2 | `TestAFailingTenantDoesNotStopTheRollout` (exit 1; report names A and the migration; A at n with no table from n+1; B at n+1) | feature |
| AC-24.3 | `TestMigrateStatusListsEveryTenantWithItsVersion` | feature |
| AC-24.4 | `TestRerunMigratesOnlyFailedTenantsAndIsThenANoOp` | feature |

### Role-refusal suite (`tests/roles/roles_test.go`, build tag `roles`; C-1)

| AC | Test |
|---|---|
| AC-4.4 | `TestTenantRoleCannotUseAnotherTenantsDatabase` (A's role → B's database refused; B unchanged) and `TestTenantRoleWorksOnItsOwnDatabase` |
| AC-4.8 | `TestTenantRoleCannotConnectToCentral` |
| AC-4.6 | `TestTheSelfCheckProvesRoleRefusal` |
| AC-4.1 to 4.3, 23.1 | `TestIsolationHoldsWithRealRoles` (the same assertions as the feature tests, through the real `Registry` with `derived:v1`) |

**Every non-withdrawn AC of F-001a is mapped (91 ACs).** Withdrawn ACs (1.2, 1.3, 4.5, 5.4, 18.2, 18.3, 18.4, 23.4) are not tested. AC-8.x to AC-13.x and AC-22.x belong to F-001b.

**Non-functional checks (§7 of the requirements)**, in `tenancy/pools/pools_bench_test.go` and `tests/feature/tenancytest_bench_test.go`:

| Target | Check |
|---|---|
| Warm `Run` ≤ 2 ms p95 | `BenchmarkRunWarm` |
| First open ≤ 100 ms p95 | `BenchmarkRunCold` |
| Test tenant ≤ 1 s p95 | `BenchmarkNewTenant` |
| Rollout of 200 tenants ≤ 10 min | Smoke: `tenants:migrate` over 20 scratch databases at concurrency 8, timed and extrapolated. The real measurement is the ADR-0006 load test before the first paying tenant. |

The results are recorded in `implementation.md`. They are not gate failures, because CI timing is noisy.

## 9. Architecture tests (`tests/architecture/`, in `go test ./...`)

The package is a standard Go test package. It uses `go/parser`, `go/ast` and `go list -json` for static checks (ADR-0005 §8), plus `tests.New` and `tenancytest` for the two database checks. Each guard has a fixture-directory case that must fail and name the offender.

| File | Guard | Fails when |
|---|---|---|
| `migrationsets_test.go` | Migration sets (AC-18.1, AC-18.6) | <ul><li>A migration func under `database/migrations/**` or `modules/*/internal/migrations` is in no list.</li><li>A name is in both `laravel.Migrations(bootstrap.Options())` (go doc `laravel.Migrations`) and `bootstrap.TenantMigrations()`.</li><li>A tenant migration file sits in the central directory, or the reverse.</li><li>A tenant name does not match the timestamp format.</li><li>`tenant.Required` is not a name in the set.</li></ul> |
| `schema_test.go` | Schema comparison (AC-18.5, AC-18.7) | <ul><li>A table in the central test database (`schema.Tables`, `schema.md#inspecting-the-schema`) is missing from `CentralTables` or has an empty reason.</li><li>A tenant-set table exists in central, or a central table in a tenant test database (except `DualHomed`). The message names the table and the database.</li><li>A tenant table has a `tenant_id` column.</li><li>A central migration creates a module-prefixed table.</li></ul> |
| `centralaccess_test.go` | Central access (AC-23.7) | Code under `modules/` calls `db.Open`, `db.Connection`, `tenancy.Central`, mentions the string `"central"` as a connection, or imports central models (`models.Tenant`, `TenantDatabase`, `DBCluster`, `Membership`) |
| `modulemigrations_test.go` | Module migrations (ADR-0008 §9.3) | A module's `Register` calls `app.Migrations` |
| `boundaries_test.go` | Module boundaries (ADR-0005 §8) | A Core package imports `app/modules/...`; a module imports another module's `internal/` or root package |
| `houseflag_test.go` | House flag (AC-16.3) | `is_house` or `IsHouse` appears under `modules/` |
| `dispatch_test.go` | Core dispatcher (AC-6.2, D-17) | <ul><li>Code outside the `tenancy` package and outside `_test.go` files calls `queue.Dispatch`, `queue.Bulk`, `queue.OnQueue`, `queue.From(...).Dispatch`/`Bulk`/`Chain`/`Batch`, `workflow.Start`, `workflow.StartOnce`, `workflow.OnQueue` or `workflow.Attribute(...)`, unless the file is in the guard's reasoned allow-list for platform (control-plane) dispatch. The allow-list is empty in F-001a.</li><li>A tenant job or workflow type does not implement `tenancy.Scoped`.</li></ul>Matching is by selector expression on the imported package path (`go.laravel.com/queue`, `go.laravel.com/workflow`), so an import alias does not escape it. A fixture directory with a direct `queue.Dispatch` must fail and name the file and line. This covers ADR-0009 Action item 12's dispatch bans; its job-option and storage bans wait for COR-29 and F-001b. |
| `jobs_test.go` | Job registry (AC-6.6) | A job type (`jobs.All` values, types with `Handle(context.Context) error` in `jobs/`, `listeners/`, `modules/*/internal/{jobs,listeners}`) is neither tenant-scoped nor in `jobs.PlatformJobs` with a reason, or a tenant job has a `queue:"model"` field |
| `coverage_test.go` | Coverage gate (AC-20.1, AC-20.2) | A table created by the production tenant set (applied to a tenant test database) is not named as `Table` or in `Also` of any `tenancytest.AssertIsolated` call in `_test.go` files. `Table` and `Also` must be string literals (Q-7 assumed: child tables count when named in `Also`). The fixture table is excluded. |
| `gate_test.go` | Gate wiring (AC-20.3) | `scripts/verify.sh` lacks the guard or roles steps, or `ci.yml` lacks `go test ./...` or the `isolation-roles` job |

The self-check (AC-4.6) is not a separate guard. `tenancytest` runs it every time it acquires its database set and on every `NewTenant`:
- every tenant resolves to a different `current_database()`, equal to its registry row;
- no `CentralTables` table exists in a tenant test database;
- no `dblink` or `postgres_fdw` extension is installed;
- in the roles suite only: role refusal.

## 10. Local development and CI

**`scripts/setup.sh`** (T-26):
- needs a local PostgreSQL user with `CREATEDB` and `CREATEROLE` (the default `postgres` superuser works);
- after `go run . migrate --force`, it adds `TENANT_DB_SECRET_V1=<random 32 bytes, base64>` to `.env` when missing;
- it then runs `go run . tenants:demo`.

**`scripts/verify.sh`** (T-31):
- new step `isolation guards`: `go test -count=1 ./tests/architecture/...`, run before the full suite so its name shows in the output (AC-20.3);
- then `go test -count=1 ./...` as today;
- then the step `isolation roles`: `go test -count=1 -tags roles ./tests/roles/...`. It needs the `DATABASE_URL` user to have `CREATEROLE`. `--skip-roles` skips it locally with a loud warning. CI never skips it.

**`.github/workflows/ci.yml`** (T-31):
- the existing `verify` job is unchanged. Its `postgres` superuser covers `RefreshDatabase` and `tenancytest`;
- new job `isolation-roles`, with the same Postgres 16 service:
  1. `psql -f scripts/ci/roles.sql` as superuser. It creates:
     - `app_central` (LOGIN, no `CREATEDB`/`CREATEROLE`);
     - `central_migrator` (owner of database `corevia_roles`);
     - `tenant_migrator`;
     - `tenant_provisioner` (LOGIN `CREATEDB` `CREATEROLE`, not superuser);

     then runs `REVOKE CONNECT ON DATABASE corevia_roles FROM PUBLIC; GRANT CONNECT … TO app_central, central_migrator`;
  2. `go run . migrate --force` as `central_migrator`;
  3. `go test -tags roles ./tests/roles/...` with `DATABASE_URL` set to `app_central`, `TENANT_PROVISIONER_URL`, `TENANT_MIGRATOR_*` and `TENANT_DB_SECRET_V1`.

  The suite builds its app with `laraveltest.New` **without** `RefreshDatabase`, because `app_central` cannot create databases. It creates tenants A and B with `CreateDatabase` as `tenant_provisioner` (partly B7), migrates them as `tenant_migrator`, commits registry rows, and drops everything in `t.Cleanup`.
- Both jobs become required status checks on `main`. Branch protection is an operations step, listed in T-31.

**`.env.example`** gains `TENANT_DB_MAX_CONNECTIONS`, `TENANT_POOLS_MAX`, `TENANT_POOL_IDLE`, `TENANT_REGISTRY_TTL`, `TENANT_DB_SECRET_V1=`, `TENANT_MIGRATOR_USER=`, `TENANT_MIGRATOR_PASSWORD=`, `TENANT_PROVISIONER_URL=` (T-14, T-26).

**Connection budget in tests:**
- each test binary holds: its central copy (10), four tenant test pools (`MaxConnections: 2` each), and in committed mode at most four `Registry` pools (1 to 3 each);
- about 30 connections per package. `go test ./...` runs packages in parallel (default `GOMAXPROCS`), so CI Postgres needs `max_connections` ≥ 200. The service is started with `-c max_connections=300`.

## 11. Verification spikes (ADR-0008 B-items relevant to F-001a)

Each spike is a small test in `tests/spikes/` (D-14), written first, and has one outcome: **primary** or **fallback**. Outcomes and evidence go into `implementation.md`. A spike that needs its fallback is reported to the tech lead before the tasks that depend on it start. **B1 failing twice is escalated to the product owner.**

| Task | Item | Question | Primary if yes | Fallback |
|---|---|---|---|---|
| T-1 | B1 | Does a global middleware prepended with `m.Global.Prepend` (`middleware.md#global-middleware`) that calls `next(r.WithContext(pool.Context(r)))` change the context that `StartSession`, `auth.Session` and the provider's `Find(ctx, id)` receive, so that end users load from the tenant database? Also: does `auth.WithUser(r, nil)` after `auth.Logout` make the rest of the request a guest? | `ResolveHost` + `Realm` as designed | A storefront route middleware after `auth.Session` re-loads the user by ID inside `tenancy.Run` and replaces it with `auth.WithUser`, refusing a mismatch. If that also fails → **escalate to the product owner** (end users would move to central). |
| T-2 | B5 | Does `db.Migrator{DB: openedPool}.Migrate` take the advisory lock, write the database's own `migrations` table, honour `NoTransaction`, stop at the first failure, report `Status` (`Registered=false` for removed names) and call `Starting` before each migration? | Runner and test databases on `db.Migrator` | Generated named connections and `migrate --force --database t_<id>` per tenant (`migrations.md#choosing-a-connection`), with status from `migrate:status --database` |
| T-3 | B9 | Can the test binary create and migrate `<central>_t1..t4` beside `RefreshDatabase`'s copy, find its central database name from `client.Context()`, open each with `StatementSavepoints: true`, `Begin` a transaction, and have requests, `client.Command`, `client.Attempt` and `workflowtest` all reach a replaced `services.From(client.Context()).TenantPools`? Does `db.Outside` on a context bound to that transaction leave it? Can two concurrent client requests run in one test? | `tenancytest` as designed (D-11, D-13) | Committed mode for all tenancy tests, with `TRUNCATE` per test. If `db.Outside` leaves the transaction, `TRUNCATE` on set acquisition and on committed cleanup. If concurrent requests are not possible, AC-5.3 calls the fixture action from two goroutines inside `tenancy.Run`. |
| T-4 | B6 | Can a route-group middleware wrap `next` in `db.Transaction` on the tenant pool and roll back when `res.Status >= 500`, with `inertia.Middleware` (in the web group, outside the route group) still rendering correctly? Does anything query the ended transaction after `next` returns? Does `queue.Dispatch` inside that tenant-pool transaction push only after commit and discard on rollback (§4.4)? | Request transaction (D-7) | Per-action transactions; C-3 applies |
| T-5 | B2 | Confirm that a named `central` connection points at the development database in tests (outside the test transaction), and that `tenancy.Central` (a captured `db.From(ctx)`) works from requests (inside the request transaction's savepoint), sync jobs and commands | D-3 | ADR-0008 B2 fallback: a central `*db.DB` opened in `services.New`, replaced in tests by the client's transaction |
| T-6 | B3 | Do `db.Open` pools need `WithEncrypter(crypt.From(ctx))` for a `crypt.Encrypted` field to round-trip? Is `crypt.From` usable at `Acquire` time? How do we obtain the application's query `Listener` and `Logger` for opened pools? | Wrap at `Acquire` | Always wrap. If the logger is not obtainable, opened pools log no queries, which is noted as a known gap for F-001b. |
| T-7 | B10 | With a tenant-bound request or job, do the `database` session, cache, lock, queue and failed-job stores still write to their own (central) tables? `go doc DB.Within` suggests stores hold their own `*db.DB`. | Nothing to configure | Point each at the central database explicitly (`SESSION_CONNECTION`, `DB_CACHE_CONNECTION`, `DB_QUEUE_CONNECTION`, `DB_QUEUE_FAILED_CONNECTION`) in production, where Redis and Cloud queues are the plan anyway (ADR-0006 §3) |
| T-8 | B11 | Does `r.Background` / `laravel.Background` / `db.Outside` carry the tenant binding? | Either answer is acceptable: it fixes the AC-6.7 test expectation (C-10) | — |
| T-9 | B4 + B22 | B4: when are `queue:"model"` fields reloaded relative to job middleware? B22: does a zero `tenancy.ID` with a failing `MarshalJSON` make `queue.Dispatch` fail with nothing queued, on the queue fake and on the `database` connection? | B4: the ban could be lifted later (not in F-001a). B22: keep the backstop (D-10). | B22: drop the backstop. AC-6.2 rests on the dispatcher (D-17) and its guard, which are built regardless. **B22 no longer blocks any task.** |
| T-10 | B7 (partial) | Can a non-superuser `CREATEDB CREATEROLE` role create the tenant role and database, `REVOKE`/`GRANT CONNECT`, set default privileges for `tenant_migrator`'s objects, and `DROP DATABASE … WITH (FORCE)`? How does `db.FailureOf` classify "permission denied for database" at connect time? | Roles suite as designed | The roles suite's setup SQL runs as superuser in CI. COR-05 decides production provisioning (template copies stay COR-05's B7). |

## 12. Authorization and security

- **Policies:** none. F-001a adds no production route that touches user-owned data. Later features use `tenancy.Scope` (membership: layer 3 of `roles-and-permissions.md` §1) and their own abilities.
- **Risks and mitigations:**
  - *A pool keyed under the wrong tenant (a bug in `Registry`):* each pool authenticates as its tenant's own role, which cannot connect elsewhere (roles suite). `AssertIsolated` checks `current_database()`, and AC-14.1 interleaves 1,000 units on single-connection pools.
  - *ID collisions across databases (sessions, jobs):* the realm marker, the explicit `TenantID` on jobs, and host-only cookies (`SESSION_DOMAIN` empty, ADR-0004 §3). Tests deliberately use equal IDs in A and B.
  - *Credential leaks:* `secret_ref` is never a password. URLs are built in memory, never logged, never wrapped in errors. `SecretRef` has `json:"-"`. Neutral 503 messages. `pools_test.go` asserts that no error message or log line contains the password or URL.
  - *`users` read without a tenant:* returns only central staff/operator rows (C-9). The provider's results are always checked by `Realm` against the binding.
  - *Test-only code in production:* `tenancytest` and its fixture are imported only by `_test.go` files. The boundary guard fails if a non-test package imports `app/tenancy/tenancytest`.
  - *The `local` secret form:* refused when `APP_ENV=production`.
  - *Purged tenants:* `Resolve` refuses on the registry status before any connection, and a dropped role refuses login anyway (ADR-0008 §3.2).

## 13. Task breakdown for the developer

Every task is test-first. Each one ends with `scripts/verify.sh` green and is one commit. Spikes come first. Estimated size: S ≤ ½ day, M ≈ 1 day, L ≈ 2 days.

**Phase 0: spikes (decide primary or fallback; §11)**
- [x] **T-1 (S)**: Spike B1: tenant-bound global middleware before the session; end-user `Find` from the tenant database; guest after a realm mismatch. (AC-17.4 basis)
- [x] **T-2 (S)**: Spike B5: `db.Migrator` on a `db.Open` pool: lock, table, `NoTransaction`, failure stop, `Status`, `Starting`. (AC-24.x basis)
- [x] **T-3 (M)**: Spike B9: extra test databases beside `RefreshDatabase`; `StatementSavepoints`; transaction per tenant; service replacement reaches requests, commands, attempts and workflows; `db.Outside`; concurrent client requests. (AC-21.x basis)
- [x] **T-4 (S)**: Spike B6: request transaction in a route-group middleware with Inertia rendering and rollback on ≥ 500. (AC-3.7 basis)
- [x] **T-5 (S)**: Spike B2: named connection in tests vs the captured central handle. (AC-23.9 basis)
- [x] **T-6 (S)**: Spike B3: encrypter, listener and logger on opened pools.
- [x] **T-7 (S)**: Spike B10: database session, cache, queue and failed-job stores under a tenant-bound context.
- [x] **T-8 (S)**: Spike B11: binding in `r.Background`, `laravel.Background`, `db.Outside`. (fixes the AC-6.7 expectation)
- [x] **T-9 (S)**: Spike B4 and B22: `queue:"model"` reload timing; zero-ID `MarshalJSON` refuses dispatch. (AC-6.2 basis)
- [x] **T-10 (S)**: Spike B7 (partial): non-superuser provisioning SQL and connect-refusal classification. (AC-4.4, AC-4.8 basis)

**Phase 1: data and core**
- [x] **T-11 (M)**: Central registry migrations (§2.3), models (§2.2), factories, `CentralTables` and `DualHomed`, `users.kind`, `models.Users` provider registered in bootstrap. (AC-17.8; prepares AC-18.5)
- [x] **T-12 (S)**: Tenant set package (`tenant.All`, `Required`, tenant `users` migration), `bootstrap.TenantMigrations()`, `services.New` signature and `Services` fields. (AC-17.1 and AC-17.2 basis)
- [x] **T-13 (M)**: `tenancy` core: `ID`, `None`, `MarshalJSON`, context value, `FromContext`, `Run` (nesting rule, captured central, `log.With`), `Current`, `Central`, sentinel errors with `StatusCode`, `IsMissingTenant`, `pools.Source`, `Lease`, `pools.Resolve` with its gates. (AC-1.4, 1.5, 1.6, 2.5, 23.9)
- [x] **T-14 (L)**: `pools.Registry`: lazy open, ping, refcount, TTL row cache, lazy LRU eviction, credentials (`derived`, `local`, `sm` refusal), encrypter; unit tests, including the no-leak assertions; `.env.example`. (AC-23.3 and AC-23.5 mechanisms; AC-14.x basis)
- [x] **T-15 (L)**: `tenancytest` core: database set (create, migrate, rebuild), `NewTenant` and its options (`House`, `WithStatus`, `Unreachable`, `Behind`, `WithoutDatabase`), fake `Source`, `Context`, `Committed`, `ScratchDatabases`, self-check, 4-tenant cap; and the context tests. (AC-21.1–21.3, 21.5–21.7, 4.6, 1.1, 2.1–2.3, 4.1–4.3, 4.7, 23.1, 23.8)

**Phase 2: entry points**
- [x] **T-16 (L)**: Fixture (probes migration, routes, handlers, `NewProbe`), `tenancy.Scope` with the one-query tenant + membership lookup, request transaction, `tenancy.RenderError` in `Options.Errors`; request tests. (AC-2.4, 3.1–3.7, 5.1, 5.2, 23.3, 23.5, 24.5)
- [x] **T-17 (M)**: Identity: `ResolveHost`, `Realm` (in the web group after `auth.Session`), `MarkRealm`, fixture login and `me` routes, staff and end-user helpers; identity tests. (AC-17.1–17.10)
- [x] **T-18 (L)**: Core dispatcher (`Scoped`, `Dispatch`, `Bulk`, `StartWorkflow`, `StartWorkflowOnce`), `tenancy.Job`, fixture job and queued listener, background-work test per C-10, unreachable-database job behaviour. (AC-1.6 dispatch variant, 6.1–6.4, 6.7, 23.6)
- [x] **T-19 (S)**: Fixture workflow with a wait, started through `tenancy.StartWorkflow`; step pattern; tenant-prefixed `StartOnce` keys. (AC-6.5)
- [x] **T-20 (M)**: `tenancy.Each`, `IncludeSuspended`, fixture command `fixture:probes-touch`, schedule fan-out test. (AC-7.1–7.6)
- [x] **T-21 (L)**: `tenancytest.AssertIsolated` (`Resource`, `Between`, database-only form, both directions, `current_database()` check, messages naming the action and the tenants) plus `TestTenantUsersAreIsolated`. (AC-19.1–19.4, 23.2)
- [x] **T-22 (M)**: Concurrency and pooling tests in committed mode with `TENANT_DB_MAX_CONNECTIONS=1`. (AC-5.3, 14.1–14.3)
- [x] **T-23 (S)**: Status-independence and house-tenant tests. (AC-15.1–15.4, 16.1, 16.2)

**Phase 3: rollout and tooling**
- [x] **T-24 (L)**: `tenants:migrate`: targets, worker pool, coordinator bookkeeping, `Starting` capture, report, exit status, cohorts, skip-current rule. (AC-24.1, 24.2, 24.4)
- [x] **T-25 (S)**: `tenants:migrate-status` with exit 3 when behind or failed. (AC-24.3)
- [x] **T-26 (M)**: `tenancy.CreateDatabase`, `EnsureNotProduction`, `tenants:demo`, `scripts/setup.sh` changes, `.env.example`. (AC-21.4, 21.8)

**Phase 4: guards and gate**
- [x] **T-27 (M)**: Migration-set and schema-comparison guards. (AC-18.1, 18.5, 18.6, 18.7)
- [x] **T-28 (M)**: Central-access, house-flag, boundary and module-migration guards, plus the `tenancytest` import ban. (AC-23.7, 16.3)
- [x] **T-29 (M)**: Job registry guard and the empty `jobs.PlatformJobs`; Core dispatcher guard (`dispatch_test.go`) with its empty platform-dispatch allow-list and fixture case. (AC-6.6, 6.2)
- [x] **T-30 (S)**: Coverage gate. (AC-20.1, 20.2)
- [x] **T-31 (M)**: Roles suite (`tests/roles`, `scripts/ci/roles.sql`), `verify.sh` steps, `ci.yml` `isolation-roles` job, Postgres `max_connections`, gate test, and the branch-protection note for operations. (AC-4.4, 4.8, 4.6 roles, 23.8 roles, 20.3)
- [x] **T-32 (S)**: Benchmarks and the rollout smoke test; record results in `implementation.md`. (§7 NFRs)

**Total: 32 tasks** (10 spikes, 22 build tasks). Rough size: 15 S × ½ + 11 M × 1 + 6 L × 2 ≈ 30.5 days, plus a buffer for fallbacks and review rework ≈ **32 to 37 developer-days**. The spikes (T-1 to T-10) take about 5.5 days and decide whether any fallback changes the plan.

## 14. Risks and rollback

| Risk | Likelihood / impact | Mitigation |
|---|---|---|
| B1 fails (end users cannot load from the tenant database before the session) | Low / high | Fallback middleware (§11). Otherwise escalate to the product owner before T-17. |
| B9 is harder than expected (test databases, transactions, service replacement) | Medium / high (every later feature's tests) | Spike first (T-3). Committed-mode fallback. Benchmark `NewTenant` against the 1 s target. |
| B6 fails, so AC-3.7 narrows to per-action transactions | Medium / medium | C-3, plus a review checklist item |
| A tenant job is dispatched around the Core dispatcher (by a direct call the guard misses, such as a function value, or by a queued listener) | Low / medium | AST guard on the package path, the `MarshalJSON` backstop (B22), and `tenancy.Job(None)` failing at execution (AC-6.3) |
| ADR-0009 changes the dispatcher's signature before acceptance | Medium / low | F-001a uses only the signatures ADR-0009 §2.2 names. A change touches only `tenancy/dispatch.go` and the guard, because there are no module call sites yet. |
| Undocumented framework behaviour changes on upgrade (beta) | Medium / high | The behaviour is covered by feature tests (D-14). Re-run spikes on upgrade (ADR-0008 consequences). |
| Connection exhaustion in CI (parallel packages × test pools) | Medium / low | Pool sizes in §10, `max_connections=300`, committed mode only where needed |
| Test-data leaks between tests (committed mode, `db.Outside`) | Medium / medium | `TRUNCATE` on cleanup and on set acquisition. The self-check fails on unexpected rows at acquisition. |
| Dual-homed `users` drifts (columns differ) | Low / high | Rule D-6, plus a schema guard sub-check: identical columns for the `DualHomed` tables |
| In-process registry TTL delays suspension and schema-gate effects by up to 30 s | Certain / low in F-001a | D-4. COR-08 and COR-05 add invalidation. |
| Pool registry bug causes connection growth | Low / medium | Cap, refcount tests, lazy eviction tests, ADR-0006 load test before the first paying tenant |

**Rollback.**
- F-001a is additive. The central migrations only add tables and columns with defaults, and swap a unique index for a narrower-or-equal one.
- No production tenant databases exist before COR-05, and no production route uses the new middleware. The production effect is limited to the central migrations, the `Realm` middleware and the `Users` provider.
- Rolling back means redeploying the previous binary. The new tables and columns stay unused (forward-only migrations, `migrations.md`).
- The `Realm` middleware is the only behaviour change on existing routes. It treats a missing marker as `central` (D-8), so existing staff sessions keep working.

## 15. Open questions for G2

| # | Question | For |
|---|---|---|
| OQ-1 | Approve D-3 (`tenancy.Central` captured handle, no named `central` connection). It amends ADR-0008 §3.4 and the guard wording. An ADR amendment is needed, which this stage could not write (no edits to `docs/architecture/` while ADR-0009 is in progress). | Tech lead Approved by the product owner, 2026-12-03. |
| OQ-2 | Approve D-6 (dual-homed `users`, identical columns) and C-9. `domain-model.md` §3.2 should record the rule. | Tech lead, then the product owner for C-9 Approved by the product owner, 2026-12-03. |
| OQ-3 | Approve C-3, C-8, C-10, C-11 and C-15, which narrow the wording of AC-3.7 (only if B6 fails), AC-2.x, AC-6.7, AC-17.4 and the round-trip budget | Product owner (C-3, C-8, C-10, C-11), tech lead (C-15) Approved by the product owner, 2026-12-03. |
| OQ-4 | Approve the new central tables (BR-14) and the empty platform-job allow-list | Tech lead |
| OQ-5 | Make `isolation-roles` a required check, and require `CREATEROLE` for local `verify.sh` (with `--skip-roles` as the escape hatch) | Tech lead |
| OQ-6 | ADR candidates for after ADR-0009: D-3, D-6, D-8 (realm default), D-10 (`tenancy.ID` encoding backstop), D-11 (tenant test database set) | Tech lead |
| OQ-7 | Approve D-17 (Core dispatcher from ADR-0009 §2.2, without limits) and its guard. **This was added after the G2 approval recorded in §16**, at the coordinator's request, and it adds scope to F-001a (about 1.5 days). ADR-0009 has since been accepted (2026-12-03). D-17 does not depend on its acceptance, but if ADR-0009 changes the dispatcher's signatures, `tenancy/dispatch.go` follows. | Tech lead (re-approval of this change) Approved by the product owner, 2026-12-03. |

## 16. Approval
- [x] Approved by the product owner on 2026-12-03 (G2), together with OQ-1 (D-3), OQ-2 (D-6, C-9) and OQ-3 (the clarifications C-3, C-8, C-10, C-11, C-15). OQ-4 to OQ-6 stay with the tech lead.
