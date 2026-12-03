# ADR-0008: Central database and one database per tenant

- Status: accepted
- Date: 2026-12-03
- Deciders: product owner
- Approval: decided by the product owner on 2026-12-03 (Q-10 in F-001). The pool + RLS default and the hybrid were explicitly rejected. This ADR records the decision and its technical design. It does not re-open the choice.
- Supersedes: the data-placement parts of ADR-0004 (§1 pool by default, §2 RLS, §4 silo as the exception, and the parts of §5, "Testing isolation", "Risks", the developer checklist and the verification items that depend on them). See the note at the top of ADR-0004 for the exact list.
- Amends: ADR-0005 (§3, §4, §6, §7, §9), ADR-0006 (§1, §3, §4, §7, §8, §9, §10), ADR-0007 (§1, §2, §4, §5.1).
- Related: F-001 (tenant isolation), COR-05 (provisioning), COR-15 (export), COR-16 (purge), COR-23 (dedicated database placement), COR-27 (tenant schema rollout). Companion documents: `domain-model.md`, `roles-and-permissions.md`, `state-machines.md`.
- **Amendment of 2026-12-03 (F-001 architecture D-3, approved by the product owner at F-001a G2): central access through `tenancy.Central(ctx)`, no named `central` connection.** §3.2, §3.4, §7.1, §9.3, §11, B2 and B10 below are updated in place; the original text is kept in the §3.4 history note. Reason: a named connection opens the URL from configuration, so in tests it would point at the development database, outside `RefreshDatabase`'s test copy and transaction. Every test that reads central data from tenant code would then read the wrong database and leak writes past the rollback.
- **Amended by [ADR-0009](0009-per-tenant-workers-queues-and-storage.md) (accepted 2026-12-03; first recorded here as a proposed extension the same day). This note is authoritative where the sections below differ:**
  - §2.3: tenant jobs and workflow starts go through the Core dispatcher (`tenancy.Dispatch`, `tenancy.StartWorkflow`), and the `tenancy.Job` middleware also applies the tenant's infrastructure profile (breaker, rate limit, concurrency slot, timeout) before `tenancy.Run`. An unreachable tenant database opens that tenant's `database` breaker, so its jobs stop taking slots and connections (ADR-0009 §2.4).
  - §1.1 and §4: `failed_jobs` stays in the central database (the default connection, B10); a central index, `core_failed_jobs`, keyed by job ID, records the tenant of each failure without reading payloads (ADR-0009 §2.7). The tenant's infrastructure profile lives in central tables (`core_plan_infra`, `core_tenant_infra`, ADR-0009 §1.1).
  - §4 and §6.3: storage paths stay `tenants/{id}/...` in every location, shared or dedicated; the bucket comes from the tenant's storage location (`core_storage_locations`), resolved by the Core files service. Purge deletes the prefix in the current location (and the previous one during a move) plus `incoming/tenants/{id}/` (ADR-0009 §3.1, §3.4).
  - §2.2 and §7.1: worker concurrency per tenant is bounded globally by slots, which bounds each tenant database's worker connections (ADR-0009 §2.6).

## Context

ADR-0004 chose a shared pool database with `tenant_id` on every row and Row-Level Security, plus optional silo databases for enterprise tenants. On 2026-12-03 the product owner replaced that with **one central database plus one database per tenant, from day one**, for every tenant.

The product owner's rationale:
- **Clear isolation from the start.** A tenant's data is physically in its own database. A forgotten filter cannot return another tenant's rows, because those rows are not in the database the query runs on.
- **A simple mental model.** "One tenant, one database" is easy to explain to customers, auditors, and to the AI agents that write most of the code. There is no `tenant_id` discipline to remember on every table, index and unique constraint.
- **Easy per-tenant backup, restore and delete.** Each is a database-level operation (dump, restore, `DROP DATABASE`) rather than a table walk by `tenant_id`.

The product owner accepted the costs listed under "Risks", including that moving back to a pooled layout later would need a schema change (adding `tenant_id` everywhere).

Forces and constraints:
- The stack is Laravel Go v0.1.1 (beta) and PostgreSQL (ADR-0001). The framework has no tenancy feature. It does document **opening databases at runtime**: `db.Open(db.Config{URL, MaxConnections, ...}, postgres.Driver)` returns a `*db.DB` pool, `conn.Context(ctx)` binds models, the query builder, raw SQL and transactions to it, pools are lazy, should be kept "in a map that one of your services keeps behind a mutex", and are released with `Close` (`database.md#opening-databases-at-runtime`).
- Scale target (F-001 §7, Q-12, assumption): **200 tenant databases per deployment, up to 50 active at the same time**. The self-service wave (SIGN-*) may push the count into the thousands later.
- Everything else in ADR-0004 stays valid: tenant resolution (§3), context propagation, per-tenant rate limits, the 404-not-403 rule and the cross-tenant tests.

## Decision

### 1. Two kinds of database

```
                         ┌──────────────────── CENTRAL DATABASE (default connection) ───────────────────┐
  admin. / app. / www.   │ registry: core_tenants, core_tenant_databases, core_db_clusters,             │
  host resolution  ────▶ │   core_tenant_domains · plans, entitlements · users (operators, staff)       │
  memberships, billing   │   core_memberships · billing · platform audit · core_tenant_usage · signups  │
                         │   per-tenant migration state · framework tables (sessions, cache, jobs,      │
                         │   failed_jobs, job_batches, workflow_*, features, migrations)                │
                         └──────────────────────────────────────┬───────────────────────────────────────┘
                                                                │ registry row → cluster + database + secret ref
              ┌─────────────────────────────┬───────────────────┴──────────┬───────────────────────────┐
              ▼                             ▼                              ▼                           ▼
   ┌─ tenant DB t_101 (house) ─┐ ┌─ tenant DB t_102 ──────────┐ ┌─ tenant DB t_103 ──────────┐   … one per tenant,
   │ users (end users only)     │ │ same tenant schema         │ │ same tenant schema         │   spread over one or
   │ core_contacts, timeline,   │ │ no tenant_id columns       │ │ role t_103_app: CONNECT    │   more Postgres clusters
   │ files, settings, audit …   │ │                            │ │ on t_103 only              │   (core_db_clusters)
   │ commerce_*, cms_*,         │ │                            │ │                            │
   │ learning_*, assessment_*   │ │                            │ │                            │
   └────────────────────────────┘ └────────────────────────────┘ └────────────────────────────┘
```

- **The central database** is the application's default connection (`DATABASE_URL`). It holds the control plane and platform-level data. It holds **no tenant business data and no end-user accounts**.
- **Each tenant has its own tenant database.** It holds all of that tenant's data: every module's tables, the tenant's customer and learner accounts (D17: one account per tenant), Contacts, the timeline and the tenant audit log.
- **Tenant databases have no `tenant_id` columns.** The tenant is known only through the central registry, which the application uses to choose the database for each request, job, workflow step and command.
- Module table prefixes (`commerce_*`, `cms_*`, …, ADR-0005 §4) apply inside each tenant database. Core tables keep the `core_` prefix in both kinds of database.

#### 1.1 Placement of every Core entity

Module entities (Commerce, CMS, Learning, Assessment, and later CRM, TMS, Ticketing) are **all** in the tenant database. Core entities from `domain-model.md`:

