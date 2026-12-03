# ADR-0005: Modular monolith with enforced module boundaries

- Status: accepted
- Date: 2026-12-03
- Deciders: product owner (decisions approved 2026-12-03), tech lead
- Related: ADR-0004 (tenancy), ADR-0006 (per-module scaling), ADR-0008 (central database and one database per tenant)
- Amended by ADR-0008 (2026-12-03): module tables live in each tenant database, module migrations belong to the tenant migration set (not `app.Migrations`), and Core tables are split between the central database and the tenant databases. The affected sections (§3, §4, §5, §6, §7, §9) say so inline.

## Context

The platform ships business modules that tenants turn on per plan:
- now: Commerce (catalog, orders, payments, warehouse, shipping), CMS, Learning (courses) and Assessment (tests and quizzes);
- later: CRM, TMS (transport management) and Ticketing.

The modules share identity, tenants, files, notifications and people, but they evolve at different speeds. Some modules (TMS tracking ingestion, Assessment attempts during an exam window) will need to scale separately (ADR-0006).

Most code is written by AI agents. Agents copy the nearest pattern, so a boundary that exists only in documentation will erode. The boundaries must be checked by the compiler and by tests.

The skeleton is a flat Laravel Go app (`handlers/`, `models/`, `jobs/`… wired in `bootstrap/app.go`). Laravel Go has no "module" concept. It has **packages**: any type with `Register(app *laravel.Registrar) error`, listed in `laravel.Options.Packages`. A package can add web, API and bare routes, channels, middleware, migrations, seeders, commands, jobs, workflows, listeners, schedules, services and feature flags (`packages.md#what-a-package-can-add`, verified with `go doc go.laravel.com Registrar`).

## Decision

### 1. One Go module, one binary, one Laravel package per business module

Each business module is a bounded context. It is implemented as a Laravel package that lives inside the application's own Go module (no separate `go.mod`), under `modules/<name>/`, and is listed in `bootstrap/app.go`:

```go
// bootstrap/app.go (sketch)
Packages: []laravel.Package{
	commerce.New(),
	cms.New(),
	learning.New(),
	assessment.New(),
},
```

**Platform Core** stays in the skeleton's root packages (`models/`, `handlers/`, `actions/`, `jobs/`, `listeners/`, `services/`, `routes/`), plus a new `tenancy/` package and a `middleware/` package. Core is what the skeleton already is: users, authentication and wiring. Moving it would fight the framework conventions in `AGENTS.md`.

### 2. Folder layout

```
bootstrap/app.go            Core wiring + Packages: []laravel.Package{...modules}
routes/                     Core routes (auth, platform admin, back-office shell)
models/ handlers/ actions/  Platform Core (tenants, identity, roles, entitlements,
jobs/ listeners/ services/  files, notifications, settings, audit, Contact/Party,
tenancy/ middleware/        activity timeline)
database/migrations/        Core central migrations (central core_* tables, framework tables)
database/migrations/tenant/ Core tenant migrations (tenant-database core_* tables, end-user users)

modules/commerce/
  commerce.go               package commerce: Module, New(), Register(app)
  contract/                 PUBLIC: functions other modules may call, plus DTOs
  events/                   PUBLIC: event types only (no imports of internal/)
  internal/                 PRIVATE (the Go compiler blocks imports from outside modules/commerce/)
    models/                 Product, Order, ...; TableName() returns "commerce_*"
    handlers/<resource>/    resource-oriented handlers, as in AGENTS.md
    actions/                multi-step domain operations
    jobs/                   jobs.All; default queue "commerce" via JobOptions
    listeners/              listeners.All (reacting to other modules' events)
    workflows/              workflows.All; WorkflowOptions{Queue: "commerce"}
    routes/                 Web (storefront + back office groups), API, Channels
    migrations/             All []db.Migration (tenant set, ADR-0008), names timestamped like the app's
    factories/ seeders/
    schedule.go
  tests/                    feature tests (package commerce_test, use app/tests.New)

modules/cms/ modules/learning/ modules/assessment/   same shape
resources/js/pages/Commerce/...                       Inertia pages per module
```

