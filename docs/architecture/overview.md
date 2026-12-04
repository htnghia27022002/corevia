# Architecture overview

The product is a **multi-tenant, modular business SaaS platform**. Tenants (customer organisations) sign up and turn on the modules they pay for. The first modules are Commerce, CMS, Learning and Assessment. CRM, TMS and Ticketing come later. See ADR-0004 (tenancy), ADR-0005 (modules), ADR-0006 (deployment), ADR-0007 (control plane and house tenant) and ADR-0008 (central database and one database per tenant). ADR-0009 (per-tenant workers, queues and storage) was accepted by the product owner on 2026-12-03 and amends ADR-0006, ADR-0007 and ADR-0008. ADR-0010 (NATS JetStream as the queue backend) is being written.

## Stack
| Layer | Technology |
|---|---|
| Backend | Laravel Go (`go.laravel.com` v0.1.x, beta), Go 1.27, `net/http`. One binary that runs in several process roles (ADR-0006). |
| Frontend | Inertia v3, React 19, TypeScript, Tailwind v4, Vite Plus |
| Database | PostgreSQL. **One central database** (control plane, identities of operators and staff, framework tables) plus **one database per tenant** (all tenant data, end-user accounts, no `tenant_id` columns), on one or more clusters listed in the central registry and opened at runtime with `db.Open` (ADR-0008). PgBouncer in transaction mode in front of every cluster. Central read replicas through `DB_READ_HOSTS`. Tests use `<db>_test_N` central copies from `RefreshDatabase`, plus tenant test databases from `tenancytest` (ADR-0008 §9). |
| Cache / session / locks | Database drivers locally. Redis or Valkey in production. |
| Queues | `database` locally, Laravel Cloud managed queues (Phase 1), Redis (Phase 2). One named queue per module. *Amended by ADR-0009 (accepted 2026-12-03):* SQS in Phase 2, a `-low` spill-over queue per module, `core` reserved for control-plane jobs, per-tenant limits applied by the Core dispatcher and `tenancy.Job`, optional dedicated lanes. *Production queue backend superseded by ADR-0010 (NATS JetStream), 2026-12-03.* |
| Files and media | S3-compatible object storage plus a CDN. Course video goes to a dedicated video provider. *Amended by ADR-0009 (accepted 2026-12-03):* tenant files only through the Core files service, under `tenants/{id}/` in a shared regional bucket or a dedicated one, with per-tenant quotas. |
| Real-time | Reverb (managed in production), Inertia live props. Channels are prefixed by tenant. |
| Observability | OpenTelemetry traces (`OTEL_*`), JSON logs tagged with the tenant |
| Hosting | Laravel Cloud (Phase 1), then Kubernetes with HPA and KEDA (Phase 2) |

## Module map
```
             ┌──────────────── Future: CRM · TMS · Ticketing ────────────────┐
             │                                                               │
 ┌───────────┴───────────┐ ┌──────────┐ ┌───────────────┐ ┌────────────────┐ │
 │ Commerce              │ │ CMS      │ │ Learning      │ │ Assessment     │ │
 │ catalog · orders ·    │ │ pages ·  │ │ courses ·     │ │ question bank ·│ │
 │ payments · inventory ·│ │ menus ·  │ │ lessons ·     │ │ quizzes ·      │ │
 │ shipping              │ │ blog ·SEO│ │ enrollments   │ │ attempts       │ │
 └───────────┬───────────┘ └────┬─────┘ └──────┬────────┘ └───────┬────────┘ │
             │  contract calls (declared DAG) + domain events     │          │
 ┌───────────▼──────────────────▼──────────────▼──────────────────▼──────────▼─┐
 │ Platform Core: tenants & domains · identity, memberships, roles ·           │
 │ entitlements (modules per tenant) · Contact/Party · activity timeline ·     │
 │ files · notifications · settings · audit                                    │
 └─────────────────────────────────────────────────────────────────────────────┘
   Each module: modules/<name>/ (Laravel package) · tables <name>_* in each tenant DB · queue "<name>"
```

## Layout (framework conventions, see `AGENTS.md`)
- Platform Core lives in the skeleton's root packages: `bootstrap/` (wiring) · `routes/` · `handlers/<resource>/` · `models/` · `actions/` · `jobs/` · `events/` + `listeners/` · `tenancy/` · `middleware/` · `database/{migrations,factories,seeders}` · `resources/js/pages/` · `tests/feature/`
- Business modules: `modules/<name>/` holds `<name>.go` (`Register`), `contract/` and `events/` (public), and `internal/` (models, handlers, actions, jobs, listeners, workflows, routes, migrations). Each module is listed in `Packages` in `bootstrap/app.go` (ADR-0005).

