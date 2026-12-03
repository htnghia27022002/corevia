# ADR-0004: Multi-tenant SaaS platform (pool by default, silo for enterprise)

- Status: accepted, data placement superseded by ADR-0008
- Date: 2026-12-03
- Deciders: product owner (decisions approved 2026-12-03), tech lead
- Related: ADR-0005 (module boundaries), ADR-0006 (deployment), ADR-0008 (central database and one database per tenant). Supersedes the "single-tenant per client" recommendation in `docs/product/feature-catalog.md` (D9, Q2) and in the `vision.md` glossary entry "Client deployment".

> **Superseded in part by [ADR-0008](0008-central-and-per-tenant-databases.md) (2026-12-03).** The product owner replaced the shared pool with one central database plus one database per tenant. The content below is kept as the record of the earlier decision. Read it with these rules:
>
> **Superseded (do not implement):**
> - The title's "pool by default, silo for enterprise".
> - §1 "Pool by default": the shared database, `tenant_id` on every tenant-owned table, indexes led by `tenant_id`, unique constraints that include `tenant_id`, `tenancy.Owned` and the `Creating` hook that sets `TenantID`. Isolation is now the tenant's own database (ADR-0008 §1, §3).
> - §2 "Row-Level Security as defence in depth": the RLS policy, `tenancy.EnableRLS`, `set_config('app.tenant_id', ...)`, the transaction-based `tenancy.Run` sketch, and the `app_runtime` / `app_migrator` roles. Replaced by per-tenant pools and per-tenant database roles (ADR-0008 §2, §3.2). The "Where `tenancy.Run` is applied" table stays valid in substance; ADR-0008 §2.3 restates it.
> - §4 "Enterprise silo": `core_tenants.isolation` and `connection`, `TENANT_SILO_CONNECTIONS`, and silos as the exception. Every tenant now has its own database; dedicated placement is a cluster choice (ADR-0008 §7.3).
> - §5: the last bullet (moving a tenant from the pool to a silo) and the `app_runtime` role name. Per-tenant rate limits and timeouts stay.
> - "Options considered" and "Trade-off analysis": the choice of Option D. ADR-0008 records the new options.
> - "Testing isolation" items 1 (RLS schema guard) and 4 (RLS in tests), and the RLS parts of item 2. The cross-tenant helper and the job registry test stay (ADR-0008 §9).
> - "Risks": the rows about GUC leaks, pool restore and purge by table walk, and silo migrations.
> - "Developer checklist": replaced by ADR-0008 §11.
> - Verification items V1 (now ADR-0008 B6) and V2 (no longer needed). V3 is replaced by per-cluster read hosts (ADR-0008 §7.3).
> - Action items 2 (the RLS parts), 3 (now `domain-model.md` §3.2) and 4 (pool-to-silo runbook).
>
> **Still valid:** §3 tenant resolution (subdomain, custom domain, path, token; trusted hosts; host-only cookies; TLS), context propagation through explicit `TenantID` on jobs, listeners, workflows and broadcasts, per-tenant rate limits (§5), the 404-not-403 rule, §6 (single-tenant per client stays superseded), verification items V4, V5 and V6, and action item 1.

## Context

The product is no longer a single e-commerce site, and no longer one deployment per client. It is a **multi-tenant, modular business SaaS platform**. Each customer organisation (a **tenant**) signs up, gets a storefront and a back office, and turns on the modules it pays for: Commerce, CMS, Learning and Assessment first, then CRM, TMS and Ticketing.

Forces:
- Many small and medium tenants on standard plans. Onboarding must be self-service and cost almost nothing per tenant. One deployment per tenant does not fit this.
- A few enterprise tenants will ask for physical data isolation, their own backup schedule, or data residency.
- One code base, one release train, one schema version for everyone.
- The team is small, and most code is written by AI agents. Isolation must not depend on every developer remembering a `where tenant_id = ?`.
- The stack is Laravel Go v0.1.1 (beta), PostgreSQL and Inertia React (ADR-0001). The framework has no built-in tenancy, so tenancy is application code built on documented primitives.