Commerce is **one** bounded context. Catalog, orders, payments, inventory and shipping are sub-packages under `modules/commerce/internal/`, and they may share `commerce_*` tables. Warehouse and Shipping are toggled per tenant as **sub-entitlements** (`commerce.shipping`), not as separate modules. If one of them later meets the extraction criteria, it is split out first into its own module.

### 3. How a module registers into the application

```go
// modules/commerce/commerce.go (sketch)
func (m *Module) Register(app *laravel.Registrar) error {
	app.Web(routes.Web)
	app.API(routes.API)
	app.Channels(routes.Channels)
	app.Jobs(jobs.All...)
	app.Workflows(workflows.All...)
	app.Listeners(listeners.All...)
	app.Schedule(schedule)
	app.Seeders(seeders.All...)
	app.Services(m)

	return nil
}
```

Every method above exists on `*laravel.Registrar` (`go doc go.laravel.com Registrar`). Facts from `packages.md`:
- Package migrations added with `app.Migrations` run together with the app's on the **default (central) database**, in name order (`migrations.md#package-migrations`). **Modules therefore never call `app.Migrations`** (ADR-0008 §5.1). Each module's root package exports its tenant migration list (for example `commerce.TenantMigrations()`), and `bootstrap` concatenates the lists into the tenant migration set, which `tenants:migrate` runs on every tenant database. A guard test fails when a module's `Register` calls `app.Migrations`.
- Package listeners are registered with `app.Listeners(laravel.Listen(...))`.
- The application's own options apply after all packages.
- `Register` may run more than once, so it must assign its state and never append to it.

Route names, command names, seeder names and channel patterns start with the module name (`commerce.orders.show`, `commerce:reindex`, `t.{tenant}.commerce.orders.{order}`), as `packages.md` recommends.

### 4. Data ownership: table prefixes, not Postgres schemas

**Decision: per-module table prefixes.** Tables are named `core_*`, `commerce_*`, `cms_*`, `learning_*`, `assessment_*`, and later `crm_*`, `tms_*`, `ticketing_*`.
- Since ADR-0008, the prefixes apply **inside each tenant database**: every tenant database has the same `commerce_*`, `cms_*`, … tables, with no `tenant_id` column. Module tables never exist in the central database.
- Core tables are split: control-plane tables (`core_tenants`, `core_plans`, `core_tenant_modules`, `core_memberships`, …) are in the central database, and tenant-owned Core tables (`core_contacts`, `core_activities`, `core_files`, `core_tenant_settings`, `core_audit_log`, …) are in each tenant database (ADR-0008 §1.1, `domain-model.md`).
- Framework-managed tables (`sessions`, `cache`, `jobs`, `workflow_*`, `features`, `migrations`) keep their names, belong to Core and are central. `users` exists in both kinds of database: operators and staff in the central one, end users in each tenant database. Each tenant database also has its own `migrations` table.
- Models return the prefixed name from `TableName()` (`models.md`).
- Foreign keys to prefixed tables use `References("commerce_orders")`, because `Constrained()` derives `orders` from the column name (`schema.md#foreign-keys`).

Why not per-module Postgres schemas:
- `migrations.md` and `schema.md` document no schema-qualified table names and no way to create a schema.
- `cfg.Database.Init` can set a `search_path` per connection, but only one, for the whole pool (`database.md`).
- Same-named tables in several schemas would make a forgotten qualifier silently hit the wrong table.

Prefixes need nothing from the framework, and both humans and tests can check them. A later move to schemas remains possible with a forward migration (`alter table ... set schema`), once the framework support is verified.

### 5. Cross-module communication

Allowed:
1. **Synchronous calls** through the provider's `contract` package: plain functions that take `context.Context` first and return DTOs, never internal models. Example: `learning/contract.GrantEnrollment(ctx, contactID, courseID, source)`.
2. **Domain events** from the provider's `events` package, dispatched with `event.Dispatch` and handled by the consumer's listeners. Use queued listeners for anything slow (`events.md#queued-listeners`). Events dispatched in a transaction wait for the commit (`events.md#database-transactions`). Events carry `TenantID` and IDs, not models. Record IDs repeat across tenant databases (ADR-0008 §4), so an ID is meaningful only together with its `TenantID`.