| Entity (table) | Database | Why |
|---|---|---|
| Tenant (`core_tenants`) | Central | The registry. Read before any tenant context exists. |
| Tenant database (`core_tenant_databases`) — new | Central | Where the tenant's database lives, its schema version and its status (§2.1) |
| Database cluster (`core_db_clusters`) — new | Central | The Postgres clusters that hold tenant databases (§7.3) |
| Tenant migration run (`core_tenant_migration_runs`) — new | Central | Per-tenant migration history for the rollout runner (§5) |
| Tenant status history (`core_tenant_status_history`) | Central | Control plane |
| Tenant domain (`core_tenant_domains`) | Central | Host resolution, before a tenant context exists |
| Plan, plan entitlement (`core_plans`, `core_plan_modules`) | Central | Platform catalogue |
| Tenant entitlement (`core_tenant_modules`) | Central | Written by operators and billing. Read by `RequireModule` before module code runs. |
| Usage meter (`core_tenant_usage`) | Central | The only cross-tenant read path (§8) |
| Impersonation grant (`core_impersonation_grants`) | Central | Control plane (ADR-0007 §4(b)) |
| Platform audit (`core_platform_audit`) | Central | Operator actions |
| Reserved slug (`core_reserved_slugs`) | Central | Platform-wide uniqueness |
| Signup (`core_signups`) | Central | Exists before the tenant database (SIGN-02) |
| Subscription, billing event (`core_subscriptions`, `core_billing_events`) | Central | Tenant billing is platform data (ADR-0007 §3) |
| User: operators and staff (`users`, `kind` in `operator`, `staff`) | Central | Platform-level identities (D17). One staff login serves several tenants. |
| Membership (`core_memberships`) | Central | Links a central staff identity to a tenant. Checked before the tenant database is used. |
| Staff invitation (`core_invitations`) | Central | Creates a membership |
| User: end users (`users`, `kind = end_user`) | Tenant | Customers and learners belong to one tenant (D17, Q33(a)) |
| End-user invitation (`core_end_user_invitations`) — split from `core_invitations` | Tenant | Learner invitations (LRN-07a) create a tenant account |
| Contact and its addresses, relationships, consents (`core_contacts`, `core_contact_*`) | Tenant | Tenant customers' personal data |
| Activity timeline (`core_activities`) | Tenant | Tenant data |
| Notification templates, deliveries, preferences (`core_notification_*`) | Tenant | Tenant data |
| File metadata (`core_files`) | Tenant | Tenant data. The objects live under `tenants/{id}/` in shared object storage (§4). |
| Tenant settings (`core_tenant_settings`) and module settings | Tenant | Tenant data |
| Tenant audit log (`core_audit_log`) | Tenant | Tenant data, including impersonation entries |
| API key (`core_api_keys`), webhook endpoint and delivery (`core_webhook_*`) | Tenant | Tenant data. See §3.3 for how an API key finds its tenant. |
| Framework tables (`sessions`, `cache`, `cache_locks`, `jobs`, `failed_jobs`, `job_batches`, `job_batch_jobs`, `workflow_*`, `features`, `migrations`) | Central | Shared infrastructure. Every key written by tenant code carries the tenant (§4). Each tenant database has its own `migrations` table, written by the tenant migration runner (§5). |

Cross-database references are plain IDs, never foreign keys: for example `core_audit_log.impersonation_grant_id` or a tenant table's `author_user_id` that names a central staff user. Tenant code resolves staff names through a Core contract (for example `core.StaffSummaries(ctx, ids)`), never by querying `users` in the tenant database, because that table holds only end users.

### 2. Resolving a tenant's database

#### 2.1 The registry row

`core_tenant_databases` (central, one row per tenant):

| Column | Meaning |
|---|---|
| `tenant_id` | unique, FK `core_tenants` |
| `cluster_id` | FK `core_db_clusters`: host, port, pooler endpoint, read hosts, region |
| `database` | `t_<tenant id>`. Never the slug, which can change. |
| `role` | `t_<tenant id>_app`, the runtime login role |
| `secret_ref` | Where the role's password comes from (below). **Never a password or URL with credentials.** |
| `status` | `creating`, `ready`, `restoring`, `dropping`, `dropped` |
| `schema_version` | Name of the last tenant migration applied |
| `schema_status` | `current`, `behind`, `failed` |
| `schema_error`, `migrated_at`, `created_at`, `updated_at` | Rollout bookkeeping |

**Credentials stay in secrets.** `secret_ref` has one of two forms:
- `derived:v<n>`: the password is `HMAC-SHA256(TENANT_DB_SECRET_V<n>, "tenant-db:" + tenant_id)`. Only the versioned master key is a secret (an environment variable in Phase 1, a secret-manager entry in Phase 2, ADR-0006 §10). Rotation: add `v<n+1>`, re-key roles with `ALTER ROLE ... PASSWORD` in a batch command, then move `secret_ref`. This is the default, because Phase 1 cannot hold hundreds of per-tenant environment variables.
- `sm:<path>`: a per-tenant entry in a secret manager (Phase 2, or for tenants whose contract requires their own credentials).

The URL is built in memory (`postgres://<role>:<password>@<pooler host>/<database>?sslmode=require`) and is never logged, stored or put in an error message.

#### 2.2 The pool registry service

A Core service, `tenancy.Pools`, built in `services.New` and reached with `services.From(ctx)` (`services.md`):

- It keeps a `map[tenantID]*entry` of open `*db.DB` pools behind a `sync.Mutex`, as `database.md#opening-databases-at-runtime` and `services.md#shared-state-and-concurrency` require.
- **Lazy open:** on first use for a tenant it reads the registry row (cached), checks `status = ready`, builds the URL from the secret, and calls `db.Open(db.Config{URL, Name: "tenant", MaxConnections: TENANT_DB_MAX_CONNECTIONS, IdleTimeout, MaxLifetime, Listener, Logger}, postgres.Driver)` (`go doc go.laravel.com/db Config`). `db.Open` does not connect until the first query.
  - `TENANT_DB_MAX_CONNECTIONS` defaults to **3**. Tenant pools are small on purpose (§7).
  - `IdleTimeout` 60 s, so an idle tenant gives its connections back quickly.
  - `Listener` and `Logger` are set explicitly, because the application's `QueryListener` does not apply to pools opened with `db.Open` (`database.md#listening-for-queries`).
  - The pool is wrapped with `WithEncrypter(crypt.From(ctx))` so that `crypt.Encrypted` fields (payment-provider credentials, webhook secrets) work on tenant databases, and with `WithMorphs(...)` when polymorphic relations are used (`go doc go.laravel.com/db DB.WithEncrypter`, `DB.WithMorphs`; verification item B3).
- **Bounded number of open pools:** at most `TENANT_POOLS_MAX` per process (default 100). Each entry has a reference count (units of work in flight) and a last-used time.
- **Eviction:** a background sweep (every 30 s) and the open path evict the least recently used entries whose reference count is zero and that have been idle longer than `TENANT_POOL_IDLE` (default 5 minutes), or when the map is over its cap. Eviction removes the entry under the mutex, then calls `Close` (`go doc go.laravel.com/db DB.Close`) outside it. A pool with work in flight is never closed.
- **Invalidation:** when a tenant is suspended for `legal`, cancelled, purged, restored or moved, Core deletes the cached registry row (cache key `t:{id}:registry`), and every process re-resolves on the next unit of work. A purged or dropped database also refuses logins (§3.2), so a stale pool fails closed.

#### 2.3 `tenancy.Run`, the single way in

```go
// tenancy/tenancy.go (sketch)
func Run(ctx context.Context, tenantID int64, fn func(ctx context.Context) error) error {
	pool, release, err := services.From(ctx).TenantPools.Acquire(ctx, tenantID)
	if err != nil {
		return err // ErrNoTenantDatabase, ErrTenantDatabaseUnavailable, ErrTenantSchemaBehind
	}
	defer release()

	return fn(pool.Context(WithTenant(ctx, tenantID)))
}
```