## Decision

### 1. Pool by default: shared database, `tenant_id` on every tenant-owned table

- One PostgreSQL database holds all pooled tenants.
- Every **tenant-owned** table has a `tenant_id bigint not null` column referencing `core_tenants.id`, an index that starts with `tenant_id`, and unique constraints that include `tenant_id` (for example `unique (tenant_id, sku)`). This includes pivot and child tables, so that per-tenant export, deletion and RLS work without joins.
- **Platform-level tables are not tenant-scoped** and have no RLS policy:
  - Platform Core registry tables: `core_tenants`, `core_tenant_domains`, `core_plans`, `core_tenant_modules` (entitlements, see ADR-0005), and platform operator data.
  - Framework-managed tables: `migrations`, `sessions`, `cache`, `cache_locks`, `jobs`, `failed_jobs`, `job_batches`, `job_batch_jobs`, `workflow_*` and `features`. Because these tables are shared, every key written to them by tenant code must carry the tenant (see the checklist).
- The application filters by tenant explicitly. Tenant-owned models get a scope, `tenancy.Owned`, built on documented model scopes (`models.md#scopes`), and a `Creating` hook that sets `TenantID` from the context (`models.md#hooks`). Route-model lookups go through the scoped query, `model.Query[T]().Scope(...).FromRoute(r, "x")` (`models.md`), so a record of another tenant answers `404`, not `403`.

### 2. Row-Level Security as defence in depth (fail closed)

Every tenant-owned table gets, in the migration that creates it (raw SQL through `db.Exec`, which `migrations.md` allows):

```sql
alter table commerce_orders enable row level security;
alter table commerce_orders force row level security;
create policy tenant_isolation on commerce_orders
  using      (tenant_id = nullif(current_setting('app.tenant_id', true), '')::bigint)
  with check (tenant_id = nullif(current_setting('app.tenant_id', true), '')::bigint);
```

A shared migration helper, `tenancy.EnableRLS(ctx, table)`, writes this SQL. Every tenant table calls it, so the helper has many callers and is not speculative. When no tenant is set, the policy matches no rows: **fail closed**.

**Setting the current tenant.** The framework has no hook that runs on every connection checkout or every transaction. `cfg.Database.Init` runs only once, when a pooled connection opens (`database.md#defining-more-connections`), so it cannot carry a per-request value. The mechanism is therefore built from documented primitives:

```go
// tenancy/tenancy.go (sketch)
func Run(ctx context.Context, tenantID int64, fn func(ctx context.Context) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "select set_config('app.tenant_id', ?, true)", strconv.FormatInt(tenantID, 10)); err != nil {
			return err
		}

		return fn(WithTenant(ctx, tenantID))
	})
}
```

- `set_config(..., true)` is the function form of `SET LOCAL`. It accepts a bound parameter, which `SET LOCAL` does not, and it ends with the transaction. That makes it safe behind PgBouncer in transaction mode.
- `db.Transaction` and `db.Exec` are documented (`database.md#transactions`). Calling `db.Transaction` inside an existing transaction creates a savepoint, so handlers keep using `db.Transaction` for their own atomic units.
- `WithTenant` stores the tenant with `context.WithValue` behind a package-private key (`context.md#adding-values-of-your-own`). It also adds `log.With(ctx, "tenant", id)`, so every log line and every job dispatched from the context carries the tenant (`context.md#adding-to-the-context`, `queues.md`).

**Where `tenancy.Run` is applied:**