## Principles
1. **Read the version-matched docs before writing code** (`docs-path.sh`). Never guess APIs from Laravel PHP. Anything the docs don't cover is flagged in an ADR as a verification item, with a fallback.
2. Lean, resource-oriented CRUD handlers. Non-CRUD operations become sub-resources.
3. No speculative abstractions (repositories, service interfaces…) without a real second caller.
4. Store money as integers in minor units. Never use floats.
5. Every order or payment state change is idempotent and runs in a transaction or a durable workflow.
6. Migrations are forward-only and follow expand/contract, so the old and new binaries run side by side.
7. English only for all repository content (code, identifiers, comments, docs, commits).
8. **Tenant isolation (ADR-0008):**
   - Every tenant has its own database. Tenant tables have no `tenant_id`; the central database holds only control-plane and platform data.
   - Every request, job, workflow step and per-tenant scheduled task runs inside `tenancy.Run`, which binds the tenant's database. Without it, a query reaches the central database, where tenant tables do not exist: fail closed.
   - Each tenant database has its own role that can connect to nothing else.
   - A record of another tenant answers 404.
   - Record IDs repeat across tenants, so every shared key (cache, rate limits, storage paths, queue payloads, workflow keys, channels) carries the tenant.
   - Tenant schema changes roll out tenant by tenant, expand/contract, with per-tenant versions in the central registry.
   - Isolation is proven by the migration-set, schema and central-access guards and by the cross-tenant test helper.
9. **Module boundaries:**
   - A module owns its `<name>_*` tables and its `internal/` code.
   - Other modules reach it only through its `contract` functions (along the declared dependency DAG) or its `events`.
   - A boundary test in `go test ./...` enforces these rules (ADR-0005).
10. **Contact as a shared identity:** a person or organisation is one Core Contact/Party per tenant. Modules keep only their role data (customer, learner, lead…) keyed by `contact_id` and write to the shared activity timeline.
11. **Role-based processes:**
    - One binary runs as `web-storefront`, `web-backoffice`, `api`, `worker-<module>`, `scheduler` or `reverb`.
    - Each role scales on its own signal.
    - Processes are stateless and configured by the environment only (12-factor) (ADR-0006).

## Architecture documents
| Document | Contents |
|---|---|
| [domain-model.md](domain-model.md) | Bounded contexts, the entities of each module, owners and table prefixes, tenant database or central database, cross-module references, the proposed module DAG and the event catalogue |
| [roles-and-permissions.md](roles-and-permissions.md) | Platform roles and tenant roles, the permission matrices, impersonation rules, how roles map onto `auth.Ability`, and the MVP simplification (D7) |
| [state-machines.md](state-machines.md) | Tenant lifecycle, order and order line, payment, stock reservation, shipment, enrollment and assessment attempt, with transitions, guards, events, idempotency, and which machines use durable workflows |

## ADRs
| # | Decision | Status |
|---|---|---|
| [0001](adr/0001-laravel-go-stack.md) | Laravel Go + Inertia React + PostgreSQL | accepted |
| [0002](adr/0002-agent-delivery-workflow.md) | Four-stage agent workflow with approval gates | accepted |
| [0003](adr/0003-english-only.md) | English-only repository content | accepted |
| [0004](adr/0004-multi-tenant-saas.md) | Multi-tenant SaaS: tenant resolution and context propagation (still valid); pool (`tenant_id` + RLS) with silo databases (superseded) | accepted, data placement superseded by ADR-0008 |
| [0005](adr/0005-modular-monolith.md) | Modular monolith: modules as in-app Laravel packages, table prefixes, contract/events only, boundary test | accepted |
| [0006](adr/0006-deployment-and-scaling.md) | One binary in process roles, per-module queues and workers; Laravel Cloud, then Kubernetes | accepted |
| [0007](adr/0007-control-plane-and-house-tenant.md) | Control plane on `admin.<platform-domain>` in Platform Core; house tenant dogfoods the modules; tenant billing behind a Core billing contract; only aggregated metrics and audited impersonation cross tenants; extension points for self-service signup | accepted |
| [0008](adr/0008-central-and-per-tenant-databases.md) | One central database (control plane) plus one database per tenant from day one; per-tenant pools resolved through the registry; per-tenant roles; two migration sets with a resumable tenant rollout; provisioning as a durable workflow; sharding by registry | accepted |
| [0009](adr/0009-per-tenant-workers-queues-and-storage.md) | Per-tenant workers, queues and file storage managed from the control plane: infrastructure profile per plan with audited tenant overrides; Core dispatcher and `tenancy.Job` limits (concurrency slots, rate, spill-over, circuit breaker; critical work never paused, over-limit work delayed, never dropped); control-plane `core` queues kept free of tenant work; per-tenant failed-job index; Core files service on a `tenants/{id}/` prefix with quotas; dedicated lanes and buckets later; SQS as the production queue backend (D24; the backend choice is superseded by ADR-0010, 2026-12-03) | accepted (2026-12-03) |
| [0010](adr/0010-nats-jetstream-queue-backend.md) | NATS JetStream as the queue backend | accepted (choice, 2026-12-03); design pending tech lead confirmation |
| [0011](adr/0011-host-resolution-and-surface-routing.md) | Host resolution and surface routing: configured platform and storefront domains (`localhost` locally), `tenancy.ResolveHost` as the host gate with subdomain = registry slug (no `core_tenant_domains` rows for subdomains), surface route groups registered from `Options.Register`, neutral pages as Core responses, purged subdomains held for a period. Amends ADR-0004 §3, ADR-0008 §2.3. | accepted (F-002 G2, 2026-12-03) |