- `WithTenant` stores the tenant ID behind a package-private key (`context.md#adding-values-of-your-own`) and adds `log.With(ctx, "tenant", id)` so every log line carries it (`context.md#adding-to-the-context`).
- `pool.Context(ctx)` binds models, the query builder, raw SQL and `db.Transaction` to the tenant database (`database.md#opening-databases-at-runtime`, `go doc go.laravel.com/db DB.Context`).
- No transaction is needed to carry a setting any more: ADR-0004's `set_config` and `SET LOCAL ROLE` are gone. The isolation is the database the pool points at.
- **Schema gate (AC-24.5):** `Acquire` refuses with `ErrTenantSchemaBehind` when `schema_version` is older than the binary's `tenantmigrations.Required` (§5.3).

| Entry point | Mechanism |
|---|---|
| Storefront hosts (`{tenant}.<storefront-domain>`, custom domains) | `tenancy.ResolveHost`, a **global** middleware added with `m.Global.Prepend` (`middleware.md#global-middleware`). It looks the host up in `core_tenant_domains` (cached), acquires the pool and calls `next(r.WithContext(pool.Context(...)))` (`context.md#adding-values-of-your-own`). It runs **before** `StartSession` and `auth.Session` (`middleware.md#ordering`), so the end user is loaded from the tenant database (§3.3). Platform hosts (`admin.`, `app.`, `api.`, `ingest.`) pass through untouched; `www.` resolves to the house tenant like any custom domain, and its Core signup routes use only the central database (ADR-0007 §5.5); an unknown host answers `404` (ADR-0004 §3). |
| Back office `app.<domain>/t/{tenant}/...` | `tenancy.Scope`, a route-group middleware. Staff are central, so `auth.Session` has already loaded the staff user from the central database. `tenancy.Scope` checks the `active` membership (central), then acquires the pool and binds it. |
| Public API `api.<domain>` | The API credential names the tenant (§3.3). The request guard binds the pool. |
| Payment webhooks (`Bare` routes with `{tenant}` in the path) | The handler calls `tenancy.Run` for that tenant (`state-machines.md` §3) |
| Control plane `admin.<domain>`, Core signup routes on `www.` | No tenant data. The central database only (signup handlers do not use the house tenant's binding except to read its branding inside `tenancy.Run`). |
| Queued jobs and queued listeners | Each tenant job carries `TenantID int64` and lists `tenancy.Job(j.TenantID)` in `Middleware()`. The middleware calls `tenancy.Run` and passes the bound context to `next(ctx)` (`queues.md#job-middleware`, `queues.md#assigning-middleware-to-jobs`). A job's log values come from its dispatching context (`context.md#adding-to-the-context`), but the database binding does not travel: the explicit `TenantID` is the source of truth. |
| Workflows | The workflow struct carries `TenantID`. Runs are started with `workflow.Attribute("tenant", ...)` (`workflows.md#attributes`). Each `run.Step` / `run.Do` body calls `tenancy.Run` (`workflows.md#steps`). |
| Scheduled tasks | Platform tasks use the central database only. Per-tenant work fans out: an `OnOneRunner` task (`scheduling.md#running-on-one-runner`) dispatches one job per tenant in an eligible status (F-001 BR-11), and each job binds its own tenant. |
| Broadcasts | Unchanged: channel names start with `t.{tenant}.` and broadcast events carry `TenantID` (ADR-0004 §2). |
| `r.Background`, `laravel.Background`, `db.Outside`, goroutines | They re-enter `tenancy.Run` with the explicit tenant ID. Never rely on a context binding surviving into background work (`context.md#background-work`). |
| Console commands | Commands that touch tenant data take `--tenant=<id>` (`console.md#arguments-and-options`) and call `tenancy.Run`, or iterate over tenants and call `tenancy.Run` once per tenant. |

**Request transaction (AC-3.7).** `tenancy.Scope` and `tenancy.ResolveHost` may still wrap `next` in `db.Transaction` on the tenant pool and roll back when `res.Status >= 500` (`middleware.md#middleware-and-responses`). This keeps F-001 AC-3.7 (a request that ends with a server error stores nothing). It is ADR-0004 verification item V1, carried over unchanged (here B6). Each in-flight request then holds one tenant connection, which the budget in §7 counts.

### 3. Fail closed

#### 3.1 No tenant, no tenant tables

- The default connection is the central database, and **no module table and no tenant-database Core table exists there**. A query that runs without a tenant context goes to the central database and fails with "relation does not exist". It never reaches another tenant's rows (F-001 AC-2.1 to AC-2.3, AC-4.7).
- The reverse holds too: the tenant database has no central tables, so tenant code that tries to read `core_tenants` through its tenant binding fails (AC-23.8).
- The guard tests in `tests/architecture` (§9) keep both statements true: the central database must contain no table created by tenant migrations, and a tenant database no table created by central migrations (AC-18.7).
- `tenancy.Run` with an unknown tenant, a tenant without a `ready` database, or an unreachable database returns an error. It never falls back to the default connection or to another tenant (AC-23.3, AC-23.5). Requests get the neutral `503` page (F-001 Q-13), jobs are released for retry and then fail with the reason (AC-23.6).
- Missing-context reads are logged at `warn` with the table name (AC-22.1). The query listener cannot do it, because it sees only successful queries (`database.md#listening-for-queries`). Instead the application's report hook (`errors.md#reporting-errors`) recognises PostgreSQL error `42P01` (undefined table) for a table of the tenant set on the central connection and logs it as a missing tenant context.

#### 3.2 Database roles (defence in depth)

| Role | Can connect to | Privileges | Used by |
|---|---|---|---|
| `app_central` | The central database only | DML on central tables. No `CREATEDB`, no `CREATEROLE`. | The running application's default connection |
| `t_<id>_app` (one per tenant) | **Only `t_<id>`** | DML on the tenant's tables, granted through default privileges | The tenant's pool at runtime |
| `tenant_migrator` | Every tenant database; owner of their objects | DDL | Tenant migration runner and provisioning only (§5, §6). Its credentials are in the deploy and provisioning environment only. |
| `tenant_provisioner` | The cluster's maintenance database | `CREATEDB`, `CREATEROLE` (not superuser) | The provisioning workflow and purge (§6). Held by the `worker-core` role only. |
| `central_migrator` | The central database | DDL | `./app migrate --force` in the deploy step (ADR-0006 §8) |

- Each tenant database has `REVOKE CONNECT ON DATABASE t_<id> FROM PUBLIC` and `GRANT CONNECT ON DATABASE t_<id> TO t_<id>_app`. So even if a bug handed tenant A's work a pool for tenant B's database name, the login would be refused, because A's role cannot connect to B's database (AC-4.4). And because a pool is opened with the role of the tenant it was resolved for, a pool keyed under the wrong tenant still cannot read the other database's rows.
- `t_<id>_app` has no `CONNECT` on the central database (AC-4.8). Tenant work reaches central data only through Core contracts, which use `tenancy.Central(ctx)` (§3.4).
- Production never connects as a superuser.

#### 3.3 Identity across the two kinds of database

- **Staff and operators** are central `users` rows. They sign in on `app.` and `admin.`, where no tenant database is bound when `auth.Session` runs, so the framework's user provider reads the central `users` table.
- **End users** are `users` rows in their tenant database. On a storefront host, `tenancy.ResolveHost` binds the tenant database before `auth.Session` runs, so `models.Users.Find(ctx, id)` and `FindForLogin(ctx, email)` read that tenant's `users` table (`authentication.md#finding-users-yourself`: both receive the context). An end user of tenant A is unknown in tenant B because the row is not in B's database (AC-17.3, AC-17.4).
- User IDs repeat across databases (central user 5 and tenant user 5 are different people). Three controls keep them apart: host-only session cookies (`SESSION_DOMAIN` empty, ADR-0004 §3), the custom provider restricting `kind` to the surface, and a session marker `realm` (`central` or `tenant:<id>`) written at login and checked by a route middleware after `auth.Session`, which logs the session out on a mismatch (B1).
- **API keys:** a key is shown once as `<tenant public id>.<secret>`. The guard reads the tenant public ID, binds that tenant's database, and compares the SHA-256 hash in `core_api_keys` there (`authentication.md#stateless-authentication`). A key for tenant A presented with tenant B's ID simply fails to match.
- ADR-0004's open point about `users` and RLS (domain-model A-2) disappears: there is no shared `users` table that mixes tenants.

#### 3.4 Central data from tenant code

- `tenancy.Run` captures the central `*db.DB` with `db.From(ctx)` (go doc `db.From`) **before** it binds the tenant pool, and carries it in the tenant context. Core contracts that tenant code calls and that need central data (entitlements, usage meters, staff summaries, the current tenant's registry entry) run their queries on `tenancy.Central(ctx)`, which returns the context re-bound to that captured handle (go doc `DB.Context`). In production the handle is the default (central) pool; in tests it is `RefreshDatabase`'s central transaction, so central reads and writes from tenant code stay inside the test.
- There is **no named `central` connection**. A named connection would open the URL from configuration, which in tests is the development database, outside `RefreshDatabase`'s test copy and transaction (F-001 architecture D-3, spike T-5).
- Those contracts read or write data **about the tenant in the context only** (`tenancy.FromContext(ctx)`), never a tenant ID passed by the caller (AC-23.9).
- Module code never calls `tenancy.Central`, `db.Connection` or `db.Open`, and never names a `"central"` connection. A guard test fails on any of them under `modules/` (AC-23.7).
- *History (amended 2026-12-03, F-001 architecture D-3):* this section first defined a named connection `central` with the same URL as `DATABASE_URL` (`database.md#defining-more-connections`), used through `db.Connection(ctx, "central")`, with verification item B2 asking whether it re-targets a tenant-bound context. B2's fallback, a captured central `*db.DB`, became the design.

#### 3.5 How each F-001 guarantee is met in this layout

| F-001 guarantee | How it holds |
|---|---|
| Another tenant's record answers `404` (US-3, BR-4) | Route models load with `model.FromRoute` on the tenant-bound context. The record is not in this database, so the lookup is a not-found, which is `404` (`database.md#transactions`: `*db.NotFoundError` responds `404`). Same status and body as an ID that exists nowhere (AC-3.5). No scope is needed for isolation. |
| References in input (AC-3.6) | `Exists` validation rules run on the tenant-bound context (`validation.md#database-records`), so another tenant's ID fails as "not found". |
| Raw SQL cannot cross tenants (US-4) | Raw SQL runs on the bound pool, whose database holds only this tenant's rows, under a role that cannot connect elsewhere. |
| Uniqueness per tenant (US-5, BR-5) | Ordinary unique constraints in each tenant database (`unique (sku)`). No composite keys with `tenant_id`. Concurrent duplicates are settled by the constraint (AC-5.3). Platform-wide values (slugs, hosts, staff emails) are unique in central tables. |
| Background work (US-6, US-7, BR-7) | Explicit `TenantID` on every job, listener, workflow and command; `tenancy.Job` and `tenancy.Run` bind the pool (§2.3). The job registry guard stays (§9). |
| Shared infrastructure (US-8 to US-13, BR-8) | §4 |
| Pooling (US-14) | Each pool belongs to one tenant database and one tenant role. A connection never changes database, so it cannot carry one tenant's state into another unit of work (AC-14.2, AC-14.3). No session setting exists to leak. |
| Status-independent isolation (US-15) | Isolation is physical. A purged tenant's registry row is a tombstone with no `ready` database, so `tenancy.Run` refuses (AC-15.3). |
| House tenant (US-16) | It has its own database like every tenant (§10). |
| Identity (US-17) | §3.3 |
| Schema guard (US-18), helper (US-19), coverage (US-20) | §9 |
| Test tenants (US-21) | §9.2 |
| Fail-closed visibility (US-22) | §3.1, plus an `error` log naming the tenant and failure kind, without credentials, when `Acquire` fails |
| Every tenant has a database (US-23) | §2, §3.1, §6 |
| Schema rollout (US-24) | §5 |

### 4. What still needs the tenant ID

Uniqueness is per database, so tenant tables need no composite keys. But **record IDs now repeat across tenants**: order 42 exists in many tenant databases. Every shared piece of infrastructure therefore keys by tenant, because an ID alone no longer identifies a record.

| Shared infrastructure | Rule |
|---|---|
| Cache keys and locks | Prefix `t:{tenant}:` (`cache.md`; `CACHE_PREFIX` is per application, not per tenant) |
| Rate-limit keys | `tenant:{id}:...` (`rate-limiting.md`, ADR-0004 §5) |
| File storage paths | `tenants/{id}/...` on the shared disks (`filesystem.md`) |
| Queue payloads (jobs, queued listeners, events) | An explicit `TenantID` field. Never rely on an ID alone. |
| Job uniqueness, debounce keys, `workflow.StartOnce` keys, workflow tokens, idempotency keys sent to providers | Include the tenant: `tenants.<id>.orders.<order>` (`workflows.md#starting-a-run-once`, `workflows.md#waiting-and-resuming`) |
| Broadcast channel names | `t.{tenant}.…` (`broadcasting.md#channels`) |
| Search indexes | One index per tenant when the engine supports it; otherwise a mandatory tenant filter (F-001 US-11, Q-6) |
| Feature flags | `feature.KeyOf("Tenant", id)` scopes (ADR-0005 §7) |
| Logs and traces | `tenant` on every line through `log.With` (`context.md#adding-to-the-context`) and as a span attribute |
| Sessions | Host-only cookies, plus the `realm` marker (§3.3) |

`queue:"model"` fields on tenant jobs are **not allowed** until B4 is verified: the framework re-loads such models when the worker runs, and if that happens before the job middleware binds the tenant pool, the load goes to the central database. Tenant jobs carry plain IDs and load in `Handle`.

### 5. Migrations

#### 5.1 Two migration sets

| Set | Where it lives | Registered | Runs on | Command |
|---|---|---|---|---|
| **Central** | `database/migrations` (`migrations.All`) | `laravel.Options.Migrations` (`migrations.md#registering-migrations`) | The central database | `./app migrate --force` (documented) |
| **Tenant** | `database/migrations/tenant` (Core tenant tables) plus each module's `internal/migrations` | **Not** in `Options.Migrations` and **never** through `app.Migrations` in a module's `Register`. Bootstrap builds `tenantmigrations.All()` by concatenating Core's tenant list and each module's exported list. | Every tenant database | `./app tenants:migrate` (custom, §5.2) |

- Package migrations added with `app.Migrations` run with the application's own on the default database (`migrations.md#package-migrations`). That is why modules must not use it: their tables would be created in the central database. The guard test calls `laravel.Migrations(bootstrap.Options())` (`go doc go.laravel.com Migrations`) and fails if any central migration creates a table with a module prefix or a tenant-only Core table, and if any name appears in both sets (AC-18.1, AC-18.6).
- Names keep the global timestamp order inside each set (ADR-0005).

#### 5.2 The tenant migration runner

**Framework capability (verified with `go doc`, not in the Markdown guides).** `db.Migrator{DB: conn, Migrations: list}.Migrate(ctx)` runs the pending migrations of `list` on any `*db.DB` pool, including one from `db.Open`. It records them in that database's own `migrations` table, takes an advisory lock on PostgreSQL for its duration, stops at the first failure, and keeps earlier migrations applied. `Migrator.Status(ctx)` lists applied and pending migrations. `Migrator.Schema` can load a schema dump into an empty database first. (`go doc go.laravel.com/db Migrator`, `Migrator.Migrate`, `Migrator.Status`, `Migration`.)

The documented `migrate --database <name>` only accepts **configured named connections** (`migrations.md#choosing-a-connection`, `database.md#using-more-than-one-database`), so it cannot target hundreds of runtime databases. The runner is therefore a custom command built on `db.Migrator`. If `db.Migrator` turns out to be unsuitable (B5), the fallback is to generate a named connection per run (`cfg.Database.Connections` built in `configure` from the registry) and shell out to `./app migrate --force --database t_<id>` per tenant.

`tenants:migrate` (`commands/`, `console.md`):
- Options: `--tenant=<id>`, `--cohort=canary|rest|all`, `--concurrency=N` (default 8), `--force`, `--dry-run`.
- It lists target tenants from the central registry: every tenant whose database is `ready` and whose tenant is not purged, plus the per-cluster template databases (§6.2).
- For each tenant, with a bounded worker pool: open a short-lived pool as `tenant_migrator`, run `db.Migrator{DB: pool, Migrations: tenantmigrations.All()}.Migrate(ctx)`, `Close` the pool, then write `schema_version`, `schema_status` and a `core_tenant_migration_runs` row in the central database.
- **Each tenant is independent.** A failure is recorded as `failed` with the error and the failing migration, and the runner continues with the others (F-001 BR-16, AC-24.2). The exit status is non-zero when any tenant failed, and the report names each failed tenant and migration.
- **Resumable and idempotent.** Running it again migrates only tenants that are behind or failed, because `Migrate` skips applied migrations (AC-24.4). A crash mid-run leaves each tenant either at its old version or its new one (each migration is one transaction on PostgreSQL, `migrations.md#migration-structure`). `NoTransaction` migrations must be idempotent (`go doc go.laravel.com/db Migration`).
- **Canary.** `--cohort=canary` migrates the house tenant and the internal test tenants first (`core_tenants.rollout_cohort`).
- `tenants:migrate-status` prints every tenant with its version and `current` / `behind` / `failed` (AC-24.3), from the registry and `Migrator.Status`.

#### 5.3 Expand/contract and N/N-1 tolerance

- Rollout is not atomic across tenants, so during a deploy the old and the new binary both run against tenant databases at schema N-1 and N. Every tenant migration is **expand/contract** (ADR-0006 §8): expand in release R, use in R+1, contract in a later release.
- Each binary declares `tenantmigrations.Required`, the newest tenant migration its code **needs**. It is moved forward by hand, only when code starts to rely on a migration that every tenant already has. `tenancy.Run` refuses a tenant whose `schema_version` is older (`503` neutral page, F-001 AC-24.5). A tenant whose rollout failed is therefore served by tolerant code, or refused, never broken.
- The deploy step refuses to roll out a binary whose `Required` is newer than the oldest `schema_version` among active tenants, unless the operator passes an explicit override.

#### 5.4 Deploy order

1. `./app migrate --force` (central).
2. `./app tenants:migrate --cohort=canary --force`. **A canary failure stops the deploy.**
3. `./app tenants:migrate --cohort=rest --force`. Failures are isolated to their tenants, page on-call, and do not stop the rollout.
4. Traffic shift.
5. Post-deploy check: `./app tenants:migrate-status` shows no `behind`.

Throughput target: 200 tenants with a typical additive migration in under 10 minutes (F-001 §7): at concurrency 8 that is about 20 s per tenant, which is generous for additive DDL. Whether Laravel Cloud's deploy commands allow a step of this length is B8.

### 6. Provisioning, deletion, backup and restore

#### 6.1 `ProvisionTenant` with a durable workflow

`actions.ProvisionTenant` stays the **single entry point** (ADR-0007 §5.1), with its idempotency key. It now does two things:

1. **One central transaction:** the tenant row (or the pending row) moves to `provisioning` with `provisioning_step = creating_database`; the primary domain, entitlements, owner membership or invitation are written; a `core_tenant_databases` row is created with `status = creating`, a cluster chosen (§7.3) and the names `t_<id>` and `t_<id>_app`.
2. It starts the workflow **`ProvisionTenantDatabase{TenantID}`** with `workflow.StartOnce(ctx, "tenants.<id>.provision", ...)` inside that transaction, which returns `StartedOnCommit` and checks the key at commit (`workflows.md#starting-a-run-once`). The workflow runs on the `core` queue (ADR-0007 §1).

Workflow steps (each a `run.Do`, each idempotent, `workflows.md#steps`):

| Step | `provisioning_step` | Work | Idempotency |
|---|---|---|---|
| `create role` | `creating_database` | On the cluster's maintenance database, as `tenant_provisioner`: `CREATE ROLE t_<id>_app LOGIN PASSWORD ...` | Skip when `pg_roles` has it; reset the password to the derived one |
| `create database` | `creating_database` | `CREATE DATABASE t_<id> OWNER tenant_migrator TEMPLATE <cluster template>` (§6.2), outside any transaction (`CREATE DATABASE` cannot run in one; a `db.Exec` on a pool outside `db.Transaction` is not in a transaction, `database.md#transactions`). Then `REVOKE CONNECT ... FROM PUBLIC`, `GRANT CONNECT ... TO t_<id>_app`, default privileges for DML. | Skip when `pg_database` has it |
| `migrate` | `migrating` | `db.Migrator.Migrate` with the tenant set as `tenant_migrator` (brings a template copy up to the current version) | `Migrate` skips applied migrations |
| `seed` | `seeding` | Core tenant defaults (`core_tenant_settings`, …) inside `tenancy.Run` | Upserts keyed by natural keys |
| `ready` | — | Central transaction: `core_tenant_databases.status = ready`, `schema_version` recorded, `provisioning_step` cleared, `core.TenantProvisioned` dispatched. Module listeners seed their own defaults in the tenant database and report `ready_at` (ADR-0007 §1, unchanged). T4/T5 in `state-machines.md` then open the tenant. | CAS on the status |

- Retries: the framework retries a failing step (3 tries by default, configurable with `workflow.Tries` and `workflow.Backoff`, `workflows.md#retries-and-timeouts`). Infrastructure errors use `Tries(5)` with backoff up to 10 minutes.
- **Cleanup on failure:** when a step fails permanently (`workflow.Fatal` or tries exhausted), a final `cleanup` step drops the database and the role **only if `core_tenant_databases.status` is still `creating`** (so a database that ever held data is never dropped by provisioning), and sets `provisioning_step = failed` with the error. The tenant stays in `provisioning` and is not reachable. The operator retries from the console, which starts a new run with the same key once the failed run has released it (`workflows.md#starting-a-run-once`).
- Expected duration: seconds (template copy plus a few pending migrations), against the "coming soon" page of the `provisioning` state.

#### 6.2 Template databases

Each cluster keeps a `tenant_template` database, migrated by `tenants:migrate` like a tenant. `CREATE DATABASE ... TEMPLATE tenant_template` copies it, so a new tenant does not replay every migration. `CREATE DATABASE ... TEMPLATE` needs no other connection to the template, so the runner closes its pool before provisioning copies it. If templates prove awkward on the chosen provider (B7), provisioning creates an empty database and runs `Migrator` with a schema dump (`Migrator.Schema`, `migrations.md#squashing-migrations`).

#### 6.3 Deletion and purge

`PurgeTenant` (R2, COR-16, `state-machines.md` T15) becomes, after the export (COR-15) and the retention period:
1. Mark `core_tenant_databases.status = dropping` and invalidate the registry cache.
2. `ALTER ROLE t_<id>_app NOLOGIN`, then terminate its sessions (`pg_terminate_backend` on the cluster, as `tenant_provisioner`).
3. Delete objects under `tenants/{id}/` on every disk, the tenant's search entries, video assets and cache keys under `t:{id}:`.
4. `DROP DATABASE t_<id> WITH (FORCE)` and `DROP ROLE t_<id>_app`.
5. Keep only the registry tombstone and the deletion record. Backups expire on their own schedule (§6.4), which the deletion record states (Q36).

Each step is a `run.Do` and is safe to repeat (`IF EXISTS`).

#### 6.4 Backup and restore

- **Cluster level:** managed PITR on every cluster (the central cluster and each tenant cluster), as ADR-0006 §9.
- **Per tenant:** a nightly logical dump of each `ready` tenant database (`pg_dump -Fc`) to a private bucket under `backups/tenants/{id}/{date}.dump`, retained 35 days (Q36). It runs outside the application binary (a scheduled job in the operations tooling: a Cloud-adjacent runner in Phase 1, a Kubernetes `CronJob` in Phase 2). Provider per-database snapshots replace it where available.
- **Per-tenant restore:** restore the dump (or a PITR copy of the cluster) into `t_<id>_restore_<ts>`, run `tenants:migrate --tenant=<id>` against it to bring it to the current schema, then switch `core_tenant_databases.database` in one central transaction with the tenant's pool invalidated (`status = restoring` during the switch, which answers the neutral `503`). The old database is kept for 7 days.
- **Per-tenant export (COR-15):** reads the tenant database inside `tenancy.Run`. No table walk by `tenant_id` is needed any more.

### 7. Connections and scale

#### 7.1 Connection budget

Per process:

```
connections(process) = DB_MAX_CONNECTIONS                     (default connection: central; also serves tenancy.Central, §3.4)
                     + open_tenant_pools × TENANT_DB_MAX_CONNECTIONS
open_tenant_pools   ≤ min(TENANT_POOLS_MAX, tenants active on this process)
```

Across the deployment (client side, into the pooler):

```
Σ over roles ( replicas(role) × connections(process of role) )  ≤  PgBouncer max_client_conn
```

Server side, per Postgres cluster (PgBouncer keeps one server pool per database and user pair):

```
central:  pool_size(central) 
+ Σ over tenant databases active in the window ( default_pool_size )   ≤ 0.8 × max_connections(cluster)
```

**Worked example at the F-001 target** (200 tenant databases, 50 active, one cluster), with the ADR-0006 replica counts:
- `web-storefront`: 20 replicas × (10 + 5 + 50 × 3) = 3,300 client connections at worst. In practice far fewer, because each pool holds connections only while queries run and gives them back after `IdleTimeout`.
- Server side with `default_pool_size = 2`, `min_pool_size = 0`, `server_idle_timeout = 60`: 50 × 2 + 40 (central) = 140 server connections, well under a typical `max_connections` of 400 to 500.
- Without a pooler the same load could open thousands of server connections. **PgBouncer is therefore required** in front of every tenant cluster, not optional.

#### 7.2 PgBouncer

- Transaction mode, one PgBouncer (or the provider's pooler) per cluster. Clients connect to the pooler host stored in `core_db_clusters`.
- Per-tenant passwords: `auth_query` with a dedicated `pgbouncer_auth` user, so PgBouncer needs no per-tenant configuration file entry.
- Prepared statements behind transaction mode: ADR-0004 V5 still applies (PgBouncer 1.21+ `max_prepared_statements`, or a driver URL option, `database.md#driver-options`).
- No session-level state is used by the application at all (no `SET`, no GUC), so transaction mode is safe.

#### 7.3 Several clusters: sharding by registry

- `core_db_clusters(name, host, port, pooler_host, pooler_port, read_hosts, region, accepting_new, max_databases, dedicated_tenant_id)`. Provisioning picks an `accepting_new` cluster with the fewest databases.
- Starting proposal: up to **500 tenant databases per cluster**. Postgres handles many databases, but each adds catalog, autovacuum and backup work. Revisit with measurements.
- **Dedicated placement** (COR-23, reworded): an enterprise tenant gets a cluster with `dedicated_tenant_id` set, or a cluster in a given region (data residency, Q31). Moving a tenant between clusters is a dump and restore plus a registry switch (§6.4), in a maintenance window.
- Read replicas per cluster: `read_hosts` feed `db.Config.ReadHosts` for that cluster's pools (`go doc go.laravel.com/db Config`). Reads inside the request transaction still use the primary (`database.md#read-and-write-connections`).

#### 7.4 Hosting

`deployment.md` documents managed Postgres on Laravel Cloud, but nothing about many databases per instance, `CREATEDB`/`CREATEROLE` for the application, per-database roles, or an API for creating databases. This is **B8**. Fallback: keep the central database on Cloud's managed Postgres, and put tenant clusters on a provider-managed PostgreSQL that allows `CREATEDB`/`CREATEROLE` roles and a pooler (for example AWS RDS or Aurora with RDS Proxy or PgBouncer, or another managed Postgres reachable from Cloud over TLS), or self-managed clusters (CloudNativePG) in Phase 2.

### 8. Cross-tenant reporting

- The only cross-tenant read path for product features is the central `core_tenant_usage`, which modules **push** to through the Core metering contract, from their listeners or from per-tenant jobs (ADR-0007 §4(a), unchanged).
- **No fan-out queries for product features.** Nothing in a request or a dashboard opens many tenant pools to aggregate. Operational tools (`tenants:migrate`, backups) are the only code that visits many tenant databases, and they do it one tenant at a time.

### 9. Testing

#### 9.1 What the framework gives

`laraveltest.RefreshDatabase` prepares **the default connection only** (the central database): it derives a numbered copy such as `laravel_test_1` per test binary, builds it from `laravel.Migrations(options)` (central migrations), keeps it between runs, and runs each client in a transaction that rolls back. Uncommitted writes are invisible to other connections (`testing.md#refreshing-the-database`, `go doc go.laravel.com/laraveltest RefreshDatabase`). Nothing in the docs prepares other databases. This is **B9**.

#### 9.2 Tenant databases in tests (design, to verify in F-001)

- `tenancytest` keeps, per test binary, a small set of **tenant test databases** beside the central copy, named after it (`laravel_test_1_t1`, `_t2`, `_t3`, `_t4`). It creates them once and rebuilds them with `db.Migrator` when the tenant migration list changes (compare `Migrator.Status`). They persist between runs, like the central copy.
- `tenancytest.NewTenant(client)` (F-001 US-21) creates the registry rows inside the client's central transaction, points the tenant at the next free tenant test database, opens a transaction on it with `(*db.DB).Begin` and registers `Rollback` with `t.Cleanup` (`database.md#managing-a-transaction-yourself`). The test application's `TenantPools` is replaced (`testing.md#replacing-dependencies`) by one that returns that transaction for the tenant. Application transactions become savepoints inside it.
- So two tenants in one test have two real databases, and each sees only its own rows. Creating a test tenant costs one registry insert and one `BEGIN` (F-001 §7: under 1 s at p95).
- Database assertions on tenant tables use a tenant-bound context (`tenancytest.Context(client, tenant)`), because `client.AssertDatabaseHas` uses the client's central transaction (B9).
- **Self-check (AC-4.6):** at start-up, `tenancytest` asserts that every test tenant resolves to a different `current_database()`, and that the central tables do not exist in tenant test databases.
- **Role refusal (AC-4.4, AC-4.8):** test databases are reached with the `DATABASE_URL` user, which may create databases and is often a superuser. A separate CI job therefore creates two tenant databases with their real `t_<id>_app` roles and proves that each role cannot connect to the other database or to the central one.

#### 9.3 Guard tests in `tests/architecture`

| Guard | Fails when |
|---|---|
| Migration-set guard | A migration is in neither set, in both, or a central migration creates a module-prefixed or tenant-only Core table (via `laravel.Migrations`) (AC-18.1, AC-18.6) |
| Schema comparison | After both sets are applied to test databases, a tenant table exists in the central database or a central table in a tenant database (AC-18.7). A central table is missing from the reasoned allow-list (AC-18.5). A tenant table has a `tenant_id` column. |
| Central-access guard | Code under `modules/` calls `tenancy.Central`, `db.Open` or `db.Connection`, names a `"central"` connection, or uses a central `core_` model (AC-23.7). Amended 2026-12-03 (D-3): `tenancy.Central` replaces the named `central` connection. |
| Module migration guard | A module's `Register` calls `app.Migrations` |
| Job registry guard | A job or queued listener type has no `TenantID` and `tenancy.Job` and is not on the platform-job allow-list (ADR-0004, unchanged) |
| House flag | `is_house` / `IsHouse` under `modules/` (ADR-0007) |
| Coverage gate | A tenant table is not covered by any `tenancytest.AssertIsolated` call (AC-20.1) |

`tenancytest.AssertIsolated(t, client, ...)` keeps ADR-0004's contract: record in tenant A, act in tenant B, `Show`/`Update`/`Destroy` answer `404`, `Index` excludes it, a raw `select count(*)` in B's context sees zero of A's rows, a raw write in B's context leaves A's database unchanged (F-001 AC-19.1 to AC-19.4).

### 10. The house tenant

The house tenant (ADR-0007 §2) is provisioned with `ProvisionTenant` and gets its own tenant database, `t_<id>`, like every tenant. It is in the `canary` rollout cohort. Core pages that read its branding do so inside `tenancy.Run` for the house tenant (ADR-0007 §5.5).

### 11. Developer checklist (replaces ADR-0004's checklist)

This is the proposed text for the "Developer checklist for multi-tenant, modular code" in `AGENTS.md`:

- Tenant data lives in the tenant's own database. Tenant tables have no `tenant_id` column, and their unique constraints and indexes are per database (`unique (sku)`). Central tables are on the central allow-list, with a reason.
- Register tenant migrations in the tenant set (Core: `database/migrations/tenant`; modules: their exported tenant list). Never register them in `migrations.All` or with `app.Migrations`. Write every migration as expand/contract.
- Run all tenant work inside a resolved tenant connection: requests through `tenancy.Scope` / `tenancy.ResolveHost`, jobs and queued listeners with an explicit `TenantID` and the `tenancy.Job` middleware, workflow steps, commands and `r.Background` / `db.Outside` / goroutines through `tenancy.Run`. Load route models on that connection, so another tenant's record answers 404.
- Never query the central database from module code. Use Core contracts. Never call `db.Open` or `tenancy.Central` outside Core (amended 2026-12-03, D-3: there is no named `central` connection).
- Include the tenant ID in every shared key, because record IDs repeat across tenants: cache and rate-limit keys, lock names, storage paths (`tenants/{id}/...`), queue payloads, `StartOnce` keys and workflow tokens, search filters, and channel names (`t.{tenant}.…`).
- Module code lives in `modules/<name>/internal/`, in tables prefixed `<name>_`, and is registered in the module's `Register`. Never import another module's `internal/` or query another module's tables. Use its `contract` functions or `events`.
- Reference people through the Core Contact (`contact_id`). Never add a module-local copy of name, email or phone. Reference staff by their central user ID, without a foreign key, and read their details through a Core contract.
- Module jobs and workflows default to the module's queue (`JobOptions`/`WorkflowOptions`), and module routes are behind `RequireModule`.
- Every tenant-owned resource has a cross-tenant test (`tenancytest.AssertIsolated`). The boundary, migration-set, schema and central-access guards in `tests/architecture` must stay green.

## Options considered

### Option A: Shared pool, `tenant_id` and RLS (ADR-0004 default)
| Dimension | Assessment |
|---|---|
| Complexity | Medium: `tenant_id`, indexes and unique rules on every table, RLS plumbing, request transactions to carry the setting |
| Cost | Lowest per tenant |
| Scalability | One database to scale. Noisy neighbours. |
| Isolation | Logical, enforced by RLS |

**Rejected by the product owner** (2026-12-03): isolation depends on a policy on every table and on a per-transaction setting; per-tenant restore and delete need custom table walks; the mental model is harder for humans and agents.

### Option B: Hybrid, pool by default and a database for some tenants (ADR-0004 as accepted)
**Rejected by the product owner** (2026-12-03): two data layouts and two code paths to test, and the RLS discipline is still required everywhere. It keeps the costs of A and adds the operations of C.

### Option C: Central database plus one database per tenant (chosen)
| Dimension | Assessment |
|---|---|
| Complexity | Medium: pool registry, two migration sets, a rollout runner, a provisioning workflow. All built on documented primitives (`db.Open`, `Context`, `Close`, `db.Migrator`). |
| Cost | Higher per tenant: a database, its catalogue and its backups. Small tenants cost more than in a pool. |
| Scalability | Horizontal by adding clusters (sharding by registry). Bounded by connections and per-cluster database counts. |
| Isolation | Physical, plus per-tenant roles |

**Pros:** the product owner's three reasons (clear isolation, simple model, per-tenant backup, restore and delete); no `tenant_id` discipline; noisy neighbours limited to a cluster; data residency and dedicated placement are a registry change. **Cons:** see "Risks".

### Option D: Schema per tenant (one database, one Postgres schema per tenant)
| Dimension | Assessment |
|---|---|
| Complexity | Medium. `db.Open` with `Init: ["set search_path to t_<id>"]` per tenant pool would work (`database.md#defining-more-connections`). |
| Isolation | Weaker: one database, one catalog; roles can be limited with schema `USAGE`, but not with `CONNECT` |

**Rejected:** `Init` runs per *server* connection opened by the pool. Behind PgBouncer in transaction mode a server connection is shared by every client pool of the same database and user, so a `search_path` set by one tenant's pool could be seen by another's: a fail-open leak, exactly what the decision is meant to remove. Per-tenant restore and delete are also weaker than per-database operations, and the product owner asked for one database per tenant.

## Trade-off analysis

- **Isolation vs cost.** A database per tenant makes the strongest isolation the default, at a per-tenant cost (catalogue, backups, connections) that a pool would amortise. At the F-001 target (200 databases, 50 active) the cost is modest. At self-service scale with thousands of small or idle tenants it grows, and it is mitigated by small pools, aggressive idle timeouts, PgBouncer, and more clusters, not by changing the layout.
- **Simplicity of code vs simplicity of operations.** Application code gets simpler: no `tenant_id`, no RLS, no request-scoped setting. Operations get harder: migrations and backups fan out per tenant, and provisioning creates infrastructure. We accept that and build the tooling (rollout runner, provisioning workflow, per-tenant dumps) as Core features.
- **Reversibility.** Moving to a pooled layout later needs `tenant_id` on every tenant table and a data merge. The product owner accepted this. Moving the other way, from per-tenant to per-cluster placement, is already supported.

## Consequences

- Positive:
  - A forgotten filter cannot leak another tenant's rows: they are in another database that this tenant's role cannot connect to.
  - Tenant tables, indexes and unique rules are ordinary. Agents copy framework examples as they are.
  - Per-tenant backup, restore, export and deletion are database operations.
  - Dedicated placement and data residency are a registry change (`core_db_clusters`).
  - The request transaction is optional (it now exists only for AC-3.7), and PgBouncer transaction mode has no session state to leak.
- Negative / technical debt:
  - The pool registry, the rollout runner, the provisioning workflow and the test helpers are hand-built on a beta framework. Re-verify them on every framework upgrade.
  - Record IDs repeat across tenants, so every shared key must carry the tenant (§4).
  - Deploys fan out over tenant databases, and a tenant can be behind (`503` until its rollout succeeds).
  - Each tenant adds infrastructure cost and operational surface.
  - A pooled layout later needs a schema change (accepted).
- To revisit:
  - When tenants exceed roughly 500 per cluster or the connection budget is tight: more clusters, ingress affinity by host so a tenant's traffic lands on fewer replicas, lower `TENANT_POOLS_MAX`.
  - If self-service brings thousands of idle trial tenants: provision the database lazily at first sign-in, or park idle tenants on a "cold" cluster.

## Risks

| Risk | Mitigation |
|---|---|
| **Connection explosion** (replicas × open pools × pool size) | Small tenant pools (3), idle timeout 60 s, `TENANT_POOLS_MAX` with LRU eviction, PgBouncer in transaction mode with `min_pool_size = 0`, the budget formula in §7.1 checked for every scaling change, load test before the first paying tenant (ADR-0006 action item 4) |
| **Migration drift and partial rollout** | `schema_version` per tenant in central, `tenants:migrate-status` after every deploy, canary cohort, expand/contract, `tenantmigrations.Required` gate (§5.3), resumable runner |
| **Provisioning time** | Template database per cluster, then only the pending migrations. A durable workflow with retries. The `provisioning` state shows "coming soon". |
| **Cost per tenant at self-service scale** (many small tenants) | Measure per-database overhead early. Many databases per cluster. Lazy provisioning or a cold cluster for idle trials (to revisit). Plans priced with a per-tenant infrastructure floor. |
| **Managed-database limits** (databases per instance, `CREATEDB`/`CREATEROLE`, connection caps, per-database backups) | B8. Choose the tenant-cluster provider before COR-05, with these limits as selection criteria. |
| **Operational tooling** (backups, restores, moves, purge, monitoring of hundreds of databases) | Built as Core commands and workflows (§5, §6), with runbooks. Monitoring per cluster, plus per-tenant `schema_status` and backup age in the control plane. |
| **A pool keyed under the wrong tenant** (a bug in `TenantPools`) | The pool authenticates as the tenant's own role, which cannot connect to another database (§3.2). `AssertIsolated` and the AC-14.1 interleaving test. |
| **Shared keys without the tenant** (IDs repeat) | §4 rules, review checklist, tests that run two tenants with the same record IDs |
| **Moving to pooled later needs a schema change** | Accepted by the product owner |

## Verification items (not documented by the framework)

| # | Item | Proposed fallback |
|---|---|---|
| B1 | A global middleware that calls `next(r.WithContext(pool.Context(...)))` changes the context that `StartSession`, `auth.Session` and the user provider's `Find(ctx, id)` receive, so end users load from the tenant database | Storefront routes use their own login and session check on the tenant-bound context: a route middleware after `auth.Session` that re-loads the user by ID inside `tenancy.Run` and refuses a mismatch. If even that is not possible, escalate to the product owner, because end-user accounts would have to move to the central database. |
| B2 | *Amended 2026-12-03 (F-001 architecture D-3).* `tenancy.Central(ctx)`, the central `*db.DB` captured with `db.From(ctx)` before the tenant binding, re-bound with `central.Context(ctx)`, reaches the central database from requests (inside the request transaction), sync jobs and commands, and the test's central transaction in tests. Spike F-001 T-5 also confirms why the named-connection design was dropped: a named `central` connection points at the development database in tests. (Originally: whether `db.Connection(ctx, "central")` re-targets a tenant-bound context.) | A central `*db.DB` opened in `services.New` from the central URL, replaced in tests by the client's transaction |
| B3 | Pools from `db.Open` need `WithEncrypter(crypt.From(ctx))` and `WithMorphs(...)` for `crypt.Encrypted` fields and polymorphic relations (both exist in `go doc`; whether the framework already applies them to opened pools is not documented) | Always wrap opened pools; a feature test round-trips an encrypted field on a tenant database |
| B4 | When a job's `queue:"model"` fields are re-loaded relative to its job middleware | Tenant jobs carry plain IDs and load in `Handle` (the rule in §4) |
| B5 | `db.Migrator.Migrate` on a `db.Open` pool behaves like `migrate` (advisory lock, `migrations` table, `NoTransaction` support), and is a stable public API (it is in `go doc` but not in the guides) | Generated named connections and `./app migrate --force --database t_<id>` per tenant (`migrations.md#choosing-a-connection`) |
| B6 | (Was ADR-0004 V1.) `tenancy.Scope` / `tenancy.ResolveHost` can wrap `next` in `db.Transaction` on the tenant pool and roll back on `res.Status >= 500`, with Inertia rendering inside | Per-action transactions in handlers; AC-3.7 is then met per action |
| B7 | The managed provider allows `CREATE DATABASE ... TEMPLATE` and `DROP DATABASE ... WITH (FORCE)` for a non-superuser `CREATEDB` role | Empty database plus `Migrator` with a schema dump; terminate sessions before `DROP DATABASE` |
| B8 | Laravel Cloud: many databases per Postgres instance, `CREATEDB`/`CREATEROLE` for the app, per-database roles, a pooler, per-database backups, deploy-command duration for a long tenant rollout. `deployment.md` documents managed Postgres only. | Central database on Cloud; tenant clusters on a provider-managed Postgres that allows these, or self-managed (CloudNativePG) in Phase 2. A long rollout runs as a queued fan-out job started by the deploy step, gated per tenant by `schema_version`. |
| B9 | Tests: `RefreshDatabase` only prepares the default connection; extra test databases, their transactions, and database assertions on them are not documented | `tenancytest` builds the tenant test databases with `db.Migrator` and manages their transactions itself (§9.2); assertions through a tenant-bound context |
| B10 | Framework subsystems that store data in the default database (database session driver, database cache store, `database` queue connection, job batches, workflow store, feature flags) keep using their configured connection when the request or job context is bound to a tenant pool. `cache.md` says the database store "uses the database that `DATABASE_URL` names", which suggests yes. | Point each at the central database explicitly (amended 2026-12-03, D-3: originally "the named `central` connection") (`SESSION_CONNECTION`, `DB_CACHE_CONNECTION`, `DB_QUEUE_CONNECTION`, `DB_QUEUE_FAILED_CONNECTION`, `DB_WORKFLOW_CONNECTION`, `DB_FEATURE_CONNECTION`), or use Redis and Cloud queues, which are the production choices anyway (ADR-0006 §3; the queue backend is superseded by ADR-0010, NATS JetStream, 2026-12-03) |
| B11 | Whether `r.Background` work keeps the request's database binding (`context.md#background-work` says it carries "the values you've added") | Not needed for correctness: background work re-enters `tenancy.Run` (§2.3) |
| (kept) | ADR-0004 V4 (custom-domain TLS on Cloud), V5 (prepared statements behind PgBouncer), V6 (log values in queued listeners) | As in ADR-0004 |

## Action items

1. [ ] F-001 architecture: `tenancy.Run`, `TenantPools`, `ResolveHost`, `Scope`, `tenancy.Job`, the central/tenant migration sets, `tenants:migrate` and `tenants:migrate-status` (COR-27), `tenancytest` and all guards. Resolve B1, B2, B3, B5, B6, B9, B10 there.
2. [ ] COR-05 architecture: `ProvisionTenantDatabase`, roles, templates, cleanup. Resolve B7.
3. [ ] Spike before COR-05: choose the tenant-cluster provider (B8), and measure database creation time and per-database overhead.
4. [ ] COR-15 and COR-16: per-database export, dump, restore and `DROP DATABASE` purge (§6.3, §6.4).
5. [x] Apply the checklist in §11 to the "Developer checklist for multi-tenant, modular code" in `AGENTS.md`. Done on 2026-12-03, following the product owner's decision.
6. [ ] Product manager: catalogue and glossary changes (COR-23 wording, COR-15/16 wording, "central database" and "tenant database" in the glossary).
7. [ ] Runbooks: tenant restore, move between clusters, failed rollout for one tenant, secret-key rotation.