| Entry point | Mechanism |
|---|---|
| Web and API requests | The `tenancy.Scope` route middleware resolves the tenant and wraps `next` in `tenancy.Run`. It rolls back when the response status is 500 or higher (`res.Status` is readable after `next`, see `middleware.md#middleware-and-responses`), and commits otherwise. |
| Queued jobs and queued listeners | Each tenant job carries an explicit `TenantID int64` field and lists `tenancy.Job(j.TenantID)` in its `Middleware()` (`queues.md#job-middleware`). The framework has no global job middleware, so a test checks every type in `jobs.All` (see "Testing isolation"). |
| Workflows | The workflow struct carries `TenantID`. The run is started with `workflow.Attribute("tenant", ...)` (`workflows.md#attributes`), and each `run.Step` body calls `tenancy.Run`. |
| Scheduled tasks | Platform tasks run unscoped, on platform tables only. Per-tenant work fans out: an `OnOneRunner` task (`scheduling.md#running-on-one-runner`) dispatches one job per active tenant, and each job is scoped like any other job. |
| Broadcasts | Channel names start with the tenant: `t.{tenant}.orders.{order}` (`broadcasting.md#channels`). The channel callback in `routes/channels.go` checks that the signed-in user belongs to `{tenant}`. Broadcast events carry `TenantID`. |
| `r.Background`, `laravel.Background`, `db.Outside` | These contexts are outside the request transaction (`context.md#background-work`, `database.md#transactions`), so the GUC is gone. Tenant code must re-enter `tenancy.Run`. |
| Console commands | Commands that touch tenant data take `--tenant=<id>` and call `tenancy.Run`. |

**Database roles.**
- The runtime connects as `app_runtime`: not a superuser, not the table owner, `NOBYPASSRLS`.
- Migrations run as `app_migrator`, the table owner with `BYPASSRLS`, so that backfills can cross tenants. The deploy step sets `DATABASE_URL` to the migrator URL for `./app migrate --force` only. Host environment variables override `.env`, as `configuration.md` documents.
- `FORCE ROW LEVEL SECURITY` makes the policy apply to the owner as well. Superusers always bypass RLS. Production never connects as a superuser.

### 3. Tenant resolution: subdomain, custom domain, path and token

| Surface | Host | Tenant resolved from |
|---|---|---|
| Storefront | `{tenant}.<platform-domain>` or a custom domain (`shop.acme.com`) | The `Host` header, looked up in `core_tenant_domains` (cached per host) |
| Back office | `app.<platform-domain>/t/{tenant}/...` | The `{tenant}` path parameter, plus a membership check for the signed-in user |
| Public API | `api.<platform-domain>` | The API credential (a request guard, see `authentication.md#stateless-authentication`) |
| Platform admin | `admin.<platform-domain>` | No tenant. Platform tables only. |

- Domain routing (`routing.md#domain-routing`) handles the fixed hosts (`app.`, `api.`, `admin.`). It cannot match arbitrary custom domains, so storefront resolution is a middleware on the `Host`.
- **Trusted hosts.** In production, Laravel answers only the `APP_URL` host and its subdomains (`middleware.md#trusting-hosts`), and the `TrustHosts` list is static. Custom domains are dynamic, so `bootstrap/app.go` replaces it with `m.Replace(middleware.TrustHosts{Hosts: []string{"*"}})` (`go doc go.laravel.com/middleware TrustHosts`). The tenant resolver then becomes the host check: a host that is not in the registry answers `404`. URLs are built from the resolved tenant's primary domain, never from a raw `Host` header.
- Sessions use host-only cookies: `SESSION_DOMAIN` stays empty (`session.md`), so a session never crosses tenants.
- **Automatic TLS for custom domains** is outside the framework. Phase 1 uses the hosting platform's custom-domain TLS (verification item V4). Phase 2 uses cert-manager or an edge such as Cloudflare for SaaS.

### 4. Enterprise silo: a dedicated database chosen by the tenant registry