Forbidden:
- importing another module's `internal/` (the Go compiler rejects it);
- importing another module's root package (it exists only for `bootstrap`);
- reading or writing another module's tables, through models, the query builder or raw SQL;
- foreign keys across module prefixes, except to tenant-database `core_*` tables and the tenant database's `users` (end users). A foreign key never crosses databases: references to central data (staff users, plans) are plain IDs;
- reading the central database from module code. Central data reaches modules only through Core contracts (ADR-0008 §3.4).

The **module dependency graph is a declared DAG**, kept in the boundary test. A module may call `contract` packages only of modules listed as its dependencies. The reverse direction uses events. Go already forbids import cycles; the declared graph makes each new edge a reviewed decision.

```
Ticketing   TMS   CRM          (future)
     \       |     /
Commerce  CMS  Learning  Assessment
     \      \     |        /
      +------ Platform Core ------+
   (tenants, identity, roles, entitlements, files, notifications,
    settings, audit, Contact/Party, activity timeline)

Examples of event flows (no import needed):
  commerce/events.OrderPaid  -> learning listener grants an enrollment
  commerce/events.OrderPaid  -> assessment listener grants attempts
  assessment/events.AttemptPassed -> learning listener marks a lesson complete
```

### 6. Platform Core owns the shared concepts

Core owns:
- tenants and domains;
- identity, memberships and roles;
- entitlements (plans and `core_tenant_modules`);
- files (storage paths, metadata);
- notifications, settings and audit;
- the **Contact/Party**, one record per person or organisation per tenant;
- the **activity timeline**.

Rules:
- Modules reference people by `contact_id` and never create a "customer", "learner" or "lead" table that duplicates name, email or phone. A module keeps only its own role data, such as `commerce_customers(contact_id, ...)` or `learning_learners(contact_id, ...)`.
- Modules write to the timeline and to the audit log through Core contract functions.

### 7. Module enablement per tenant (entitlements)

- `core_tenant_modules(tenant_id, module, enabled_at, plan_limits jsonb)` is platform-level, lives in the **central** database, and is managed by operators and billing. Modules read it only through `RequireModule` and Core contracts.
- Each module wraps its routes in `middleware.RequireModule{Module: "commerce"}`, a middleware with settings (`middleware.md#middleware-with-settings`). It answers `404` when the tenant does not have the module, and the result is cached per tenant.
- Listeners and jobs of a disabled module skip the work: the queued listener's `ShouldQueue` and the `tenancy.Job` middleware check the entitlement (`events.md`, `queues.md#job-middleware`).
- The navigation and Inertia shared props list only the enabled modules.
- Feature flags (`feature-flags.md`) stay for gradual rollouts, scoped per tenant with `feature.KeyOf("Tenant", id)`. They are **not** the entitlement store: entitlements are contractual and are changed by billing, not decided by a flag function.

### 8. Automated boundary enforcement

`tests/architecture/boundaries_test.go` is a plain Go test that uses only the standard library (`go/parser` or `go list -json`). `go test ./...` runs it, so `scripts/verify.sh` and CI run it too. It fails when:
- a Core package imports `app/modules/...` (only `bootstrap` and tests may);
- `modules/X/...` imports `modules/Y/...` other than `modules/Y/contract` or `modules/Y/events`, or imports `modules/Y/contract` when `X -> Y` is not in the declared DAG;
- `modules/Y/events` imports anything from `modules/Y/internal`;
- a module's SQL or model `TableName()` refers to another module's prefix. This is a heuristic: string literals that contain `<prefix>_` in Go files under another module.

The Go compiler enforces `internal/` on its own. The migration-set, schema and central-access guards (ADR-0008 §9.3) run in the same `tests/architecture` package.

### 9. Extraction criteria

A module is extracted into a separate service only when at least one of these holds and lasts:
- (a) its scaling needs cannot be met by its own process role (ADR-0006);
- (b) a separate team owns it;
- (c) it needs a different release cadence or a different runtime.