- `core_tenants` has `isolation` (`pool` | `silo`) and `connection` (nullable: the name of a database connection).
- Silo connections are **named connections** built in `configure` from an environment list, `TENANT_SILO_CONNECTIONS=silo_acme,silo_globex`, each with a URL from `SILO_ACME_DATABASE_URL` and so on (`database.md#defining-more-connections`). The resolver switches with `db.Connection(ctx, tenant.Connection)`, which returns a context whose models, queries and transactions use that database (`database.md#using-more-than-one-database`).
- Silo databases run the same migrations, with RLS on as well. They are migrated with the documented `./app migrate --force --database silo_acme` (`migrations.md#choosing-a-connection`).
- Platform registry tables live only in the pool database. The silo copies of those tables stay empty.
- **Fallback when silos become many:** `db.Open` with URLs from the registry, cached in a service map (`database.md#opening-databases-at-runtime`). This needs a custom migrate command, because `migrate --database` accepts only configured names.

### 5. Noisy neighbours and limits

- Per-tenant HTTP limits: `middleware.ThrottlePerMinute(n).WithKey("tenant:<id>")`, with `n` taken from the plan (`rate-limiting.md#choosing-a-limit-for-each-request`).
- Per-tenant job throughput: the `tenancy.Job` middleware calls `rate.Attempt(ctx, "tenant:<id>:<module>", ...)` and releases the job when the tenant is over its limit (`queues.md#job-middleware`, `rate-limiting.md#outside-a-request`).
- Statement and transaction timeouts on the `app_runtime` role (`statement_timeout`, `idle_in_transaction_session_timeout`) cap the cost of runaway queries and long request transactions.
- A tenant that outgrows the pool is moved to a silo (runbook, see Action items).

### 6. Supersedes single-tenant per client

The earlier recommendation, "single-tenant per client (one deployment and one database per client)" (`feature-catalog.md` D9 and Q2, `vision.md` glossary), is **superseded** by this ADR. Per-client deployments survive only as the silo option, which still runs in the shared deployment with a dedicated database. The product docs are owned by the product manager and must be updated to point here.

## Options considered

### Option A: Single-tenant per client (previous recommendation)
| Dimension | Assessment |
|---|---|
| Complexity | Low in code, high in operations (N deployments, N databases, N migrations, N upgrades) |
| Cost | Highest per tenant. Idle tenants still pay for compute and a database. |
| Scalability | Good per tenant. Poor in tenant count: each onboarding is an infrastructure task. |
| Isolation | Strongest |

**Pros:** physical isolation, per-client upgrades. **Cons:** no self-service sign-up, version drift, the operational cost grows linearly. It contradicts the SaaS business model. **Rejected.**

### Option B: Schema per tenant
| Dimension | Assessment |
|---|---|
| Complexity | High. The framework documents neither per-tenant schemas nor `search_path` switching per request. `cfg.Database.Init` is per pooled connection. |
| Cost | Medium |
| Scalability | Thousands of schemas slow down migrations and catalog queries. Migrations run once per schema. |
| Isolation | Good |

**Pros:** easy per-tenant backup (`pg_dump -n`). **Cons:** no documented framework support, migration fan-out, a pooled `search_path` can leak the same way a GUC can. **Rejected.**

### Option C: Pool (shared tables, `tenant_id`, RLS)
| Dimension | Assessment |
|---|---|
| Complexity | Medium: discipline on every table plus the RLS plumbing |
| Cost | Lowest per tenant |
| Scalability | Scales with Postgres, read replicas and partitioning by `tenant_id` later |
| Isolation | Logical. RLS makes a forgotten filter fail closed. |

**Pros:** one migration run, cheap onboarding, cross-tenant analytics for the platform. **Cons:** noisy neighbours, per-tenant restore is harder, the blast radius of a bug is all tenants.

### Option D: Hybrid, pool by default with silo for enterprise (chosen)
Option C, plus a dedicated database for the tenants that need it, selected per tenant by the registry, with the same code and the same migrations.

**Pros:** the economics of C, the isolation of A where a contract needs it. **Cons:** two code paths in the connection resolution and in migrations. Silo tenants need the same RLS discipline anyway.

## Trade-off analysis

The hybrid keeps one code path for data access. A silo differs from the pool only in the connection, chosen by `db.Connection`. Isolation rests on three layers: an explicit scope in queries, RLS that fails closed, and automated isolation tests. A bug in one layer does not leak data on its own.

The main cost is that **tenant requests run inside one database transaction** (`tenancy.Run`):
- Each in-flight request holds one pooled connection. The connection budget in ADR-0006 accounts for it.
- Queries in a transaction always use the primary (`database.md#read-and-write-connections`), so read replicas serve no tenant-scoped reads by default. Mitigation (verification item V3): a named `replica` connection whose URL is a replica, used in an explicit read-only `tenancy.Run` for heavy read paths such as reports and catalog browsing.
- Long requests hold long transactions. Mitigation: route and statement timeouts. Streaming responses (event streams) do not use `tenancy.Scope`.

This is the same pattern that PostgREST and Supabase use (a transaction per request with `set_config`), so its behaviour with poolers is well known.

## Testing isolation

1. **Schema guard test** (required, in `tests/architecture`). It queries `pg_class` and `information_schema` and fails when a table that is not on the platform allow-list:
   - has no `tenant_id` column;
   - has `relrowsecurity` or `relforcerowsecurity` off;
   - has no `tenant_isolation` policy.
2. **Cross-tenant helper** (required for every tenant-owned resource): `tenancytest.AssertIsolated(t, client, ...)`. It:
   - creates a record for tenant A and acts as a user of tenant B;
   - asserts that `Show`, `Update` and `Destroy` answer `404` and that `Index` does not list the record;
   - asserts, under tenant B's `tenancy.Run`, that a raw `select count(*)` sees 0 of A's rows and that an insert with A's `tenant_id` fails the `WITH CHECK`.
3. **Job registry test:** every type in `jobs.All` and in the modules' job lists either implements `TenantScoped` (it has `TenantID` and the `tenancy.Job` middleware) or is on the platform-job allow-list.
4. **RLS is enabled in tests.** `RefreshDatabase` runs every test in one transaction, as the database user from `DATABASE_URL`, which can create databases and is usually a superuser (`testing.md`). Superusers bypass RLS. So in tests, `tenancy.Run` also runs `set local role app_runtime` when `TENANCY_DB_ROLE` is set, and `tests/tests.go` sets it. The role is created once per cluster by `scripts/setup.sh` and CI. This is verification item V2.

## Risks

| Risk | Mitigation |
|---|---|
| A forgotten tenant filter | The scope is the first layer. RLS fails closed. The schema guard test and the cross-tenant helper. Review checklist. |
| A pooled connection leaks the tenant GUC (PgBouncer transaction mode) | Only `set_config(..., true)` (transaction-local) is allowed. Session-level `SET` and `set_config(..., false)` are banned (grep in CI). Fail-closed policy. The prepared-statement mode of the driver behind PgBouncer is verification item V5. |
| Work outside the request transaction (`r.Background`, `db.Outside`, goroutines) runs without a tenant | It fails closed (no rows) rather than leaking. The checklist requires `tenancy.Run`. |
| Framework-managed shared tables (cache, sessions, jobs, features, workflows) | Tenant-prefixed cache and rate-limit keys, feature scopes with `feature.KeyOf("Tenant", id)`, `TenantID` in every job payload |
| Noisy neighbours | Per-tenant HTTP and job rate limits, timeouts, per-module queues (ADR-0006), moving a tenant to a silo |
| Migrations across silos | Deploy commands loop over `TENANT_SILO_CONNECTIONS`. A failed silo blocks the release, because migrations are expand/contract (ADR-0006). `migrate:status --database` checks drift. |
| Per-tenant backup, restore and data export | PITR restores the whole pool. Per-tenant restore and export use a `tenants:export` / `tenants:import` command that walks every tenant table by `tenant_id` (possible because every table has `tenant_id`). Silo tenants get native per-database backups. |
| Tenant deletion (GDPR erasure) | A `tenants:purge` command driven by the same table walk, after a retention period |
| A request transaction that holds connections | DB_MAX_CONNECTIONS sizing (ADR-0006), PgBouncer, timeouts |

## Developer checklist for every future feature