Extraction steps:
1. Replace in-process `event.Dispatch` with a message bus. Use the outbox pattern: events are written in the transaction and published by a worker.
2. Turn the `contract` functions into HTTP or gRPC clients with the same signatures.
3. Move the module's tables out of the tenant databases into the extracted service's own per-tenant storage. This is possible because no other module joins them.

## Options considered

### Option A: Plain layered monolith (skeleton as is: `handlers/`, `models/`…)
| Dimension | Assessment |
|---|---|
| Complexity | Lowest at the start |
| Cost | Low |
| Scalability | One process type, so nothing can scale alone |
| Team familiarity | Highest: it is the framework default |

**Pros:** zero ceremony, matches all the docs. **Cons:** seven or more domains in one `models/` package will couple through direct queries. Module toggles become `if` statements everywhere. Extraction later is a rewrite. **Rejected.**

### Option B: Microservices from day one
| Dimension | Assessment |
|---|---|
| Complexity | Very high: network contracts, distributed transactions, N pipelines |
| Cost | High (infrastructure, observability, on-call) |
| Scalability | Best per service |
| Team familiarity | Low. The framework is beta and its docs cover a single application. |

**Pros:** independent scaling and deploys. **Cons:** a small team cannot carry it. Order, payment and enrollment consistency becomes sagas everywhere. Tenancy plumbing is repeated in each service. **Rejected.**

### Option C: Modular monolith with enforced boundaries (chosen)
| Dimension | Assessment |
|---|---|
| Complexity | Medium: package-per-module and a boundary test |
| Cost | Low: one binary (since ADR-0008: one central database plus one database per tenant) |
| Scalability | Per-module workers and hot roles from the same binary (ADR-0006) |
| Team familiarity | High: the same framework conventions inside each module |

**Pros:** in-process transactions and events, compiler-checked privacy, a clear extraction path. **Cons:** one deploy for everything, and a tenant database (and the central database) is still shared by every module of that tenant.

## Trade-off analysis

The modular monolith gives most of the isolation of services at the cost of one convention change: code moves from root packages into `modules/<name>/internal/...`. The skills in `.agents/skills/` describe the flat layout, so agents must be told that inside a module the same structure applies one level down. The checklist in `AGENTS.md` covers this.

Laravel packages are the documented extension point, so module wiring needs no custom framework code. Table prefixes are less elegant than schemas, but they rely on nothing undocumented.

## Consequences

- Positive:
  - Modules can be enabled per tenant, tested and reasoned about alone.
  - The compiler and tests catch boundary violations made by agents.
  - Any module can run on a dedicated worker or a hot role without code changes.
  - Extraction stays possible.
- Negative / technical debt:
  - More packages, and a `contract`/`events` surface to maintain.
  - Cross-module reports need a read model or events, not joins.
  - The framework skills and `make:*` generators write into root folders, so files generated for modules must be moved, and their registration added to the module's `All` lists by hand.
  - Migration names must keep the global timestamp order across modules.

## Verification items

| # | Item | Proposed fallback |
|---|---|---|
| M1 | `make:migration`, `make:job` and similar generators can target `modules/<name>/internal/...` | Generate in the root, then move the file and register it in the module's `All` by hand (documented in the module README) |
| M2 | Inertia pages can live in `resources/js/pages/<Module>/` with page names like `Commerce/Orders/Index` | Already the normal Inertia nesting. Verify with the first module page. |
| M3 | Registering many packages has a negligible startup cost (routes for every module are registered in every process, see ADR-0006) | Measure in the first module. Registration is static, so the risk is low. |

## Action items
1. [ ] Create `tests/architecture/boundaries_test.go` with the declared DAG, before the first module lands.
2. [ ] Feature "Platform Core foundation": tenants, entitlements (`core_tenant_modules`, `RequireModule`), Contact/Party, timeline and audit contracts.
3. [ ] Scaffold `modules/commerce` as the reference module, with a README that shows the layout and the registration.
4. [ ] Domain model doc: the Contact/Party model and the per-module role tables.