- [ ] Every new table is either tenant-owned (`tenant_id`, an index led by `tenant_id`, unique constraints that include `tenant_id`, `tenancy.EnableRLS`) or on the platform allow-list, with the reason in the migration.
- [ ] Queries go through the tenant scope. Route models are loaded with the scoped `FromRoute`, and a record of another tenant answers 404.
- [ ] Jobs, queued listeners, workflows and broadcast events carry `TenantID`. Jobs use the `tenancy.Job` middleware. Workflow steps call `tenancy.Run`.
- [ ] Cache keys, rate-limit keys, storage paths (`tenants/{id}/...`), search filters and channel names include the tenant.
- [ ] `r.Background`, `db.Outside` and goroutines re-enter `tenancy.Run`.
- [ ] Each resource has a test that uses `tenancytest.AssertIsolated`.
- [ ] Never use session-level `SET`, and never connect as a superuser outside tests.

## Consequences

- Positive:
  - Self-service onboarding with no infrastructure work, one schema version, cheap tenants.
  - Isolation does not depend on one line of code: a forgotten filter returns no rows instead of another tenant's rows.
  - Enterprise isolation is available without forking the code.
- Negative / technical debt:
  - Every tenant request is a transaction on the primary, so replicas need an explicit opt-in path (V3).
  - Hand-written plumbing (resolver, `tenancy.Run`, job middleware, test helpers) sits on a beta framework. Re-verify it on every framework upgrade.
  - Per-tenant restore is a tool we must build. It is not free with PITR.
  - Silo migrations add a deploy fan-out.

## Verification items (not documented by the framework)

| # | Item | Proposed fallback |
|---|---|---|
| V1 | `tenancy.Scope` can wrap `next` in `db.Transaction` and read `res.Status` to decide rollback. Inertia rendering and the session save also run inside it. | Apply `tenancy.Run` per handler (or per action) instead of per request. Reads outside it then see nothing (fail closed). |
| V2 | `set local role app_runtime` inside the `RefreshDatabase` test transaction enforces RLS without breaking factories or assertions | Run the RLS test suite in a separate CI job that connects as `app_runtime` to a pre-migrated database |
| V3 | A `tenancy.Run` on a named connection whose URL points at a hot-standby replica works (read-only transaction with `set_config`) | Serve heavy reads from the primary, or from a reporting store fed by events |
| V4 | Laravel Cloud supports automatic TLS for many customer custom domains (count, API, wildcard) | Put an edge (Cloudflare for SaaS custom hostnames, or Caddy on-demand TLS) in front of Cloud. In Phase 2, cert-manager. |
| V5 | The Postgres driver's prepared statements work behind PgBouncer in transaction mode | PgBouncer 1.21+ with `max_prepared_statements`, or a driver URL option that disables statement caching (`database.md#driver-options`) |
| V6 | Laravel carries log values from the dispatch context into queued listeners and broadcasts, as it does for jobs | Not needed for correctness: `TenantID` is an explicit field |

## Action items
1. [ ] Product manager: mark D9 and Q2 in `feature-catalog.md` and the "Client deployment" glossary entry in `vision.md` as superseded by ADR-0004.
2. [ ] Feature "Tenancy foundation" (Platform Core): `core_tenants`, `core_tenant_domains`, the resolver, `tenancy.Run`, `tenancy.Scope`, `tenancy.Job`, `tenancy.EnableRLS`, the DB roles and the test helpers. Resolve V1, V2 and V5 in its architecture doc.
3. [ ] Decide the identity model in the domain-model doc. Only one `auth.Session` user type is allowed (`authentication.md`). Proposed direction: one `users` table, where back-office staff and operators are platform-level identities with `core_memberships`, and storefront customers are scoped by `tenant_id` with `unique (tenant_id, email)`. The user provider's `FindForLogin(ctx, email)` is tenant-aware through `ctx`.
4. [ ] Runbooks: move a tenant from pool to silo, per-tenant export and restore, tenant purge.
